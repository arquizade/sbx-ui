package sbx

import (
	"context"
	"fmt"
	"strings"
)

type Client struct {
	Binary string // defaults to "sbx"
	Cloud  bool   // appends "--cloud" when true
	// Runner executes commands. Defaults to ExecRunner when nil.
	Runner Runner
}

func (c Client) binary() string {
	if c.Binary == "" {
		return "sbx"
	}
	return c.Binary
}

func (c Client) runner() Runner {
	if c.Runner != nil {
		return c.Runner
	}
	return ExecRunner{}
}

// argv assembles a full command line: global flags first, then the subcommand
// and its arguments.
func (c Client) argv(args ...string) []string {
	full := make([]string, 0, len(args)+2)
	if c.Cloud {
		full = append(full, "--cloud")
	}
	// sbx prompts for answers (policy presets, confirmations) when a command
	// needs input. A GUI has no TTY, so a prompt would block until the context
	// expires; fail fast and report the command to run instead.
	full = append(full, "--no-input")
	return append(full, args...)
}

// runResult executes sbx and returns both streams plus the exit code. The
// Result is returned even on failure.
func (c Client) runResult(ctx context.Context, args ...string) (Result, error) {
	full := c.argv(args...)
	res, err := c.runner().Run(ctx, c.binary(), full...)
	if err == nil {
		return res, nil
	}

	cmdErr := &Error{
		Args:     full,
		Stdout:   res.Stdout,
		Stderr:   res.Stderr,
		ExitCode: res.ExitCode,
		Err:      err,
	}
	// Keep the context error in the chain even if the process reported its own,
	// so callers can distinguish a timeout from a genuine failure.
	if ctxErr := ctx.Err(); ctxErr != nil {
		cmdErr.Err = fmt.Errorf("%w: %w", ctxErr, err)
	}
	return res, cmdErr
}

// run executes sbx and returns its trimmed stdout.
func (c Client) run(ctx context.Context, args ...string) (string, error) {
	res, err := c.runResult(ctx, args...)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(res.Stdout), nil
}

// ListSandboxes returns the raw output of `sbx ls`.
func (c Client) ListSandboxes(ctx context.Context) (string, error) {
	return c.run(ctx, "ls")
}

// StartSandbox restarts a stopped sandbox without attaching. sbx has no start
// verb: `run --detach --name` restarts an existing sandbox and reads its agent
// from the stored spec, printing the sandbox ID and exiting.
func (c Client) StartSandbox(ctx context.Context, name string) error {
	_, err := c.run(ctx, "run", "--detach", "--name", name)
	return err
}

// StopSandbox stops one sandbox without removing it; its state is preserved.
func (c Client) StopSandbox(ctx context.Context, name string) error {
	_, err := c.run(ctx, "stop", name)
	return err
}

// RemoveSandbox deletes one sandbox and its state. --force answers the
// confirmation prompt that --no-input would otherwise make fatal.
func (c Client) RemoveSandbox(ctx context.Context, name string) error {
	_, err := c.run(ctx, "rm", "--force", name)
	return err
}
