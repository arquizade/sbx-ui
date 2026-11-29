package webtest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestExecSandboxReportsSettingsFailure(t *testing.T) {
	srv, store := newTestServer(t, fakeRunner{})
	if err := os.Mkdir(store.Path(), 0o755); err != nil {
		t.Fatal(err)
	}
	called := false
	srv.Terminal = func(context.Context, string) error {
		called = true
		return nil
	}

	rec := do(t, srv, http.MethodPost, "/api/sandboxes/demo/exec", "")
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500; body %s", rec.Code, rec.Body)
	}
	var got errorPayload
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Kind != "settings" {
		t.Fatalf("kind = %q, want settings", got.Kind)
	}
	if called {
		t.Fatal("terminal was opened after settings failed to load")
	}
}

func TestExecSandboxFallsBackToTerminalOpen(t *testing.T) {
	srv, _ := newTestServer(t, fakeRunner{})
	srv.Terminal = nil

	want := http.StatusNotImplemented
	if runtime.GOOS == "darwin" {
		dir := t.TempDir()
		script := filepath.Join(dir, "osascript")
		if err := os.WriteFile(script, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatalf("write fake osascript: %v", err)
		}
		t.Setenv("PATH", dir)
		want = http.StatusOK
	}

	rec := do(t, srv, http.MethodPost, "/api/sandboxes/demo/exec", "")
	if rec.Code != want {
		t.Fatalf("status = %d, want %d; body %s", rec.Code, want, rec.Body)
	}
}

type failingWriter struct {
	header http.Header
}

func (w *failingWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (*failingWriter) WriteHeader(int) {}

func (*failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestWriteErrorsAreLogged(t *testing.T) {
	srv := mustServer(t, fakeRunner{})
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(previous) })

	for _, path := range []string{"/api/settings", "/"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		srv.Handler().ServeHTTP(&failingWriter{}, req)
	}

	got := logs.String()
	for _, want := range []string{"write response", "write index"} {
		if !strings.Contains(got, want) {
			t.Fatalf("logs = %q, want %q", got, want)
		}
	}
}
