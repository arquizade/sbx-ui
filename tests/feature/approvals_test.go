package feature_test

import (
	"strings"
	"testing"

	"sbx-ui/sbx"
	"sbx-ui/services"
	"sbx-ui/tests"
)

func TestApprovalsAreListed(t *testing.T) {
	raw := `[{"id":"a-1","sandbox_name":"demo","title":"Allow api.example.com?","detail":"port 443",` +
		`"created_at":"2026-11-29T17:55:00Z","options":[{"id":"allow","label":"Allow"}]}]`
	client := tests.New(t)
	services.From(client.Context()).Runner = fakeRunner{stdout: raw}

	res := client.GetJSON("/api/approvals").AssertOK()
	if !strings.Contains(res.Body, `"id":"a-1"`) || !strings.Contains(res.Body, `"label":"Allow"`) {
		t.Fatalf("body = %s", res.Body)
	}
}

func TestApprovalInspectAndRespond(t *testing.T) {
	runner := &recordingRunner{res: sbx.Result{Stdout: "Requested api.example.com:443"}}
	client := tests.New(t)
	services.From(client.Context()).Runner = runner

	res := client.GetJSON("/api/approvals/a-1").AssertOK()
	if !strings.Contains(res.Body, `"inspection":"Requested api.example.com:443"`) {
		t.Fatalf("inspect body = %s", res.Body)
	}

	client.PostJSON("/api/approvals/a-1/respond", map[string]any{"option": "allow"}).AssertOK()
	want := []string{"sbx", "--no-input", "policy", "approval", "respond", "a-1", "--option", "allow"}
	if len(runner.calls) != 2 || !equal(runner.calls[1], want) {
		t.Fatalf("calls = %q, want %q", runner.calls, want)
	}
}

func TestApprovalRejectsInvalidIDs(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/api/approvals/%20bad").
		AssertBadRequest().
		AssertJSON(map[string]any{"kind": "invalid-id"})

	client.PostJSON("/api/approvals/a-1/respond", map[string]any{"option": "bad option"}).
		AssertBadRequest().
		AssertJSON(map[string]any{"kind": "invalid-option"})
}
