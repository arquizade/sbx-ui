// Package api holds the helpers every JSON handler shares: settings lookup,
// sbx error mapping, and the input validation the CLI itself expects.
package api

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/web"

	"sbx-ui/sbx"
	"sbx-ui/services"
	"sbx-ui/settings"
)

// Version ships in the status and settings payloads so the UI never hardcodes
// it.
const Version = "0.2.0"

// ErrorBody is the JSON shape every failed API call returns.
type ErrorBody struct {
	Error string `json:"error"`
	Kind  string `json:"kind,omitempty"`
}

// ErrorResponse writes a JSON error with the given status.
func ErrorResponse(status int, kind, message string) *web.Response {
	return web.JSON(ErrorBody{Error: message, Kind: kind}).WithStatus(status)
}

// Store returns the application's settings store, or a 500 response when the
// store could not be opened at startup.
func Store(r *web.Request) (*settings.Store, *web.Response) {
	svc := services.From(r)
	if svc.Err != nil {
		return nil, ErrorResponse(500, "settings", svc.Err.Error())
	}
	return svc.Settings, nil
}

// LoadSettings reads the persisted settings for this request.
func LoadSettings(r *web.Request) (settings.Settings, *web.Response) {
	store, fail := Store(r)
	if fail != nil {
		return settings.Settings{}, fail
	}
	st, err := store.Load()
	if err != nil {
		return settings.Settings{}, ErrorResponse(500, "settings", err.Error())
	}
	return st, nil
}

// Timeout derives the per-request deadline from the saved command timeout.
func Timeout(r *web.Request, st settings.Settings) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r, time.Duration(st.TimeoutSeconds)*time.Second)
}

// Client builds an sbx client for the current settings and services.
func Client(r *web.Request, st settings.Settings) sbx.Client {
	return sbx.Client{Binary: st.Binary, Cloud: st.Cloud, Runner: services.From(r).Runner}
}

// Do runs one sbx operation and turns its result or failure into a response.
func Do(r *web.Request, fn func(context.Context, sbx.Client) (any, error)) *web.Response {
	st, fail := LoadSettings(r)
	if fail != nil {
		return fail
	}
	ctx, cancel := Timeout(r, st)
	defer cancel()

	payload, err := fn(ctx, Client(r, st))
	if err != nil {
		return ErrorResponse(StatusFor(err), KindOf(err), err.Error())
	}
	return web.JSON(payload)
}

// StatusFor maps sbx failures onto HTTP statuses.
func StatusFor(err error) int {
	var sbxErr *sbx.Error
	if errors.As(err, &sbxErr) {
		switch {
		case sbxErr.NotInstalled():
			return 503
		case sbxErr.TimedOut():
			return 504
		case sbxErr.Canceled():
			return 408
		}
	}
	return 502
}

// KindOf names the failure so the UI can explain it without parsing text.
func KindOf(err error) string {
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

// Now is the timestamp format the CLI-facing payloads use.
func Now() string { return time.Now().UTC().Format(time.RFC3339Nano) }

var (
	agentPattern      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	sandboxPattern    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	approvalIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9:._-]*$`)
	policyTargetChars = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.*_:[]!?/=&%#-"
)

// ValidSandboxName rejects empty names, flag-like names sbx would parse as
// options, and anything outside the character set sbx itself emits.
func ValidSandboxName(name string) bool {
	return len(name) <= 128 && sandboxPattern.MatchString(name)
}

// ValidAgent restricts an agent to a single safe argument.
func ValidAgent(agent string) bool {
	return len(agent) <= 64 && agentPattern.MatchString(agent)
}

// ValidApprovalID restricts an approval handle to a single safe path segment.
func ValidApprovalID(id string) bool {
	return len(id) <= 256 && approvalIDPattern.MatchString(id)
}

// ValidPolicyTarget checks a host, IP, CIDR, or URL the CLI will accept.
func ValidPolicyTarget(target string) bool {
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

// ValidWorkspace accepts an empty workspace (cloud creates) or an absolute
// path with no control characters.
func ValidWorkspace(workspace string) bool {
	if workspace == "" {
		return true
	}
	return len(workspace) <= 4096 && filepath.IsAbs(workspace) &&
		!strings.ContainsAny(workspace, "\x00\n\r")
}

// InvalidName reports a rejected sandbox name in the API's usual shape.
func InvalidName(name string) *web.Response {
	return ErrorResponse(400, "invalid-name", "invalid sandbox name "+fmt.Sprintf("%q", name))
}
