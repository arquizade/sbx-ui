//go:build darwin

package terminal

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
)

func open(ctx context.Context, command string) error {
	script := `tell application "Terminal" to do script ` + appleScriptQuote(command)
	out, err := exec.CommandContext(ctx, "osascript", // #nosec G204 -- fixed executable; the script is an argv value, not a shell string.
		"-e", script,
		"-e", `tell application "Terminal" to activate`,
	).CombinedOutput()
	if err != nil {
		return fmt.Errorf("open Terminal: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func appleScriptQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}
