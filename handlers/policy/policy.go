// Package policy handles network policy rules and access checks.
package policy

import (
	"context"
	"strings"

	"go.laravel.com/web"

	"sbx-ui/handlers/api"
	"sbx-ui/sbx"
)

type listPayload struct {
	Rules     []sbx.PolicyRule `json:"rules"`
	FetchedAt string           `json:"fetchedAt"`
}

type mutationRequest struct {
	Sandbox string   `json:"sandbox"`
	Hosts   []string `json:"hosts"`
}

type mutationPayload struct {
	OK       bool     `json:"ok"`
	Decision string   `json:"decision"`
	Sandbox  string   `json:"sandbox"`
	Hosts    []string `json:"hosts"`
}

type checkPayload struct {
	Target    string `json:"target"`
	Sandbox   string `json:"sandbox"`
	Result    string `json:"result"`
	CheckedAt string `json:"checkedAt"`
}

// Index lists the active policy rules.
func Index(r *web.Request) *web.Response {
	return api.Do(r, func(ctx context.Context, c sbx.Client) (any, error) {
		rules, err := c.PolicyRules(ctx)
		if err != nil {
			return nil, err
		}
		if rules == nil {
			rules = []sbx.PolicyRule{}
		}
		return listPayload{Rules: rules, FetchedAt: api.Now()}, nil
	})
}

// Allow adds allow rules for one or more hosts or CIDRs.
func Allow(r *web.Request) *web.Response {
	return mutate(r, "allow", func(ctx context.Context, c sbx.Client, sandbox string, hosts []string) error {
		return c.AllowHosts(ctx, sandbox, hosts)
	})
}

// Deny adds a deny rule for a host, IP, or CIDR.
func Deny(r *web.Request) *web.Response {
	return mutate(r, "deny", func(ctx context.Context, c sbx.Client, sandbox string, hosts []string) error {
		return c.DenyHost(ctx, sandbox, strings.Join(hosts, ","))
	})
}

func mutate(r *web.Request, decision string, fn func(context.Context, sbx.Client, string, []string) error) *web.Response {
	var req mutationRequest
	if err := r.BindInto(&req); err != nil {
		return api.ErrorResponse(400, "invalid-body", err.Error())
	}
	if req.Sandbox != "" && !api.ValidSandboxName(req.Sandbox) {
		return api.InvalidName(req.Sandbox)
	}
	if len(req.Hosts) == 0 {
		return api.ErrorResponse(400, "invalid-hosts", "at least one host is required")
	}
	for _, host := range req.Hosts {
		if !api.ValidPolicyTarget(host) {
			return api.ErrorResponse(400, "invalid-host", "invalid host "+quote(host))
		}
	}

	return api.Do(r, func(ctx context.Context, c sbx.Client) (any, error) {
		if err := fn(ctx, c, req.Sandbox, req.Hosts); err != nil {
			return nil, err
		}
		return mutationPayload{OK: true, Decision: decision, Sandbox: req.Sandbox, Hosts: req.Hosts}, nil
	})
}

// Check evaluates whether a target is currently allowed.
func Check(r *web.Request) *web.Response {
	target := r.URL.Query().Get("target")
	sandbox := r.URL.Query().Get("sandbox")
	if !api.ValidPolicyTarget(target) {
		return api.ErrorResponse(400, "invalid-target", "invalid policy target")
	}
	if sandbox != "" && !api.ValidSandboxName(sandbox) {
		return api.InvalidName(sandbox)
	}

	return api.Do(r, func(ctx context.Context, c sbx.Client) (any, error) {
		result, err := c.CheckNetworkInSandbox(ctx, sandbox, target)
		if err != nil {
			return nil, err
		}
		return checkPayload{Target: target, Sandbox: sandbox, Result: result, CheckedAt: api.Now()}, nil
	})
}

func quote(value string) string {
	return `"` + strings.ReplaceAll(value, `"`, `\"`) + `"`
}
