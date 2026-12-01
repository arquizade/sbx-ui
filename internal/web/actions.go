package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"sbx-ui/internal/sbx"
	"sbx-ui/internal/terminal"
)

type policyMutationRequest struct {
	Sandbox string   `json:"sandbox"`
	Hosts   []string `json:"hosts"`
}

type policyMutationResponse struct {
	OK       bool     `json:"ok"`
	Decision string   `json:"decision"`
	Sandbox  string   `json:"sandbox"`
	Hosts    []string `json:"hosts"`
}

type policyCheckResponse struct {
	Target    string `json:"target"`
	Sandbox   string `json:"sandbox"`
	Result    string `json:"result"`
	CheckedAt string `json:"checkedAt"`
}

type createSandboxRequest struct {
	Agent     string `json:"agent"`
	Workspace string `json:"workspace"`
	Name      string `json:"name"`
}

type approvalsResponse struct {
	Approvals []sbx.Approval `json:"approvals"`
	FetchedAt string         `json:"fetchedAt"`
}

type approvalInspectResponse struct {
	Approval   sbx.Approval `json:"approval"`
	Inspection string       `json:"inspection"`
	FetchedAt  string       `json:"fetchedAt"`
}

type approvalRespondRequest struct {
	Option string `json:"option"`
}

type approvalRespondResponse struct {
	OK     bool   `json:"ok"`
	ID     string `json:"id"`
	Option string `json:"option"`
}

type createStartEvent struct {
	Action string `json:"action"`
	Agent  string `json:"agent"`
	Name   string `json:"name"`
}

type createDoneEvent struct {
	OK     bool   `json:"ok"`
	Action string `json:"action"`
	Name   string `json:"name"`
}

