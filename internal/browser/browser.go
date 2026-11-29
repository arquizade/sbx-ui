// Package browser opens a URL in the user's default browser.
package browser

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrUnsupported reports that this platform has no browser opener wired up.
var ErrUnsupported = errors.New("opening a browser is supported on macOS, Linux and Windows only")

// Command returns the program and arguments that open url in the default
// browser for goos. Keeping the mapping separate from execution makes every
// platform branch testable without launching a browser.
func Command(goos, url string) (string, []string, error) {
	switch goos {
	case "darwin":
		return "open", []string{url}, nil
	case "linux":
		return "xdg-open", []string{url}, nil
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler", url}, nil
	default:
		return "", nil, ErrUnsupported
	}
}

// Open starts url in the default browser. It waits for the opener command, not
// for the browser itself, and returns its failure so the caller can log it and
// keep serving.
func Open(ctx context.Context, url string) error {
	out, err := open(ctx, url)
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return fmt.Errorf("open browser: %w", err)
		}
		return fmt.Errorf("open browser: %w: %s", err, msg)
	}
	return nil
}
