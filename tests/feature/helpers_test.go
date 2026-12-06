package feature_test

import (
	"context"

	"sbx-ui/sbx"
)

type fakeRunner struct {
	stdout string
	stderr string
	err    error
}

func (f fakeRunner) Run(context.Context, string, ...string) (sbx.Result, error) {
	return sbx.Result{Stdout: f.stdout, Stderr: f.stderr, ExitCode: 0}, f.err
}

type recordingRunner struct {
	calls [][]string
	res   sbx.Result
	err   error
}

func (f *recordingRunner) Run(_ context.Context, name string, args ...string) (sbx.Result, error) {
	f.calls = append(f.calls, append([]string{name}, args...))
	return f.res, f.err
}
