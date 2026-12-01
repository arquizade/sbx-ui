package webtest

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"sbx-ui/internal/sbx"
	"sbx-ui/internal/terminal"
	"sbx-ui/internal/web"
)

type streamRunner struct {
	calls  [][]string
	events []sbx.StreamEvent
	err    error
}

func (f *streamRunner) Run(context.Context, string, ...string) (sbx.Result, error) {
	return sbx.Result{}, f.err
}

func (f *streamRunner) Stream(_ context.Context, name string, args []string, emit func(sbx.StreamEvent) error) error {
	f.calls = append(f.calls, append([]string{name}, args...))
	for _, event := range f.events {
		if err := emit(event); err != nil {
			return err
		}
	}
	return f.err
}

func authRequest(t *testing.T, srv *web.Server, method, path, body string, headers map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	for _, cookie := range cookies {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	return rec
}

func TestAuthRejectsMissingToken(t *testing.T) {
	srv := mustServer(t, fakeRunner{})
	srv.AuthToken = "secret"

	rec := authRequest(t, srv, http.MethodGet, "/api/status", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "authentication required") {
		t.Fatalf("body = %q", rec.Body.String())
	}

	rec = authRequest(t, srv, http.MethodGet, "/", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("static status = %d, want 401", rec.Code)
	}
}

func TestAuthBootstrapCookieAndBearer(t *testing.T) {
	srv := mustServer(t, fakeRunner{stdout: "sbx version v0.54.1"})
	srv.AuthToken = "secret"

	rec := authRequest(t, srv, http.MethodGet, "/?token=secret", "", nil)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("bootstrap status = %d, want 303; body %s", rec.Code, rec.Body)
	}
	if location := rec.Header().Get("Location"); location != "/" {
		t.Fatalf("Location = %q, want /", location)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "sbx-ui-token" {
		t.Fatalf("cookies = %+v, want one auth cookie", cookies)
	}

	rec = authRequest(t, srv, http.MethodGet, "/api/status", "", nil, cookies[0])
	if rec.Code != http.StatusOK {
		t.Fatalf("cookie status = %d, want 200", rec.Code)
	}

	rec = authRequest(t, srv, http.MethodGet, "/api/status", "", map[string]string{
		"Authorization": "Bearer secret",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("bearer status = %d, want 200", rec.Code)
	}

	rec = authRequest(t, srv, http.MethodGet, "/api/status", "", nil, &http.Cookie{Name: "sbx-ui-token", Value: "wrong"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong cookie status = %d, want 401", rec.Code)
	}

	rec = authRequest(t, srv, http.MethodGet, "/?token=wrong", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong query status = %d, want 401", rec.Code)
	}

	rec = authRequest(t, srv, http.MethodGet, "/api/status", "", nil, &http.Cookie{Name: "sbx-ui-token"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("empty cookie status = %d, want 401", rec.Code)
	}
}

func TestAuthRejectsCrossOrigin(t *testing.T) {
	srv := mustServer(t, fakeRunner{})
	srv.AuthToken = "secret"
	cookie := &http.Cookie{Name: "sbx-ui-token", Value: "secret"}

	cases := []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{"cross-site fetch", map[string]string{"Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"foreign origin", map[string]string{"Origin": "https://evil.example"}, http.StatusForbidden},
		{"malformed origin", map[string]string{"Origin": "http://[::1"}, http.StatusForbidden},
		{"same origin", map[string]string{"Origin": "http://example.com", "Host": "example.com"}, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := authRequest(t, srv, http.MethodGet, "/api/status", "", tc.headers, cookie)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tc.want, rec.Body)
			}
		})
	}
}

func TestPolicyMutations(t *testing.T) {
	cases := []struct {
		name string
		path string
		body string
		want []string
	}{
		{
			name: "allow",
			path: "/api/policy/allow",
			body: `{"sandbox":"demo","hosts":["api.example.com:443","cdn.example.net"]}`,
			want: []string{"sbx", "--no-input", "policy", "allow", "network", "--sandbox", "demo", "api.example.com:443,cdn.example.net"},
		},
		{
			name: "deny",
			path: "/api/policy/deny",
			body: `{"hosts":["evil.example.com"]}`,
			want: []string{"sbx", "--no-input", "policy", "deny", "network", "evil.example.com"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runner := &recordingRunner{}
			rec := do(t, mustServer(t, runner), http.MethodPost, tc.path, tc.body)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body)
			}
			if len(runner.calls) != 1 || strings.Join(runner.calls[0], "|") != strings.Join(tc.want, "|") {
				t.Fatalf("calls = %q, want %q", runner.calls, tc.want)
			}
		})
	}
}

