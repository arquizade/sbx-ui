package browsertest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"sbx-ui/internal/browser"
)

func TestCommand(t *testing.T) {
	const target = "http://127.0.0.1:8787/?a=1&b=2"

	cases := []struct {
		name     string
		goos     string
		wantName string
		wantArgs []string
		wantErr  error
	}{
		{"macOS", "darwin", "open", []string{target}, nil},
		{"Linux", "linux", "xdg-open", []string{target}, nil},
		{"Windows", "windows", "rundll32", []string{"url.dll,FileProtocolHandler", target}, nil},
		{"unsupported", "plan9", "", nil, browser.ErrUnsupported},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			name, args, err := browser.Command(tc.goos, target)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if name != tc.wantName {
				t.Fatalf("name = %q, want %q", name, tc.wantName)
			}
			if !slices.Equal(args, tc.wantArgs) {
				t.Fatalf("args = %q, want %q", args, tc.wantArgs)
			}
		})
	}
}

func TestOpenUsesPlatformCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake opener is a shell script")
	}

	target := "http://127.0.0.1:8787/?a=1&b=2"
	name, _, err := browser.Command(runtime.GOOS, target)
	if err != nil {
		t.Fatalf("Command(%q): %v", runtime.GOOS, err)
	}

	dir := t.TempDir()
	capture := filepath.Join(t.TempDir(), "args")
	script := filepath.Join(dir, name)
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$CAPTURE\"\n"), 0o755); err != nil {
		t.Fatalf("write fake opener: %v", err)
	}
	t.Setenv("PATH", dir)
	t.Setenv("CAPTURE", capture)

	if err := browser.Open(context.Background(), target); err != nil {
		t.Fatalf("Open: %v", err)
	}

	got, err := os.ReadFile(capture)
	if err != nil {
		t.Fatalf("read captured arguments: %v", err)
	}
	if strings.TrimSpace(string(got)) != target {
		t.Fatalf("opener received %q, want %q", got, target)
	}
}

func TestOpenReportsOpenerOutput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake opener is a shell script")
	}

	target := "http://127.0.0.1:8787"
	name, _, err := browser.Command(runtime.GOOS, target)
	if err != nil {
		t.Fatalf("Command(%q): %v", runtime.GOOS, err)
	}

	dir := t.TempDir()
	script := filepath.Join(dir, name)
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho 'no browser here' >&2\nexit 2\n"), 0o755); err != nil {
		t.Fatalf("write fake opener: %v", err)
	}
	t.Setenv("PATH", dir)

	err = browser.Open(context.Background(), target)
	if err == nil {
		t.Fatal("Open = nil error, want the opener failure")
	}
	if !strings.Contains(err.Error(), "no browser here") {
		t.Fatalf("error = %q, want the opener stderr", err)
	}
}

func TestOpenReportsOpenerFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the missing command is checked with PATH")
	}

	t.Setenv("PATH", t.TempDir())
	err := browser.Open(context.Background(), "http://127.0.0.1:8787")
	if err == nil {
		t.Fatal("expected an error when the opener is missing")
	}
	if !strings.Contains(err.Error(), "open browser") {
		t.Fatalf("error = %q, want it to name the browser opener", err)
	}
}
