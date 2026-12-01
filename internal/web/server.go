// Package web serves the sbx UI: a JSON API over the sbx CLI plus the compiled
// single-page frontend.
package web

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"sbx-ui/internal/sbx"
	"sbx-ui/internal/settings"
	"sbx-ui/internal/terminal"
)

// Version is the release version of this UI. It ships in the status and
// settings payloads so the header and Settings view never hardcode it.
const Version = "0.1.0"

// apiRoutes mirrors the fixed paths in Handler. It exists so a request with the
// wrong method on a known path returns 405 instead of falling through to the
// SPA catch-all and answering 200 with an HTML page. The lifecycle routes carry
// a path parameter, so isSandboxActionPath covers those instead.
var apiRoutes = map[string]string{
	"/api/status":       http.MethodGet,
	"/api/sandboxes":    http.MethodGet + ", " + http.MethodPost,
	"/api/policy":       http.MethodGet,
	"/api/policy/allow": http.MethodPost,
	"/api/policy/deny":  http.MethodPost,
	"/api/policy/check": http.MethodGet,
	"/api/approvals":    http.MethodGet,
	"/api/activity":     http.MethodGet,
	"/api/settings":     http.MethodGet + ", " + http.MethodPut,
}

// Server wires the sbx client and the settings store to HTTP handlers.
type Server struct {
	store  *settings.Store
	assets fs.FS
	// AuthToken enables token authentication when non-empty. main always sets
	// it; tests and embedders can leave it empty to exercise unprotected routes.
	AuthToken string
	// Runner overrides the command runner; tests use it to avoid the real CLI.
	Runner sbx.Runner
	// Terminal opens a command in the user's terminal; tests use it to avoid
	// spawning Terminal.app.
	Terminal func(context.Context, string) error
	// LogRequests enables the per-request access log. It is off by default so a
	// normal run prints only the startup line; main sets it from -log.
	LogRequests bool
}

// New builds a server. assets is the compiled frontend (see go:embed in main).
func New(store *settings.Store, assets fs.FS) *Server {
	return &Server{store: store, assets: assets, Terminal: terminal.Open}
}

// Handler returns the full route table. Go 1.22 pattern matching keeps routing
// declarative; anything unmatched falls through to the SPA.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/status", s.handleStatus)
	mux.HandleFunc("GET /api/sandboxes", s.handleSandboxes)
	mux.HandleFunc("POST /api/sandboxes", s.handleCreateSandbox)
	mux.HandleFunc("POST /api/sandboxes/{name}/start", s.handleStartSandbox)
	mux.HandleFunc("POST /api/sandboxes/{name}/stop", s.handleStopSandbox)
	mux.HandleFunc("POST /api/sandboxes/{name}/exec", s.handleExecSandbox)
	mux.HandleFunc("POST /api/sandboxes/{name}/run", s.handleRunSandbox)
	mux.HandleFunc("POST /api/sandboxes/{name}/remove", s.handleRemoveSandbox)
	mux.HandleFunc("GET /api/policy", s.handlePolicy)
	mux.HandleFunc("POST /api/policy/allow", s.handlePolicyAllow)
	mux.HandleFunc("POST /api/policy/deny", s.handlePolicyDeny)
	mux.HandleFunc("GET /api/policy/check", s.handlePolicyCheck)
	mux.HandleFunc("GET /api/approvals", s.handleApprovals)
	mux.HandleFunc("GET /api/approvals/{id}", s.handleInspectApproval)
	mux.HandleFunc("POST /api/approvals/{id}/respond", s.handleRespondApproval)
	mux.HandleFunc("GET /api/activity", s.handleActivity)
	mux.HandleFunc("GET /api/settings", s.handleGetSettings)
	mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
	mux.HandleFunc("/api/", s.handleAPI)
	mux.Handle("/", s.static())
	var handler http.Handler = mux
	if s.AuthToken != "" {
		handler = s.withAuth(handler)
	}
	if s.LogRequests {
		return withLogging(handler)
	}
	return handler
}

// ---- responses -------------------------------------------------------------

type statusResponse struct {
	OK           bool   `json:"ok"`
	UIVersion    string `json:"uiVersion"`
	Version      string `json:"version,omitempty"`
	Binary       string `json:"binary"`
	Cloud        bool   `json:"cloud"`
	SettingsPath string `json:"settingsPath"`
	Error        string `json:"error,omitempty"`
	Kind         string `json:"kind,omitempty"`
	CheckedAt    string `json:"checkedAt"`
}

type sandboxesResponse struct {
	Sandboxes []sbx.Sandbox `json:"sandboxes"`
	Count     int           `json:"count"`
	FetchedAt string        `json:"fetchedAt"`
}

type sandboxActionResponse struct {
	OK     bool   `json:"ok"`
	Name   string `json:"name"`
	Action string `json:"action"`
}