var (
	agentPattern      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	approvalIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._-]*$`)
	policyTargetChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.*_:[]!?/=&%#-"
)

func (s *Server) handlePolicyAllow(w http.ResponseWriter, r *http.Request) {
	s.mutatePolicy(w, r, "allow", func(ctx context.Context, c sbx.Client, sandbox string, hosts []string) error {
		return c.AllowHosts(ctx, sandbox, hosts)
	})
}

func (s *Server) handlePolicyDeny(w http.ResponseWriter, r *http.Request) {
	s.mutatePolicy(w, r, "deny", func(ctx context.Context, c sbx.Client, sandbox string, hosts []string) error {
		return c.DenyHost(ctx, sandbox, strings.Join(hosts, ","))
	})
}

func (s *Server) mutatePolicy(w http.ResponseWriter, r *http.Request, decision string, fn func(context.Context, sbx.Client, string, []string) error) {
	defer r.Body.Close()
	var req policyMutationRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid-body", err.Error())
		return
	}
	if req.Sandbox != "" && !validSandboxName(req.Sandbox) {
		writeError(w, http.StatusBadRequest, "invalid-name", "invalid sandbox name "+fmt.Sprintf("%q", req.Sandbox))
		return
	}
	if len(req.Hosts) == 0 {
		writeError(w, http.StatusBadRequest, "invalid-hosts", "at least one host is required")
		return
	}
	for _, host := range req.Hosts {
		if !validPolicyTarget(host) {
			writeError(w, http.StatusBadRequest, "invalid-host", "invalid host "+fmt.Sprintf("%q", host))
			return
		}
	}

	s.withClient(w, r, func(ctx context.Context, c sbx.Client) (any, error) {
		if err := fn(ctx, c, req.Sandbox, req.Hosts); err != nil {
			return nil, err
		}
		return policyMutationResponse{OK: true, Decision: decision, Sandbox: req.Sandbox, Hosts: req.Hosts}, nil
	})
}

func (s *Server) handlePolicyCheck(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("target")
	sandbox := r.URL.Query().Get("sandbox")
	if !validPolicyTarget(target) {
		writeError(w, http.StatusBadRequest, "invalid-target", "invalid policy target")
		return
	}
	if sandbox != "" && !validSandboxName(sandbox) {
		writeError(w, http.StatusBadRequest, "invalid-name", "invalid sandbox name "+fmt.Sprintf("%q", sandbox))
		return
	}
	s.withClient(w, r, func(ctx context.Context, c sbx.Client) (any, error) {
		result, err := c.CheckNetworkInSandbox(ctx, sandbox, target)
		if err != nil {
			return nil, err
		}
		return policyCheckResponse{Target: target, Sandbox: sandbox, Result: result, CheckedAt: now()}, nil
	})
}

func (s *Server) handleApprovals(w http.ResponseWriter, r *http.Request) {
	s.withClient(w, r, func(ctx context.Context, c sbx.Client) (any, error) {
		approvals, err := c.Approvals(ctx)
		if err != nil {
			return nil, err
		}
		if approvals == nil {
			approvals = []sbx.Approval{}
		}
		return approvalsResponse{Approvals: approvals, FetchedAt: now()}, nil
	})
}

func (s *Server) handleInspectApproval(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validApprovalID(id) {
		writeError(w, http.StatusBadRequest, "invalid-id", "invalid approval id")
		return
	}
	s.withClient(w, r, func(ctx context.Context, c sbx.Client) (any, error) {
		inspection, err := c.InspectApproval(ctx, id)
		if err != nil {
			return nil, err
		}
		return approvalInspectResponse{
			Approval:   sbx.Approval{ID: id},
			Inspection: inspection,
			FetchedAt:  now(),
		}, nil
	})
}

func (s *Server) handleRespondApproval(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validApprovalID(id) {
		writeError(w, http.StatusBadRequest, "invalid-id", "invalid approval id")
		return
	}
	defer r.Body.Close()
	var req approvalRespondRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid-body", err.Error())
		return
	}
	if !validApprovalID(req.Option) {
		writeError(w, http.StatusBadRequest, "invalid-option", "invalid approval option")
		return
	}
	s.withClient(w, r, func(ctx context.Context, c sbx.Client) (any, error) {
		if err := c.RespondApproval(ctx, id, req.Option); err != nil {
			return nil, err
		}
		return approvalRespondResponse{OK: true, ID: id, Option: req.Option}, nil
	})
}

func (s *Server) handleCreateSandbox(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	var req createSandboxRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid-body", err.Error())
		return
	}
	if !validAgent(req.Agent) {
		writeError(w, http.StatusBadRequest, "invalid-agent", "invalid agent")
		return
	}
	if req.Name != "" && !validSandboxName(req.Name) {
		writeError(w, http.StatusBadRequest, "invalid-name", "invalid sandbox name "+fmt.Sprintf("%q", req.Name))
		return
	}
	if !validWorkspace(req.Workspace) {
		writeError(w, http.StatusBadRequest, "invalid-workspace", "workspace must be an absolute path")
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming", "response writer does not support streaming")
		return
	}
	st, err := s.store.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "settings", err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(st.TimeoutSeconds)*time.Second)
	defer cancel()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_ = writeSSE(w, "start", createStartEvent{Action: "create", Agent: req.Agent, Name: req.Name})
	flusher.Flush()

	err = s.client(st).CreateSandbox(ctx, sbx.CreateSandboxRequest{
		Agent: req.Agent, Workspace: req.Workspace, Name: req.Name,
	}, func(event sbx.StreamEvent) error {
		if err := writeSSE(w, "output", event); err != nil {
			return err
		}
		flusher.Flush()
		return nil
	})
	if err != nil {
		_ = writeSSE(w, "error", errorResponse{Error: err.Error(), Kind: kindOf(err)})
		flusher.Flush()
		return
	}
	_ = writeSSE(w, "done", createDoneEvent{OK: true, Action: "create", Name: req.Name})
	flusher.Flush()
}

func (s *Server) handleRunSandbox(w http.ResponseWriter, r *http.Request) {
	s.openSandboxTerminal(w, r, "run", sbx.TerminalRunCommand)
}

func (s *Server) openSandboxTerminal(w http.ResponseWriter, r *http.Request, action string, command func(string, bool, string) string) {
	name := r.PathValue("name")
	if !validSandboxName(name) {
		writeError(w, http.StatusBadRequest, "invalid-name", "invalid sandbox name "+fmt.Sprintf("%q", name))
		return
	}
	st, err := s.store.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "settings", err.Error())
		return
	}
	open := s.Terminal
	if open == nil {
		open = terminal.Open
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(st.TimeoutSeconds)*time.Second)
	defer cancel()

	if err := open(ctx, command(st.Binary, st.Cloud, name)); err != nil {
		if errors.Is(err, terminal.ErrUnsupported) {
			writeError(w, http.StatusNotImplemented, "terminal-unsupported", err.Error())
			return
		}
		writeError(w, http.StatusBadGateway, "terminal-failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sandboxActionResponse{OK: true, Name: name, Action: action})
}

func writeSSE(w io.Writer, event string, payload any) error {
	data, _ := json.Marshal(payload)
	_, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data)
	return err
}

func validAgent(agent string) bool {
	return len(agent) <= 64 && agentPattern.MatchString(agent)
}

func validApprovalID(id string) bool {
	return len(id) <= 256 && approvalIDPattern.MatchString(id)
}

func validPolicyTarget(target string) bool {
	if target == "" || len(target) > 512 || strings.HasPrefix(target, "-") {
		return false
	}
	for _, r := range target {
		if !strings.ContainsRune(policyTargetChars, r) {
			return false
		}
	}
	return true
}

func validWorkspace(workspace string) bool {
	if workspace == "" {
		return true
	}
	return len(workspace) <= 4096 && filepath.IsAbs(workspace) &&
		!strings.ContainsAny(workspace, "\x00\n\r")
}

func isApprovalPath(p string) (string, bool) {
	rest, ok := strings.CutPrefix(p, "/api/approvals/")
	if !ok || rest == "" {
		return "", false
	}
	parts := strings.Split(rest, "/")
	if len(parts) == 1 && parts[0] != "" {
		return http.MethodGet, true
	}
	if len(parts) == 2 && parts[0] != "" && parts[1] == "respond" {
		return http.MethodPost, true
	}
	return "", false
}
