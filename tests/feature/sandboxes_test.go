package feature_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"sbx-ui/sbx"
	"sbx-ui/services"
	"sbx-ui/settings"
	"sbx-ui/terminal"
	"sbx-ui/tests"
)

type sandboxesPayload struct {
	Sandboxes []sbx.Sandbox `json:"sandboxes"`
	Count     int           `json:"count"`
	FetchedAt string        `json:"fetchedAt"`
}

func TestSandboxesParsesJSON(t *testing.T) {
	raw := `[{"name":"shell-ai-core","id":"62ee6ae4","agent":"shell","status":"stopped",` +
		`"last_used_at":"2026-11-16T22:13:35Z","mounts":["/a:/a"],"workspaces":["/a"],` +
		`"created_at":"2026-11-08T00:00:25Z"}]`
	client := tests.New(t)
	services.From(client.Context()).Runner = fakeRunner{stdout: raw}

	res := client.GetJSON("/api/sandboxes").AssertOK()
	var got sandboxesPayload
	if err := json.Unmarshal([]byte(res.Body), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Count != 1 || got.Sandboxes[0].Name != "shell-ai-core" || got.Sandboxes[0].Mounts[0] != "/a:/a" {
		t.Fatalf("unexpected payload: %+v", got)
	}
}

func TestEmptyOutputBecomesEmptyArrays(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Runner = fakeRunner{stdout: ""}

	for _, tc := range []struct{ path, field string }{
		{"/api/sandboxes", "sandboxes"},
		{"/api/policy", "rules"},
		{"/api/activity", "allowed"},
		{"/api/activity", "blocked"},
		{"/api/approvals", "approvals"},
	} {
		res := client.GetJSON(tc.path).AssertOK()
		var body map[string]json.RawMessage
		if err := json.Unmarshal([]byte(res.Body), &body); err != nil {
			t.Fatalf("%s decode: %v", tc.path, err)
		}
		if got := string(body[tc.field]); got != "[]" {
			t.Fatalf("%s %s = %s, want []", tc.path, tc.field, got)
		}
	}
}

func TestSandboxActions(t *testing.T) {
	cases := []struct {
		name   string
		cloud  bool
		action string
		want   []string
	}{
		{"start", false, "start", []string{"sbx", "--no-input", "run", "--detach", "--name", "demo"}},
		{"stop", false, "stop", []string{"sbx", "--no-input", "stop", "demo"}},
		{"remove", false, "remove", []string{"sbx", "--no-input", "rm", "--force", "demo"}},
		{"start cloud", true, "start", []string{"sbx", "--cloud", "--no-input", "run", "--detach", "--name", "demo"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runner := &recordingRunner{res: sbx.Result{Stdout: "sbx_demo"}}
			client := tests.New(t)
			services.From(client.Context()).Runner = runner
			if tc.cloud {
				client.PutJSON("/api/settings", map[string]any{
					"binary": "sbx", "cloud": true, "timeoutSeconds": 15,
				}).AssertOK()
			}

			res := client.PostJSON("/api/sandboxes/demo/"+tc.action, nil).AssertOK()
			if !strings.Contains(res.Body, `"ok":true`) || !strings.Contains(res.Body, tc.action) {
				t.Fatalf("payload = %s", res.Body)
			}
			if len(runner.calls) != 1 || !slices.Equal(runner.calls[0], tc.want) {
				t.Fatalf("calls = %q, want %q", runner.calls, tc.want)
			}
		})
	}
}

func TestSandboxActionRejectsInvalidNames(t *testing.T) {
	for _, name := range []string{"--force", "a b", strings.Repeat("x", 129)} {
		t.Run(name, func(t *testing.T) {
			runner := &recordingRunner{}
			client := tests.New(t)
			services.From(client.Context()).Runner = runner

			client.PostJSON("/api/sandboxes/"+url.PathEscape(name)+"/start", nil).
				AssertStatus(http.StatusBadRequest).
				AssertJSON(map[string]any{"kind": "invalid-name"})
			if len(runner.calls) != 0 {
				t.Fatalf("runner was called for an invalid name: %q", runner.calls)
			}
		})
	}
}

func TestFailureMappingOverHTTP(t *testing.T) {
	cases := []struct {
		name string
		err  error
		code int
		kind string
	}{
		{"timeout", &sbx.Error{Err: context.DeadlineExceeded}, http.StatusGatewayTimeout, "timeout"},
		{"cancelled", &sbx.Error{Err: context.Canceled}, http.StatusRequestTimeout, "canceled"},
		{"command failed", &sbx.Error{ExitCode: 1}, http.StatusBadGateway, "command-failed"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := tests.New(t)
			services.From(client.Context()).Runner = fakeRunner{err: tc.err}

			client.GetJSON("/api/sandboxes").
				AssertStatus(tc.code).
				AssertJSON(map[string]any{"kind": tc.kind})
		})
	}
}

