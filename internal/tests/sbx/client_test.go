package sbxtest

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"sbx-ui/internal/sbx"
)

type argvRunner struct {
	name string
	args []string
	res  sbx.Result
	err  error
}

func (f *argvRunner) Run(_ context.Context, name string, args ...string) (sbx.Result, error) {
	f.name, f.args = name, args
	return f.res, f.err
}

func TestClientBuildsArgv(t *testing.T) {
	cases := []struct {
		name  string
		cloud bool
		call  func(sbx.Client) error
		want  []string
	}{
		{
			name: "local",
			call: func(c sbx.Client) error {
				_, err := c.ListSandboxes(context.Background())
				return err
			},
			want: []string{"--no-input", "ls"},
		},
		{
			name:  "cloud",
			cloud: true,
			call: func(c sbx.Client) error {
				_, err := c.ListSandboxes(context.Background())
				return err
			},
			want: []string{"--cloud", "--no-input", "ls"},
		},
		{
			name: "policy",
			call: func(c sbx.Client) error {
				_, err := c.PolicyLog(context.Background())
				return err
			},
			want: []string{"--no-input", "policy", "log"},
		},
		{
			name: "start",
			call: func(c sbx.Client) error {
				return c.StartSandbox(context.Background(), "demo")
			},
			want: []string{"--no-input", "run", "--detach", "--name", "demo"},
		},
		{
			name:  "start cloud",
			cloud: true,
			call: func(c sbx.Client) error {
				return c.StartSandbox(context.Background(), "demo")
			},
			want: []string{"--cloud", "--no-input", "run", "--detach", "--name", "demo"},
		},
		{
			name: "stop",
			call: func(c sbx.Client) error {
				return c.StopSandbox(context.Background(), "demo")
			},
			want: []string{"--no-input", "stop", "demo"},
		},
		{
			name: "remove",
			call: func(c sbx.Client) error {
				return c.RemoveSandbox(context.Background(), "demo")
			},
			want: []string{"--no-input", "rm", "--force", "demo"},
		},
		{
			name:  "remove cloud",
			cloud: true,
			call: func(c sbx.Client) error {
				return c.RemoveSandbox(context.Background(), "demo")
			},
			want: []string{"--cloud", "--no-input", "rm", "--force", "demo"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := &argvRunner{}
			if err := tc.call(sbx.Client{Cloud: tc.cloud, Runner: f}); err != nil {
				t.Fatalf("run: %v", err)
			}
			if f.name != "sbx" {
				t.Errorf("binary = %q, want sbx", f.name)
			}
			if !slices.Equal(f.args, tc.want) {
				t.Errorf("args = %q, want %q", f.args, tc.want)
			}
		})
	}
}

func TestTerminalCommand(t *testing.T) {
	cases := []struct {
		name   string
		binary string
		cloud  bool
		sbx    string
		want   string
	}{
		{"default binary", "", false, "demo", `'sbx' exec -it 'demo' bash`},
		{"absolute binary and cloud", "/opt/my sbx", true, "demo", `'/opt/my sbx' --cloud exec -it 'demo' bash`},
		// A quote is rejected by HTTP validation; quoting still has to hold for
		// any caller of the exported helper.
		{"quoted name", "sbx", false, "o'brien", `'sbx' exec -it 'o'\''brien' bash`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sbx.TerminalCommand(tc.binary, tc.cloud, tc.sbx); got != tc.want {
				t.Fatalf("TerminalCommand = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestClientTrimsStdout(t *testing.T) {
	f := &argvRunner{res: sbx.Result{Stdout: "  v0.54.1\n\n"}}
	got, err := (sbx.Client{Runner: f}).Version(context.Background())
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	if got != "v0.54.1" {
		t.Fatalf("Version = %q, want v0.54.1", got)
	}
}

func TestClientErrorCarriesOutputAndExitCode(t *testing.T) {
	sentinel := errors.New("exit status 1")
	f := &argvRunner{
		res: sbx.Result{Stdout: "partial", Stderr: "error: rule conflict\n", ExitCode: 1},
		err: sentinel,
	}

	_, err := (sbx.Client{Runner: f}).ListPolicyRules(context.Background())
	if err == nil {
		t.Fatal("expected an error")
	}

	var cmdErr *sbx.Error
	if !errors.As(err, &cmdErr) {
		t.Fatalf("error type = %T, want *sbx.Error", err)
	}
	if cmdErr.ExitCode != 1 || cmdErr.Stdout != "partial" {
		t.Fatalf("unexpected error fields: %+v", cmdErr)
	}
	if !errors.Is(err, sentinel) {
		t.Error("error does not wrap the runner error")
	}
	if cmdErr.NotInstalled() || cmdErr.Canceled() || cmdErr.TimedOut() {
		t.Error("a rule conflict was classified as a transport-level error")
	}
}

func TestClientDetectsTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	<-ctx.Done()

	f := &argvRunner{res: sbx.Result{ExitCode: -1}, err: errors.New("signal: killed")}
	_, err := (sbx.Client{Runner: f}).ListSandboxes(ctx)

	var cmdErr *sbx.Error
	if !errors.As(err, &cmdErr) {
		t.Fatalf("error type = %T, want *sbx.Error", err)
	}
	if !cmdErr.TimedOut() {
		t.Errorf("TimedOut() = false, want true for %v", err)
	}
	if cmdErr.Canceled() {
		t.Error("Canceled() = true for a deadline")
	}
}

func TestExecRunnerCancelStopsProcess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	_, err := sbx.ExecRunner{CancelGrace: time.Second}.Run(ctx, "sleep", "30")
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected an error after cancel")
	}
	if elapsed > 5*time.Second {
		t.Errorf("cancel took %v; the process was not interrupted", elapsed)
	}
}