func TestPolicyMutationValidation(t *testing.T) {
	cases := []struct {
		name string
		body string
		kind string
	}{
		{"bad json", `{`, "invalid-body"},
		{"unknown field", `{"nope":1}`, "invalid-body"},
		{"bad sandbox", `{"sandbox":"a b","hosts":["x"]}`, "invalid-name"},
		{"no hosts", `{"hosts":[]}`, "invalid-hosts"},
		{"bad host", `{"hosts":["two words"]}`, "invalid-host"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, mustServer(t, fakeRunner{}), http.MethodPost, "/api/policy/allow", tc.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body %s", rec.Code, rec.Body)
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

func TestPolicyCheckAndApprovalFailures(t *testing.T) {
	if rec := get(t, mustServer(t, fakeRunner{err: &sbx.Error{ExitCode: 1}}), "/api/policy/check?target=x"); rec.Code != http.StatusBadGateway {
		t.Fatalf("policy check failure = %d, want 502", rec.Code)
	}
	if rec := get(t, mustServer(t, fakeRunner{err: &sbx.Error{ExitCode: 1}}), "/api/approvals/abc"); rec.Code != http.StatusBadGateway {
		t.Fatalf("inspect failure = %d, want 502", rec.Code)
	}
	if rec := do(t, mustServer(t, fakeRunner{err: &sbx.Error{ExitCode: 1}}), http.MethodPost,
		"/api/approvals/abc/respond", `{"option":"allow"}`); rec.Code != http.StatusBadGateway {
		t.Fatalf("respond failure = %d, want 502", rec.Code)
	}
}

func TestPolicyCheckAndMutationFailure(t *testing.T) {
	runner := &recordingRunner{res: sbx.Result{Stdout: "Denied"}}
	rec := get(t, mustServer(t, runner), "/api/policy/check?target=api.example.com:443&sandbox=demo")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Denied") {
		t.Fatalf("check = %d %s", rec.Code, rec.Body)
	}
	if len(runner.calls) != 1 || strings.Join(runner.calls[0], "|") != "sbx|--no-input|policy|check|network|--sandbox|demo|api.example.com:443" {
		t.Fatalf("calls = %q", runner.calls)
	}

	for _, path := range []string{
		"/api/policy/check",
		"/api/policy/check?target=two%20words",
		"/api/policy/check?target=x&sandbox=a%20b",
	} {
		if rec := get(t, mustServer(t, fakeRunner{}), path); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s status = %d, want 400", path, rec.Code)
		}
	}

	rec = do(t, mustServer(t, fakeRunner{err: &sbx.Error{ExitCode: 1}}), http.MethodPost, "/api/policy/allow",
		`{"hosts":["x"]}`)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("failure status = %d, want 502", rec.Code)
	}
}