type policyResponse struct {
	Rules     []sbx.PolicyRule `json:"rules"`
	FetchedAt string           `json:"fetchedAt"`
}

type activityResponse struct {
	Allowed   []map[string]any `json:"allowed"`
	Blocked   []map[string]any `json:"blocked"`
	FetchedAt string           `json:"fetchedAt"`
}

type settingsResponse struct {
	Settings  settings.Settings `json:"settings"`
	Path      string            `json:"path"`
	UIVersion string            `json:"uiVersion"`
}

type errorResponse struct {
	Error string `json:"error"`
	Kind  string `json:"kind,omitempty"`
}

// ---- handlers --------------------------------------------------------------

// handleStatus reports the resolved CLI version. A missing binary is reported as
// data rather than an error so the UI can render a clear banner instead of a
// blank page.
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "settings", err.Error())
		return
	}
	resp := statusResponse{
		UIVersion:    Version,
		Binary:       st.Binary,
		Cloud:        st.Cloud,
		SettingsPath: s.store.Path(),
		CheckedAt:    now(),
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(st.TimeoutSeconds)*time.Second)
	defer cancel()

	client := s.client(st)
	version, err := client.Version(ctx)
	if err != nil {
		resp.OK = false
		resp.Error = err.Error()
		resp.Kind = kindOf(err)
		writeJSON(w, http.StatusOK, resp)
		return
	}
	resp.OK = true
	resp.Version = version
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleSandboxes(w http.ResponseWriter, r *http.Request) {
	s.withClient(w, r, func(ctx context.Context, c sbx.Client) (any, error) {
		list, err := c.Sandboxes(ctx)
		if err != nil {
			return nil, err
		}
		if list == nil {
			list = []sbx.Sandbox{}
		}
		return sandboxesResponse{Sandboxes: list, Count: len(list), FetchedAt: now()}, nil
	})
}

func (s *Server) handleStartSandbox(w http.ResponseWriter, r *http.Request) {
	s.sandboxAction(w, r, "start", func(ctx context.Context, c sbx.Client, name string) error {
		return c.StartSandbox(ctx, name)
	})
}

func (s *Server) handleStopSandbox(w http.ResponseWriter, r *http.Request) {
	s.sandboxAction(w, r, "stop", func(ctx context.Context, c sbx.Client, name string) error {
		return c.StopSandbox(ctx, name)
	})
}

func (s *Server) handleRemoveSandbox(w http.ResponseWriter, r *http.Request) {
	s.sandboxAction(w, r, "remove", func(ctx context.Context, c sbx.Client, name string) error {
		return c.RemoveSandbox(ctx, name)
	})
}

// handleExecSandbox cannot use sandboxAction: exec is interactive, so it runs in
// a terminal window on the host instead of through the captured Runner.
func (s *Server) handleExecSandbox(w http.ResponseWriter, r *http.Request) {
	s.openSandboxTerminal(w, r, "exec", sbx.TerminalCommand)
}

// sandboxAction validates the path parameter once for both lifecycle calls and
// funnels failures through the same status mapping as the read endpoints.
func (s *Server) sandboxAction(w http.ResponseWriter, r *http.Request, action string, fn func(context.Context, sbx.Client, string) error) {
	name := r.PathValue("name")
	if !validSandboxName(name) {
		writeError(w, http.StatusBadRequest, "invalid-name", "invalid sandbox name "+strconv.Quote(name))
		return
	}
	s.withClient(w, r, func(ctx context.Context, c sbx.Client) (any, error) {
		if err := fn(ctx, c, name); err != nil {
			return nil, err
		}
		return sandboxActionResponse{OK: true, Name: name, Action: action}, nil
	})
}

// namePattern rejects empty names, flag-like names sbx would parse as options,
// and anything outside the character set sbx itself emits.
var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

func validSandboxName(name string) bool {
	return len(name) <= 128 && namePattern.MatchString(name)
}

// isSandboxActionPath recognises the POST-only sandbox routes so a GET gets
// 405 + Allow instead of the SPA fallback.
func isSandboxActionPath(p string) bool {
	rest, ok := strings.CutPrefix(p, "/api/sandboxes/")
	if !ok {
		return false
	}
	parts := strings.Split(rest, "/")
	if len(parts) != 2 || parts[0] == "" {
		return false
	}
	switch parts[1] {
	case "start", "stop", "exec", "run", "remove":
		return true
	default:
		return false
	}
}

func (s *Server) handlePolicy(w http.ResponseWriter, r *http.Request) {
	s.withClient(w, r, func(ctx context.Context, c sbx.Client) (any, error) {
		rules, err := c.PolicyRules(ctx)
		if err != nil {
			return nil, err
		}
		if rules == nil {
			rules = []sbx.PolicyRule{}
		}
		return policyResponse{Rules: rules, FetchedAt: now()}, nil
	})
}

