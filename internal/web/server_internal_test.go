package web

import (
	"errors"
	"testing"
)

func TestKindOfPlainError(t *testing.T) {
	if got := kindOf(errors.New("boom")); got != "" {
		t.Fatalf("kindOf(plain error) = %q, want empty", got)
	}
}

func TestIsSandboxActionPath(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{"/api/sandboxes/demo/start", true},
		{"/api/sandboxes/demo/stop", true},
		{"/api/sandboxes/demo/exec", true},
		{"/api/sandboxes/demo/remove", true},
		{"/api/sandboxes/demo/restart", false},
		{"/api/sandboxes//start", false},
		{"/api/sandboxes/demo/start/extra", false},
		{"/api/other", false},
	}

	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			if got := isSandboxActionPath(tc.path); got != tc.want {
				t.Fatalf("isSandboxActionPath(%q) = %v, want %v", tc.path, got, tc.want)
			}
		})
	}
}