func TestApprovalsEndpoints(t *testing.T) {
	approvalJSON := `[{"id":"network:abc","sandbox_name":"demo","title":"example.com:443",` +
		`"detail":"blocked","created_at":"2026-11-29T19:36:07Z","options":[{"id":"allow","label":"Allow"}]}]`
	runner := &recordingRunner{res: sbx.Result{Stdout: approvalJSON}}
	srv := mustServer(t, runner)

	rec := get(t, srv, "/api/approvals")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "network:abc") {
		t.Fatalf("list = %d %s", rec.Code, rec.Body)
	}

	runner.res = sbx.Result{Stdout: "inspection text"}
	rec = get(t, srv, "/api/approvals/network:abc")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "inspection text") {
		t.Fatalf("inspect = %d %s", rec.Code, rec.Body)
	}

	rec = do(t, srv, http.MethodPost, "/api/approvals/network:abc/respond", `{"option":"allow"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("respond = %d %s", rec.Code, rec.Body)
	}
	if got := strings.Join(runner.calls[len(runner.calls)-1], "|"); got != "sbx|--no-input|policy|approval|respond|network:abc|--option|allow" {
		t.Fatalf("respond call = %q", got)
	}

	for _, tc := range []struct {
		method, path, body string
		code               int
		kind               string
	}{
		{http.MethodGet, "/api/approvals/bad%20id", "", http.StatusBadRequest, "invalid-id"},
		{http.MethodPost, "/api/approvals/bad%20id/respond", `{"option":"allow"}`, http.StatusBadRequest, "invalid-id"},
		{http.MethodPost, "/api/approvals/network:abc/respond", `{`, http.StatusBadRequest, "invalid-body"},
		{http.MethodPost, "/api/approvals/network:abc/respond", `{"option":"bad option"}`, http.StatusBadRequest, "invalid-option"},
	} {
		rec := do(t, srv, tc.method, tc.path, tc.body)
		if rec.Code != tc.code {
			t.Fatalf("%s %s = %d, want %d", tc.method, tc.path, rec.Code, tc.code)
		}
		var got errorPayload
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		if got.Kind != tc.kind {
			t.Fatalf("%s %s kind = %q, want %q", tc.method, tc.path, got.Kind, tc.kind)
		}
	}
}

func TestApprovalsEmptyAndFailure(t *testing.T) {
	rec := get(t, mustServer(t, fakeRunner{}), "/api/approvals")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"approvals":[]`) {
		t.Fatalf("empty = %d %s", rec.Code, rec.Body)
	}

	rec = get(t, mustServer(t, fakeRunner{err: &sbx.Error{Err: context.DeadlineExceeded}}), "/api/approvals")
	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("failure status = %d, want 504", rec.Code)
	}

	rec = get(t, mustServer(t, fakeRunner{stdout: "not-json"}), "/api/approvals")
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("parse failure = %d, want 502", rec.Code)
	}
}

func TestNewEndpointsReportSettingsFailures(t *testing.T) {
	cases := []struct{ method, path, body string }{
		{http.MethodPost, "/api/policy/allow", `{"hosts":["x"]}`},
		{http.MethodGet, "/api/policy/check?target=x", ""},
		{http.MethodGet, "/api/approvals/abc", ""},
		{http.MethodPost, "/api/approvals/abc/respond", `{"option":"allow"}`},
	}
	for _, tc := range cases {
		srv, store := newTestServer(t, fakeRunner{})
		if err := os.Mkdir(store.Path(), 0o755); err != nil {
			t.Fatal(err)
		}
		rec := do(t, srv, tc.method, tc.path, tc.body)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("%s %s = %d, want 500; body %s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
}

func TestCreateSandboxHandlesWriteFailure(t *testing.T) {
	srv, _ := newTestServer(t, &streamRunner{events: []sbx.StreamEvent{{Stream: "stdout", Data: "x\n"}}})
	req := httptest.NewRequest(http.MethodPost, "/api/sandboxes", strings.NewReader(`{"agent":"shell"}`))
	srv.Handler().ServeHTTP(failingHTTPWriter{}, req)
}

type failingHTTPWriter struct{}

func (failingHTTPWriter) Header() http.Header       { return make(http.Header) }
func (failingHTTPWriter) WriteHeader(int)           {}
func (failingHTTPWriter) Write([]byte) (int, error) { return 0, errors.New("write failed") }
func (failingHTTPWriter) Flush()                    {}

func TestApprovalWrongMethodIs405(t *testing.T) {
	cases := []struct{ method, path, allow string }{
		{http.MethodPost, "/api/approvals/abc", "GET"},
		{http.MethodGet, "/api/approvals/abc/respond", "POST"},
	}
	for _, tc := range cases {
		rec := do(t, mustServer(t, fakeRunner{}), tc.method, tc.path, "")
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("%s %s = %d, want 405", tc.method, tc.path, rec.Code)
		}
		if got := rec.Header().Get("Allow"); got != tc.allow {
			t.Fatalf("Allow = %q, want %q", got, tc.allow)
		}
	}
	if rec := get(t, mustServer(t, fakeRunner{}), "/api/approvals/abc/nope"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown approval route = %d, want 404", rec.Code)
	}
}

func TestCreateSandboxStreams(t *testing.T) {
	runner := &streamRunner{events: []sbx.StreamEvent{
		{Stream: "stdout", Data: "creating\n"},
		{Stream: "stderr", Data: "warning\n"},
	}}
	rec := do(t, mustServer(t, runner), http.MethodPost, "/api/sandboxes",
		`{"agent":"claude","workspace":"/tmp/ws","name":"demo"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	for _, want := range []string{"event: start", "creating", "warning", "event: done"} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q:\n%s", want, body)
		}
	}
	if len(runner.calls) != 1 || strings.Join(runner.calls[0], "|") != "sbx|--no-input|create|--no-progress|--name|demo|claude|/tmp/ws" {
		t.Fatalf("calls = %q", runner.calls)
	}
}

func TestCreateSandboxFailureStreamsError(t *testing.T) {
	runner := &streamRunner{events: []sbx.StreamEvent{{Stream: "stderr", Data: "bad\n"}}, err: errors.New("create failed")}
	rec := do(t, mustServer(t, runner), http.MethodPost, "/api/sandboxes", `{"agent":"shell"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "event: error") || !strings.Contains(rec.Body.String(), "create failed") {
		t.Fatalf("body = %s", rec.Body)
	}
}

func TestCreateSandboxValidation(t *testing.T) {
	cases := []struct{ name, body, kind string }{
		{"bad json", `{`, "invalid-body"},
		{"unknown field", `{"nope":1}`, "invalid-body"},
		{"bad agent", `{"agent":"a b"}`, "invalid-agent"},
		{"bad name", `{"agent":"shell","name":"a b"}`, "invalid-name"},
		{"relative workspace", `{"agent":"shell","workspace":"relative"}`, "invalid-workspace"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, mustServer(t, fakeRunner{}), http.MethodPost, "/api/sandboxes", tc.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400; body %s", rec.Code, rec.Body)
			}
			var got errorPayload
			_ = json.Unmarshal(rec.Body.Bytes(), &got)
			if got.Kind != tc.kind {
				t.Fatalf("kind = %q, want %q", got.Kind, tc.kind)
			}
		})
	}
}

