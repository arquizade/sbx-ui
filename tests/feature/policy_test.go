package feature_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"sbx-ui/sbx"
	"sbx-ui/services"
	"sbx-ui/tests"
)

func TestPolicyParsesRules(t *testing.T) {
	raw := `{"rules":[{"id":"default-ai-services","name":"default-ai-services","decision":"allow",` +
		`"resource_type":"network","resources":["claude.com:443"],"editable":false,` +
		`"provenance":{"created_via":"default"},"actions":["net:connect:tcp"]}]}`
	client := tests.New(t)
	services.From(client.Context()).Runner = fakeRunner{stdout: raw}

	res := client.GetJSON("/api/policy").AssertOK()
	var got struct {
		Rules []sbx.PolicyRule `json:"rules"`
	}
	if err := json.Unmarshal([]byte(res.Body), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.Rules) != 1 || got.Rules[0].Provenance == nil || got.Rules[0].Provenance.CreatedVia != "default" {
		t.Fatalf("unexpected payload: %+v", got)
	}
}

func TestPolicyAllowAndDeny(t *testing.T) {
	cases := []struct {
		name     string
		path     string
		sandbox  string
		hosts    []string
		wantArgs []string
	}{
		{
			name: "allow global", path: "/api/policy/allow", hosts: []string{"a.com:443", "b.com:443"},
			wantArgs: []string{"sbx", "--no-input", "policy", "allow", "network", "a.com:443,b.com:443"},
		},
		{
			name: "deny in sandbox", path: "/api/policy/deny", sandbox: "demo", hosts: []string{"bad.com"},
			wantArgs: []string{"sbx", "--no-input", "policy", "deny", "network", "--sandbox", "demo", "bad.com"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runner := &recordingRunner{}
			client := tests.New(t)
			services.From(client.Context()).Runner = runner

			body := map[string]any{"hosts": tc.hosts}
			if tc.sandbox != "" {
				body["sandbox"] = tc.sandbox
			}
			client.PostJSON(tc.path, body).AssertOK()

			if len(runner.calls) != 1 || !equal(runner.calls[0], tc.wantArgs) {
				t.Fatalf("calls = %q, want %q", runner.calls, tc.wantArgs)
			}
		})
	}
}

func TestPolicyMutationRejectsBadInput(t *testing.T) {
	client := tests.New(t)

	client.PostJSON("/api/policy/allow", map[string]any{"hosts": []string{}}).
		AssertBadRequest().
		AssertJSON(map[string]any{"kind": "invalid-hosts"})

	client.PostJSON("/api/policy/allow", map[string]any{"hosts": []string{"-x"}}).
		AssertBadRequest().
		AssertJSON(map[string]any{"kind": "invalid-host"})

	client.PostJSON("/api/policy/allow", map[string]any{"sandbox": "a b", "hosts": []string{"a.com"}}).
		AssertBadRequest().
		AssertJSON(map[string]any{"kind": "invalid-name"})
}

func TestPolicyCheck(t *testing.T) {
	runner := &recordingRunner{res: sbx.Result{Stdout: "allowed"}}
	client := tests.New(t)
	services.From(client.Context()).Runner = runner

	res := client.GetJSON("/api/policy/check?target=api.example.com:443&sandbox=demo").AssertOK()
	if !strings.Contains(res.Body, `"result":"allowed"`) {
		t.Fatalf("body = %s", res.Body)
	}
	want := []string{"sbx", "--no-input", "policy", "check", "network", "--sandbox", "demo", "api.example.com:443"}
	if len(runner.calls) != 1 || !equal(runner.calls[0], want) {
		t.Fatalf("calls = %q, want %q", runner.calls, want)
	}

	client.GetJSON("/api/policy/check?target=").
		AssertStatus(http.StatusBadRequest).
		AssertJSON(map[string]any{"kind": "invalid-target"})
}

func equal(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}
