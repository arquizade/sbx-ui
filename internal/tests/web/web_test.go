package webtest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"sbx-ui/internal/sbx"
	"sbx-ui/internal/settings"
	"sbx-ui/internal/terminal"
	"sbx-ui/internal/web"
)

type fakeRunner struct {
	stdout string
	err    error
}

func (f fakeRunner) Run(context.Context, string, ...string) (sbx.Result, error) {
	return sbx.Result{Stdout: f.stdout, ExitCode: 0}, f.err
}

type recordingRunner struct {
	calls [][]string
	res   sbx.Result
	err   error
}

func (f *recordingRunner) Run(_ context.Context, name string, args ...string) (sbx.Result, error) {
	f.calls = append(f.calls, append([]string{name}, args...))
	return f.res, f.err
}

func newTestServer(t *testing.T, runner sbx.Runner) (*web.Server, *settings.Store) {
	t.Helper()
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatalf("settings.Open: %v", err)
	}
	assets := fstest.MapFS{"index.html": &fstest.MapFile{Data: []byte("<html>ui</html>")}}
	srv := web.New(store, assets)
	srv.Runner = runner
	return srv, store
}

func get(t *testing.T, srv *web.Server, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

func do(t *testing.T, srv *web.Server, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

type statusPayload struct {
	OK           bool   `json:"ok"`
	UIVersion    string `json:"uiVersion"`
	Version      string `json:"version"`
	Binary       string `json:"binary"`
	Cloud        bool   `json:"cloud"`
	SettingsPath string `json:"settingsPath"`
	Error        string `json:"error"`
	Kind         string `json:"kind"`
	CheckedAt    string `json:"checkedAt"`
}

type errorPayload struct {
	Error string `json:"error"`
	Kind  string `json:"kind"`
}

type sandboxesPayload struct {
	Sandboxes []sbx.Sandbox `json:"sandboxes"`
	Count     int           `json:"count"`
	FetchedAt string        `json:"fetchedAt"`
}

type policyPayload struct {
	Rules     []sbx.PolicyRule `json:"rules"`
	FetchedAt string           `json:"fetchedAt"`
}

func TestRequestLoggingIsOptIn(t *testing.T) {
	srv := mustServer(t, fakeRunner{})
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })

	get(t, srv, "/api/status")
	if logs.Len() != 0 {
		t.Fatalf("default request logging wrote %q", logs.String())
	}

	srv.LogRequests = true
	get(t, srv, "/api/status")
	if got := logs.String(); !strings.Contains(got, `"GET" "/api/status" 200`) {
		t.Fatalf("access log = %q, want a GET /api/status line", got)
	}
}

func TestSandboxesParsesJSON(t *testing.T) {
	raw := `[{"name":"shell-ai-core","id":"62ee6ae4","agent":"shell","status":"stopped",` +
		`"last_used_at":"2026-11-16T22:13:35Z","mounts":["/a:/a"],"workspaces":["/a"],` +
		`"created_at":"2026-11-08T00:00:25Z"}]`
	rec := get(t, mustServer(t, fakeRunner{stdout: raw}), "/api/sandboxes")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body)
	}
	var got sandboxesPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Count != 1 || got.Sandboxes[0].Name != "shell-ai-core" {
		t.Fatalf("unexpected payload: %+v", got)
	}
	if got.Sandboxes[0].Mounts[0] != "/a:/a" {
		t.Fatalf("mounts not decoded: %+v", got.Sandboxes[0])
	}
}

func mustServer(t *testing.T, runner sbx.Runner) *web.Server {
	t.Helper()
	srv, _ := newTestServer(t, runner)
	return srv
}

func TestEmptyOutputBecomesEmptyArrays(t *testing.T) {
	srv := mustServer(t, fakeRunner{stdout: ""})

	cases := []struct {
		path  string
		field string
	}{
		{"/api/sandboxes", "sandboxes"},
		{"/api/policy", "rules"},
		{"/api/activity", "allowed"},
		{"/api/activity", "blocked"},
	}

	for _, tc := range cases {
		rec := get(t, srv, tc.path)
		var body map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s decode: %v", tc.path, err)
		}
		if got := string(body[tc.field]); got != "[]" {
			t.Fatalf("%s %s = %s, want []", tc.path, tc.field, got)
		}
	}
}

func TestMissingBinaryMapsTo503(t *testing.T) {
	rec := get(t, mustServer(t, fakeRunner{err: &sbx.Error{ExitCode: -1, Err: exec.ErrNotFound}}), "/api/policy")

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503; body %s", rec.Code, rec.Body)
	}
	var got errorPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Kind != "not-installed" {
		t.Fatalf("kind = %q, want not-installed", got.Kind)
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
			rec := get(t, mustServer(t, fakeRunner{err: tc.err}), "/api/sandboxes")
			if rec.Code != tc.code {
				t.Fatalf("status = %d, want %d", rec.Code, tc.code)
			}
			var got errorPayload
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if got.Kind != tc.kind {
				t.Fatalf("kind = %q, want %q", got.Kind, tc.kind)
			}
		})
	}
}

