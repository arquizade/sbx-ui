// Package terminal opens a command in the desktop's terminal emulator.
package terminal

import (
	"context"
	"errors"
)

// ErrUnsupported reports that this platform has no terminal opener wired up.
var ErrUnsupported = errors.New("opening a terminal is supported on macOS only")

// Open hands command to the desktop terminal through a build-tagged opener.
// osascript returns once the Terminal window is created, so the HTTP request
// does not wait for the shell inside it to exit.
func Open(ctx context.Context, command string) error {
	return open(ctx, command)
}