func TestCreateSandboxSettingsAndStreamingFailures(t *testing.T) {
	srv, store := newTestServer(t, &streamRunner{})
	if err := os.Mkdir(store.Path(), 0o755); err != nil {
		t.Fatal(err)
	}
	rec := do(t, srv, http.MethodPost, "/api/sandboxes", `{"agent":"shell"}`)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("settings status = %d, want 500", rec.Code)
	}

	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/sandboxes", strings.NewReader(`{"agent":"shell"}`))
	noFlush := struct{ http.ResponseWriter }{ResponseWriter: recorder}
	srv, _ = newTestServer(t, &streamRunner{})
	srv.Handler().ServeHTTP(noFlush, req)
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("no-flush status = %d, want 500", recorder.Code)
	}
}

func TestRunSandboxOpensTerminal(t *testing.T) {
	srv, _ := newTestServer(t, fakeRunner{})
	var got string
	srv.Terminal = func(_ context.Context, command string) error {
		got = command
		return nil
	}
	rec := do(t, srv, http.MethodPost, "/api/sandboxes/demo/run", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", rec.Code, rec.Body)
	}
	if got != `'sbx' run --name 'demo'` {
		t.Fatalf("command = %q", got)
	}
	if !strings.Contains(rec.Body.String(), `"action":"run"`) {
		t.Fatalf("body = %s", rec.Body)
	}
}

func TestRunSandboxErrors(t *testing.T) {
	srv, _ := newTestServer(t, fakeRunner{})
	srv.Terminal = func(context.Context, string) error { return errors.New("boom") }
	if rec := do(t, srv, http.MethodPost, "/api/sandboxes/demo/run", ""); rec.Code != http.StatusBadGateway {
		t.Fatalf("terminal failure = %d, want 502", rec.Code)
	}
	srv.Terminal = func(context.Context, string) error { return terminal.ErrUnsupported }
	if rec := do(t, srv, http.MethodPost, "/api/sandboxes/demo/run", ""); rec.Code != http.StatusNotImplemented {
		t.Fatalf("unsupported = %d, want 501", rec.Code)
	}
	if rec := do(t, srv, http.MethodPost, "/api/sandboxes/--force/run", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid name = %d, want 400", rec.Code)
	}

	srv, store := newTestServer(t, fakeRunner{})
	if err := os.Mkdir(store.Path(), 0o755); err != nil {
		t.Fatal(err)
	}
	if rec := do(t, srv, http.MethodPost, "/api/sandboxes/demo/run", ""); rec.Code != http.StatusInternalServerError {
		t.Fatalf("settings failure = %d, want 500", rec.Code)
	}
}
