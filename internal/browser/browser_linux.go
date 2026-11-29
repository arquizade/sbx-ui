//go:build linux

package browser

import (
	"context"
	"os/exec"
)

func open(ctx context.Context, url string) ([]byte, error) {
	return exec.CommandContext(ctx, "xdg-open", url).CombinedOutput()
}
