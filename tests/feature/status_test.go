package feature_test

import (
	"encoding/json"
	"os/exec"
	"testing"

	"sbx-ui/sbx"
	"sbx-ui/services"
	"sbx-ui/tests"
)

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

func decodeStatus(t *testing.T, body string) statusPayload {
	t.Helper()
	var got statusPayload
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("decode status: %v\n%s", err, body)
	}
	return got
}

func TestStatusReportsTheCLIVersion(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Runner = fakeRunner{stdout: "sbx version v0.54.1 3df896d"}

	res := client.GetJSON("/api/status").AssertOK()
	got := decodeStatus(t, res.Body)

	if !got.OK || got.Version != "sbx version v0.54.1 3df896d" {
		t.Fatalf("payload = %+v", got)
	}
	if got.UIVersion == "" || got.Binary != "sbx" || got.SettingsPath == "" || got.CheckedAt == "" {
		t.Fatalf("missing metadata: %+v", got)
	}
}

func TestStatusReportsMissingBinaryAsData(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Runner = fakeRunner{err: &sbx.Error{ExitCode: -1, Err: exec.ErrNotFound}}

	res := client.GetJSON("/api/status").AssertOK()
	got := decodeStatus(t, res.Body)

	if got.OK || got.Kind != "not-installed" || got.Error == "" {
		t.Fatalf("payload = %+v, want ok=false, kind=not-installed, error set", got)
	}
}