func TestStatusReportsMissingBinaryAsData(t *testing.T) {
	rec := get(t, mustServer(t, fakeRunner{err: &sbx.Error{ExitCode: -1, Err: exec.ErrNotFound}}), "/api/status")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var got statusPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.OK || got.Kind != "not-installed" || got.Error == "" {
		t.Fatalf("payload = %+v, want ok=false, kind=not-installed, error set", got)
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
			srv, store := newTestServer(t, runner)
			if tc.cloud {
				if err := store.Save(settings.Settings{Binary: "sbx", Cloud: true, TimeoutSeconds: 15}); err != nil {
					t.Fatalf("save settings: %v", err)
				}
			}

			rec := do(t, srv, http.MethodPost, "/api/sandboxes/demo/"+tc.action, "")
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body)
			}
			var got struct {
				OK     bool   `json:"ok"`
				Name   string `json:"name"`
				Action string `json:"action"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if !got.OK || got.Name != "demo" || got.Action != tc.action {
				t.Fatalf("payload = %+v", got)
			}
			if len(runner.calls) != 1 || !slices.Equal(runner.calls[0], tc.want) {
				t.Fatalf("calls = %q, want %q", runner.calls, tc.want)
			}
		})
	}
}

func TestSandboxActionRejectsInvalidNames(t *testing.T) {
	cases := []struct {
		label string
		name  string
	}{
		{"flag-like", "--force"},
		{"space", "a b"},
		{"too long", strings.Repeat("x", 129)},
	}

	for _, tc := range cases {
		t.Run(tc.label, func(t *testing.T) {
			runner := &recordingRunner{}
			rec := do(t, mustServer(t, runner), http.MethodPost,
				"/api/sandboxes/"+url.PathEscape(tc.name)+"/start", "")
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body %s", rec.Code, rec.Body)
			}
			var got errorPayload
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if got.Kind != "invalid-name" {
				t.Fatalf("kind = %q, want invalid-name", got.Kind)
			}
			if len(runner.calls) != 0 {
				t.Fatalf("runner was called for an invalid name: %q", runner.calls)
			}
		})
	}
}

func TestSandboxActionFailureMapsToBadGateway(t *testing.T) {
	rec := do(t, mustServer(t, fakeRunner{err: &sbx.Error{ExitCode: 1}}), http.MethodPost,
		"/api/sandboxes/demo/start", "")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502; body %s", rec.Code, rec.Body)
	}
	var got errorPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Kind != "command-failed" {
		t.Fatalf("kind = %q, want command-failed", got.Kind)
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
			srv, store := newTestServer(t, fakeRunner{})
			if tc.cloud {
				if err := store.Save(settings.Settings{Binary: "sbx", Cloud: true, TimeoutSeconds: 15}); err != nil {
					t.Fatalf("save settings: %v", err)
				}
			}
			var got string
			srv.Terminal = func(_ context.Context, command string) error {
				got = command
				return nil
			}

			rec := do(t, srv, http.MethodPost, "/api/sandboxes/demo/exec", "")
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body)
			}
			var payload struct {
				OK     bool   `json:"ok"`
				Name   string `json:"name"`
				Action string `json:"action"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if !payload.OK || payload.Name != "demo" || payload.Action != "exec" {
				t.Fatalf("payload = %+v", payload)
			}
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
			srv, _ := newTestServer(t, fakeRunner{})
			srv.Terminal = func(context.Context, string) error { return tc.err }

			rec := do(t, srv, http.MethodPost, "/api/sandboxes/demo/exec", "")
			if rec.Code != tc.code {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tc.code, rec.Body)
			}
			var got errorPayload
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if got.Kind != tc.kind {
				t.Fatalf("kind = %q, want %q", got.Kind, tc.kind)
			}
		})
	}
}

func TestExecSandboxRejectsInvalidName(t *testing.T) {
	called := false
	srv, _ := newTestServer(t, fakeRunner{})
	srv.Terminal = func(context.Context, string) error {
		called = true
		return nil
	}

	rec := do(t, srv, http.MethodPost, "/api/sandboxes/--force/exec", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body %s", rec.Code, rec.Body)
	}
	if called {
		t.Fatal("terminal was opened for an invalid name")
	}
}

func TestSandboxActionWrongMethodIs405(t *testing.T) {
	for _, action := range []string{"stop", "exec", "remove"} {
		t.Run(action, func(t *testing.T) {
			rec := get(t, mustServer(t, fakeRunner{}), "/api/sandboxes/demo/"+action)
			if rec.Code != http.StatusMethodNotAllowed {
				t.Fatalf("status = %d, want 405; body %s", rec.Code, rec.Body)
			}
			if allow := rec.Header().Get("Allow"); allow != http.MethodPost {
				t.Fatalf("Allow = %q, want POST", allow)
			}
		})
	}
}

