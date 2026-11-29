package sbxtest

import (
	"context"
	"strings"
	"testing"

	"sbx-ui/internal/sbx"
)

// Pointing the client at `echo` exercises both defaults — a non-"sbx" binary
// path and the nil-Runner fallback to ExecRunner — without needing the real
// CLI installed.
func TestClientDefaultsToExecRunnerAndCustomBinary(t *testing.T) {
	out, err := (sbx.Client{Binary: "echo"}).ListSandboxes(context.Background())
	if err != nil {
		t.Fatalf("ListSandboxes: %v", err)
	}
	if strings.TrimSpace(out) != "--no-input ls" {
		t.Fatalf("output = %q, want the argv echoed back", out)
	}
}
