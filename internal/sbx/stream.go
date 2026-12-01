package sbx

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"syscall"
)

// StreamEvent is one chunk of command output. Stream is either "stdout" or
// "stderr"; Data keeps the newline so a client can preserve command formatting.
type StreamEvent struct {
	Stream string
	Data   string
}

// Streamer is implemented by runners that can report output while the command
// is still running. Runner remains the minimal interface; callers that need
// progress use Client.Stream, which falls back to Run.
type Streamer interface {
	Stream(ctx context.Context, name string, args []string, emit func(StreamEvent) error) error
}

// CreateSandboxRequest is the validated input for `sbx create`.
type CreateSandboxRequest struct {
	Agent     string
	Workspace string
	Name      string
}

// CreateSandbox creates a sandbox and streams the CLI's progress. A workspace
// is only passed for local sandboxes; cloud creates take no host path.
func (c Client) CreateSandbox(ctx context.Context, req CreateSandboxRequest, emit func(StreamEvent) error) error {
	args := []string{"create", "--no-progress"}
	if req.Name != "" {
		args = append(args, "--name", req.Name)
	}
	args = append(args, req.Agent)
	if req.Workspace != "" && !c.Cloud {
		args = append(args, req.Workspace)
	}
	return c.Stream(ctx, args, emit)
}

// Stream runs sbx with output delivered as it arrives. A runner that only
// implements Runner still works: its captured output is emitted in two chunks
// after completion.
func (c Client) Stream(ctx context.Context, args []string, emit func(StreamEvent) error) error {
	full := c.argv(args...)
	if streamer, ok := c.runner().(Streamer); ok {
		if err := streamer.Stream(ctx, c.binary(), full, emit); err != nil {
			return streamError(ctx, full, err)
		}
		return nil
	}

	res, err := c.runner().Run(ctx, c.binary(), full...)
	if res.Stdout != "" {
		if emitErr := emit(StreamEvent{Stream: "stdout", Data: res.Stdout}); emitErr != nil {
			return emitErr
		}
	}
	if res.Stderr != "" {
		if emitErr := emit(StreamEvent{Stream: "stderr", Data: res.Stderr}); emitErr != nil {
			return emitErr
		}
	}
	if err != nil {
		return streamError(ctx, full, err)
	}
	return nil
}

func streamError(ctx context.Context, args []string, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		err = fmt.Errorf("%w: %w", ctxErr, err)
	}
	return &Error{Args: args, ExitCode: -1, Err: err}
}

// Stream executes a command and forwards complete output lines. The writers
// collect partial lines so a chunk boundary never splits an event.
func (r ExecRunner) Stream(ctx context.Context, name string, args []string, emit func(StreamEvent) error) error {
	cmd := exec.CommandContext(ctx, name, args...) // #nosec G204 -- same intentional CLI invocation as Run.
	stdout := &streamWriter{stream: "stdout", emit: emit}
	stderr := &streamWriter{stream: "stderr", emit: emit}
	cmd.Stdout = stdout
	cmd.Stderr = stderr

	cmd.Cancel = func() error {
		return cmd.Process.Signal(syscall.SIGTERM)
	}
	grace := r.CancelGrace
	if grace <= 0 {
		grace = defaultCancelGrace
	}
	cmd.WaitDelay = grace

	err := cmd.Run()
	if flushErr := stdout.Flush(); err == nil {
		err = flushErr
	}
	if flushErr := stderr.Flush(); err == nil {
		err = flushErr
	}
	if stdout.err != nil {
		err = stdout.err
	}
	if stderr.err != nil {
		err = stderr.err
	}
	return err
}

type streamWriter struct {
	stream  string
	emit    func(StreamEvent) error
	pending []byte
	err     error
}

func (w *streamWriter) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	w.pending = append(w.pending, p...)
	for {
		index := bytes.IndexByte(w.pending, '\n')
		if index < 0 {
			break
		}
		line := string(w.pending[:index+1])
		w.pending = w.pending[index+1:]
		if err := w.emit(StreamEvent{Stream: w.stream, Data: line}); err != nil {
			w.err = err
			return 0, err
		}
	}
	return len(p), nil
}

func (w *streamWriter) Flush() error {
	if w.err != nil || len(w.pending) == 0 {
		return w.err
	}
	line := string(w.pending)
	w.pending = nil
	if err := w.emit(StreamEvent{Stream: w.stream, Data: line}); err != nil {
		w.err = err
		return err
	}
	return nil
}
