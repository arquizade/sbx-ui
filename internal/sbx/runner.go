package sbx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

// defaultCancelGrace is how long a command is given to exit after SIGTERM
// before it is killed outright.
const defaultCancelGrace = 2 * time.Second

// Result holds the output of a single command invocation. It is populated even
// when the command fails, so callers can inspect partial output alongside the
// error.
type Result struct {
	Stdout   string
	Stderr   string
	ExitCode int // -1 when the process never started
}

// Runner executes an external command and captures its output streams.
//
// Implementations must keep stdout and stderr separate: sbx writes warnings and
// debug lines to stderr, and merging them corrupts JSON payloads.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (Result, error)
}

// ExecRunner runs commands as real OS processes. The zero value is ready to
// use.
type ExecRunner struct {
	// CancelGrace bounds how long Run waits for the process to exit after the
	// context is done and SIGTERM has been sent. Zero means defaultCancelGrace.
	// When the grace period expires the process is killed.
	CancelGrace time.Duration
}

func (r ExecRunner) Run(ctx context.Context, name string, args ...string) (Result, error) {
	// Running the sbx CLI at a user-configured path is this server's purpose, so
	// the variable command is intended; arguments are passed positionally and
	// never through a shell.
	cmd := exec.CommandContext(ctx, name, args...) // #nosec G204

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	// Cancel is only called after Start succeeds, so Process is non-nil.
	cmd.Cancel = func() error {
		// Ask politely first: SIGKILL leaves partially created sandboxes
		// behind when a create/run/move is interrupted.
		return cmd.Process.Signal(syscall.SIGTERM)
	}

	grace := r.CancelGrace
	if grace <= 0 {
		grace = defaultCancelGrace
	}
	cmd.WaitDelay = grace

	err := cmd.Run()

	res := Result{Stdout: stdout.String(), Stderr: stderr.String(), ExitCode: -1}
	if cmd.ProcessState != nil {
		res.ExitCode = cmd.ProcessState.ExitCode()
	}
	return res, err
}

// Error reports a failed sbx invocation. The streams and exit code are kept
// separate so callers can tell a rule conflict from a missing binary.
type Error struct {
	Args     []string // full argv, including global flags
	Stdout   string
	Stderr   string
	ExitCode int
	Err      error
}

func (e *Error) Error() string {
	var b strings.Builder
	b.WriteString("sbx ")
	b.WriteString(strings.Join(e.Args, " "))
	if e.ExitCode >= 0 {
		fmt.Fprintf(&b, " (exit %d)", e.ExitCode)
	}
	b.WriteString(": ")
	b.WriteString(e.detail())
	return b.String()
}

// Unwrap exposes the underlying process or context error so errors.Is and
// errors.As still work.
func (e *Error) Unwrap() error { return e.Err }

func (e *Error) detail() string {
	if s := strings.TrimSpace(e.Stderr); s != "" {
		return s
	}
	if s := strings.TrimSpace(e.Stdout); s != "" {
		return s
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return "command failed"
}

// NotInstalled reports whether the sbx binary could not be found.
func (e *Error) NotInstalled() bool { return errors.Is(e.Err, exec.ErrNotFound) }

// Canceled reports whether the call was aborted by its context.
func (e *Error) Canceled() bool { return errors.Is(e.Err, context.Canceled) }

// TimedOut reports whether the call hit its context deadline.
func (e *Error) TimedOut() bool { return errors.Is(e.Err, context.DeadlineExceeded) }
