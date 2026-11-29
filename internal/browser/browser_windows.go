//go:build windows

package browser

import (
	"context"
	"os/exec"
)

func open(ctx context.Context, url string) ([]byte, error) {
	return exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", url).CombinedOutput() // #nosec G204 -- fixed executable; the URL is one argv value, not a shell string.
}