func (s *Server) handleActivity(w http.ResponseWriter, r *http.Request) {
	s.withClient(w, r, func(ctx context.Context, c sbx.Client) (any, error) {
		act, err := c.Activity(ctx)
		if err != nil {
			return nil, err
		}
		if act.Allowed == nil {
			act.Allowed = []map[string]any{}
		}
		if act.Blocked == nil {
			act.Blocked = []map[string]any{}
		}
		return activityResponse{Allowed: act.Allowed, Blocked: act.Blocked, FetchedAt: now()}, nil
	})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "settings", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, settingsResponse{Settings: st, Path: s.store.Path(), UIVersion: Version})
}

func (s *Server) handlePutSettings(w http.ResponseWriter, r *http.Request) {
	defer r.Body.Close()
	var incoming settings.Settings
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&incoming); err != nil {
		writeError(w, http.StatusBadRequest, "invalid-body", err.Error())
		return
	}
	normalized, err := incoming.Validate()
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid-settings", err.Error())
		return
	}
	if err := s.store.Save(normalized); err != nil {
		writeError(w, http.StatusInternalServerError, "settings", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, settingsResponse{Settings: normalized, Path: s.store.Path(), UIVersion: Version})
}

// handleAPI answers requests that matched the /api/ prefix but no registered
// method+path pattern: 405 for known endpoints, 404 for unknown ones.
func (s *Server) handleAPI(w http.ResponseWriter, r *http.Request) {
	if allow, ok := apiRoutes[r.URL.Path]; ok {
		w.Header().Set("Allow", allow)
		writeError(w, http.StatusMethodNotAllowed, "method-not-allowed",
			"method "+r.Method+" is not allowed on "+r.URL.Path+" (allowed: "+allow+")")
		return
	}
	if isSandboxActionPath(r.URL.Path) {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "method-not-allowed",
			"method "+r.Method+" is not allowed on "+r.URL.Path+" (allowed: POST)")
		return
	}
	if allow, ok := isApprovalPath(r.URL.Path); ok {
		w.Header().Set("Allow", allow)
		writeError(w, http.StatusMethodNotAllowed, "method-not-allowed",
			"method "+r.Method+" is not allowed on "+r.URL.Path+" (allowed: "+allow+")")
		return
	}
	writeError(w, http.StatusNotFound, "not-found", "unknown API endpoint: "+r.URL.Path)
}

// ---- plumbing --------------------------------------------------------------

// withClient loads settings, derives a per-request timeout, and maps sbx failures
// onto HTTP statuses. Each request gets its own context, so one slow call cannot
// poison the next one.
func (s *Server) withClient(w http.ResponseWriter, r *http.Request, fn func(context.Context, sbx.Client) (any, error)) {
	st, err := s.store.Load()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "settings", err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(st.TimeoutSeconds)*time.Second)
	defer cancel()

	payload, err := fn(ctx, s.client(st))
	if err != nil {
		writeError(w, statusFor(err), kindOf(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) client(st settings.Settings) sbx.Client {
	return sbx.Client{Binary: st.Binary, Cloud: st.Cloud, Runner: s.Runner}
}

func statusFor(err error) int {
	var sbxErr *sbx.Error
	if errors.As(err, &sbxErr) {
		switch {
		case sbxErr.NotInstalled():
			return http.StatusServiceUnavailable
		case sbxErr.TimedOut():
			return http.StatusGatewayTimeout
		case sbxErr.Canceled():
			return http.StatusRequestTimeout
		}
	}
	return http.StatusBadGateway
}

func kindOf(err error) string {
	var sbxErr *sbx.Error
	if errors.As(err, &sbxErr) {
		switch {
		case sbxErr.NotInstalled():
			return "not-installed"
		case sbxErr.TimedOut():
			return "timeout"
		case sbxErr.Canceled():
			return "canceled"
		}
		return "command-failed"
	}
	return ""
}

// static serves the compiled frontend and falls back to index.html so client-side
// routes survive a reload.
func (s *Server) static() http.Handler {
	files := http.FileServer(http.FS(s.assets))
	index, indexErr := fs.ReadFile(s.assets, "index.html")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if name != "" && name != "." {
			// Stat rather than Open+Close: same existence check, no file handle
			// to leak and no unchecked Close error.
			if _, err := fs.Stat(s.assets, name); err == nil {
				files.ServeHTTP(w, r)
				return
			}
		}
		if indexErr != nil {
			http.Error(w, "UI assets are missing: run `npm --prefix web run build`", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write(index); err != nil {
			log.Printf("write index: %v", err)
		}
	})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		log.Printf("write response: %v", err)
	}
}

func writeError(w http.ResponseWriter, status int, kind, message string) {
	writeJSON(w, status, errorResponse{Error: message, Kind: kind})
}

func now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		// %q on the request-controlled fields so a crafted path cannot inject
		// newlines or fake log entries; gosec's taint rule cannot see that.
		// #nosec G706 -- both tainted values are quoted with %q.
		log.Printf("%q %q %d %s", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
	})
}
