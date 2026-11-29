package terminaltest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"sbx-ui/internal/terminal"
)

func TestOpenSendsAppleScript(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Terminal.app is macOS only")
	}

	dir := t.TempDir()
	capture := filepath.Join(t.TempDir(), "args")
	script := filepath.Join(dir, "osascript")
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$CAPTURE\"\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake osascript: %v", err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("CAPTURE", capture)

	command := `echo "hi" \ world`
	if err := terminal.Open(context.Background(), command); err != nil {
		t.Fatalf("Open: %v", err)
	}

	data, err := os.ReadFile(capture)
	if err != nil {
		t.Fatalf("read captured arguments: %v", err)
	}
	got := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	want := []string{
		"-e",
		`tell application "Terminal" to do script "echo \"hi\" \\ world"`,
		"-e",
		`tell application "Terminal" to activate`,
	}
	if !slices.Equal(got, want) {
		t.Fatalf("osascript args = %q, want %q", got, want)
	}
}

func TestOpenReportsAppleScriptFailure(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("Terminal.app is macOS only")
	}

	dir := t.TempDir()
	script := filepath.Join(dir, "osascript")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho \"osascript failed\" >&2\nexit 7\n"), 0o755); err != nil {
		t.Fatalf("write fake osascript: %v", err)
	}
	t.Setenv("PATH", dir)

	err := terminal.Open(context.Background(), "echo hi")
	if err == nil {
		t.Fatal("Open = nil error, want the osascript failure")
	}
	if !strings.Contains(err.Error(), "open Terminal") || !strings.Contains(err.Error(), "osascript failed") {
		t.Fatalf("error = %q, want the launcher and stderr", err)
	}
}

func TestOpenUnsupportedPlatform(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("the unsupported branch is compiled out on macOS")
	}
	if err := terminal.Open(context.Background(), "echo hi"); !errors.Is(err, terminal.ErrUnsupported) {
		t.Fatalf("Open error = %v, want ErrUnsupported", err)
	}
}