func TestUnknownSandboxActionIs404(t *testing.T) {
	rec := get(t, mustServer(t, fakeRunner{}), "/api/sandboxes/demo/restart")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body %s", rec.Code, rec.Body)
	}
}

func TestPolicyParsesRules(t *testing.T) {
	raw := `{"rules":[{"id":"default-ai-services","name":"default-ai-services","decision":"allow",` +
		`"resource_type":"network","resources":["claude.com:443"],"editable":false,` +
		`"provenance":{"created_via":"default"},"actions":["net:connect:tcp"]}]}`
	rec := get(t, mustServer(t, fakeRunner{stdout: raw}), "/api/policy")

	var got policyPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.Rules) != 1 || got.Rules[0].Provenance.CreatedVia != "default" {
		t.Fatalf("unexpected payload: %+v", got)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	srv := mustServer(t, fakeRunner{})

	rec := do(t, srv, http.MethodPut, "/api/settings",
		`{"binary":"/opt/homebrew/bin/sbx","cloud":true,"timeoutSeconds":30}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, want 200; body %s", rec.Code, rec.Body)
	}

	got := get(t, srv, "/api/settings")
	var resp struct {
		Settings settings.Settings `json:"settings"`
		Path     string            `json:"path"`
	}
	if err := json.Unmarshal(got.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !resp.Settings.Cloud || resp.Settings.TimeoutSeconds != 30 {
		t.Fatalf("settings not persisted: %+v", resp.Settings)
	}
}

func TestPutSettingsRejectsBadBodies(t *testing.T) {
	srv := mustServer(t, fakeRunner{})

	cases := []struct {
		name string
		body string
	}{
		{"unknown field", `{"nope":1}`},
		{"malformed json", `{"binary":`},
		{"oversized", `{"binary":"` + strings.Repeat("a", 20<<10) + `"}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if rec := do(t, srv, http.MethodPut, "/api/settings", tc.body); rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
		})
	}
}

func TestSettingsReadFailureIs500(t *testing.T) {
	srv, store := newTestServer(t, fakeRunner{})
	if err := os.Mkdir(store.Path(), 0o755); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/api/status", "/api/settings", "/api/sandboxes"} {
		rec := get(t, srv, path)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("%s status = %d, want 500", path, rec.Code)
		}
		var got errorPayload
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
			t.Fatalf("%s decode: %v", path, err)
		}
		if got.Kind != "settings" {
			t.Fatalf("%s kind = %q, want settings", path, got.Kind)
		}
	}
}

func TestPutSettingsReportsSaveFailure(t *testing.T) {
	srv, store := newTestServer(t, fakeRunner{})
	if err := os.RemoveAll(filepath.Dir(store.Path())); err != nil {
		t.Fatal(err)
	}

	rec := do(t, srv, http.MethodPut, "/api/settings",
		`{"binary":"sbx","cloud":false,"timeoutSeconds":15}`)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	var got errorPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Kind != "settings" {
		t.Fatalf("kind = %q, want settings", got.Kind)
	}
}

func TestKnownPathWrongMethodIs405(t *testing.T) {
	srv := mustServer(t, fakeRunner{})

	rec := do(t, srv, http.MethodPost, "/api/sandboxes", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405; body %s", rec.Code, rec.Body)
	}
	if allow := rec.Header().Get("Allow"); allow != http.MethodGet {
		t.Fatalf("Allow = %q, want GET", allow)
	}
}

func TestSettingsPathListsBothMethods(t *testing.T) {
	rec := do(t, mustServer(t, fakeRunner{}), http.MethodPost, "/api/settings", "")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
	if allow := rec.Header().Get("Allow"); !strings.Contains(allow, "PUT") {
		t.Fatalf("Allow = %q, want it to include PUT", allow)
	}
}

func TestUnknownAPIPathIs404(t *testing.T) {
	rec := get(t, mustServer(t, fakeRunner{}), "/api/does-not-exist")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404; body %s", rec.Code, rec.Body)
	}
}

func TestUnknownRouteServesIndex(t *testing.T) {
	rec := get(t, mustServer(t, fakeRunner{}), "/some/deep/route")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if rec.Body.String() != "<html>ui</html>" {
		t.Fatalf("body = %q, want index.html", rec.Body.String())
	}
}

func TestStaticServesFiles(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := web.New(store, fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<html>ui</html>")},
		"app.js":     &fstest.MapFile{Data: []byte("console.log(1)")},
	})

	rec := get(t, srv, "/app.js")
	if rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" {
		t.Fatalf("asset = %d %q, want the file contents", rec.Code, rec.Body.String())
	}
}

func TestStaticReportsMissingAssets(t *testing.T) {
	store, err := settings.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv := web.New(store, fstest.MapFS{})

	rec := get(t, srv, "/")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "npm --prefix web run build") {
		t.Fatalf("body = %q, want the build hint", rec.Body.String())
	}
}