func TestExecSandboxOpensTerminal(t *testing.T) {
	cases := []struct {
		name  string
		cloud bool
		want  string
	}{
		{"local", false, `'sbx' exec -it 'demo' bash`},
		{"cloud", true, `'sbx' --cloud exec -it 'demo' bash`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := tests.New(t)
			svc := services.From(client.Context())
			svc.Runner = fakeRunner{}
			if tc.cloud {
				client.PutJSON("/api/settings", map[string]any{
					"binary": "sbx", "cloud": true, "timeoutSeconds": 15,
				}).AssertOK()
			}

			var got string
			svc.Terminal = func(_ context.Context, command string) error {
				got = command
				return nil
			}

			client.PostJSON("/api/sandboxes/demo/exec", nil).AssertOK()
			if got != tc.want {
				t.Fatalf("terminal command = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestExecSandboxTerminalFailures(t *testing.T) {
	cases := []struct {
		name string
		err  error
		code int
		kind string
	}{
		{"launch failed", errors.New("osascript exploded"), http.StatusBadGateway, "terminal-failed"},
		{"unsupported platform", terminal.ErrUnsupported, http.StatusNotImplemented, "terminal-unsupported"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := tests.New(t)
			services.From(client.Context()).Terminal = func(context.Context, string) error { return tc.err }

			client.PostJSON("/api/sandboxes/demo/exec", nil).
				AssertStatus(tc.code).
				AssertJSON(map[string]any{"kind": tc.kind})
		})
	}
}

func TestCreateSandboxStreamsEvents(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Runner = fakeRunner{stdout: "created demo\n"}

	res := client.PostJSON("/api/sandboxes", map[string]any{
		"agent": "shell", "workspace": "", "name": "demo",
	})
	res.AssertOK().AssertHeader("Content-Type", "text/event-stream")

	for _, event := range []string{"event: start", "event: output", "event: done"} {
		if !strings.Contains(res.Body, event) {
			t.Fatalf("body missing %q:\n%s", event, res.Body)
		}
	}
}

func TestCreateSandboxStreamsValidationError(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Runner = fakeRunner{}

	client.PostJSON("/api/sandboxes", map[string]any{
		"agent": "not an agent", "workspace": "", "name": "",
	}).AssertBadRequest().AssertJSON(map[string]any{"kind": "invalid-agent"})
}

func TestCreateSandboxStreamsCommandFailure(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Runner = fakeRunner{err: &sbx.Error{ExitCode: 1, Stderr: "boom"}}

	res := client.PostJSON("/api/sandboxes", map[string]any{
		"agent": "shell", "workspace": "", "name": "",
	}).AssertOK()
	if !strings.Contains(res.Body, "event: error") || !strings.Contains(res.Body, "command-failed") {
		t.Fatalf("body = %s, want an error event", res.Body)
	}
}

func TestSandboxActionWrongMethodIs405(t *testing.T) {
	client := tests.New(t)

	for _, action := range []string{"stop", "exec", "remove"} {
		client.Get("/api/sandboxes/demo/" + action).AssertStatus(http.StatusMethodNotAllowed)
	}
}

func TestUnknownSandboxActionIs404(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/api/sandboxes/demo/restart").
		AssertNotFound().
		AssertJSON(map[string]any{"kind": "not-found"})
}

func TestDefaultSettings(t *testing.T) {
	client := tests.New(t)

	res := client.GetJSON("/api/settings").AssertOK()
	if !strings.Contains(res.Body, `"binary":"sbx"`) || !strings.Contains(res.Body, `"timeoutSeconds":15`) {
		t.Fatalf("body = %s", res.Body)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	client := tests.New(t)

	client.PutJSON("/api/settings", map[string]any{
		"binary": "/opt/homebrew/bin/sbx", "cloud": true, "timeoutSeconds": 30,
	}).AssertOK()

	res := client.GetJSON("/api/settings").AssertOK()
	var payload struct {
		Settings settings.Settings `json:"settings"`
		Path     string            `json:"path"`
	}
	if err := json.Unmarshal([]byte(res.Body), &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !payload.Settings.Cloud || payload.Settings.TimeoutSeconds != 30 || payload.Path == "" {
		t.Fatalf("settings not persisted: %+v", payload)
	}
}

func TestPutSettingsRejectsBadBodies(t *testing.T) {
	client := tests.New(t)

	client.PutJSON("/api/settings", map[string]any{"timeoutSeconds": 0, "binary": "sbx", "cloud": false}).
		AssertOK()
	client.PutJSON("/api/settings", map[string]any{"binary": "sbx", "cloud": false, "timeoutSeconds": 999}).
		AssertBadRequest().
		AssertJSON(map[string]any{"kind": "invalid-settings"})
}
