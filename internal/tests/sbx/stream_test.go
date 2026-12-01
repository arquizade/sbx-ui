package sbxtest

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"sbx-ui/internal/sbx"
)

type streamStub struct {
	events []sbx.StreamEvent
	err    error
	args   []string
}

func (s *streamStub) Run(context.Context, string, ...string) (sbx.Result, error) {
	return sbx.Result{}, s.err
}

func (s *streamStub) Stream(_ context.Context, _ string, args []string, emit func(sbx.StreamEvent) error) error {
	s.args = args
	for _, event := range s.events {
		if err := emit(event); err != nil {
			return err
		}
	}
	return s.err
}

func TestCreateSandboxBuildsArgs(t *testing.T) {
	cases := []struct {
		name  string
		cloud bool
		req   sbx.CreateSandboxRequest
		want  []string
	}{
		{
			name: "named local with workspace",
			req:  sbx.CreateSandboxRequest{Agent: "claude", Workspace: "/tmp/ws", Name: "demo"},
			want: []string{"--no-input", "create", "--no-progress", "--name", "demo", "claude", "/tmp/ws"},
		},
		{
			name:  "cloud omits the workspace",
			cloud: true,
			req:   sbx.CreateSandboxRequest{Agent: "shell", Workspace: "/tmp/ws"},
			want:  []string{"--cloud", "--no-input", "create", "--no-progress", "shell"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := &streamStub{}
			err := (sbx.Client{Cloud: tc.cloud, Runner: stub}).CreateSandbox(context.Background(), tc.req, func(sbx.StreamEvent) error {
				return nil
			})
			if err != nil {
				t.Fatalf("CreateSandbox: %v", err)
			}
			if got := strings.Join(stub.args, " "); got != strings.Join(tc.want, " ") {
				t.Fatalf("args = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestStreamFallsBackToCapturedOutput(t *testing.T) {
	stub := &stubRunner{
		res: sbx.Result{Stdout: "out\n", Stderr: "err\n", ExitCode: 3},
		err: errors.New("exit status 3"),
	}
	var got []sbx.StreamEvent
	err := (sbx.Client{Runner: stub}).Stream(context.Background(), []string{"create", "shell"}, func(event sbx.StreamEvent) error {
		got = append(got, event)
		return nil
	})
	if err == nil {
		t.Fatal("Stream = nil error, want the command failure")
	}
	if len(got) != 2 || got[0].Stream != "stdout" || got[1].Stream != "stderr" {
		t.Fatalf("events = %+v", got)
	}
	if !strings.Contains(err.Error(), "sbx --no-input create shell") {
		t.Fatalf("error = %v", err)
	}
}

func TestStreamFallbackSuccessAndStderrEmitError(t *testing.T) {
	stub := &stubRunner{res: sbx.Result{Stdout: "out\n", Stderr: "err\n"}}
	var got []sbx.StreamEvent
	if err := (sbx.Client{Runner: stub}).Stream(context.Background(), []string{"ls"}, func(event sbx.StreamEvent) error {
		got = append(got, event)
		return nil
	}); err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("events = %+v", got)
	}

	sentinel := errors.New("stderr closed")
	calls := 0
	err := (sbx.Client{Runner: stub}).Stream(context.Background(), []string{"ls"}, func(sbx.StreamEvent) error {
		calls++
		if calls == 2 {
			return sentinel
		}
		return nil
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("error = %v, want the stderr emit error", err)
	}
}

func TestStreamStopsOnEmitError(t *testing.T) {
	sentinel := errors.New("client gone")
	stub := &stubRunner{res: sbx.Result{Stdout: "out\n"}}
	err := (sbx.Client{Runner: stub}).Stream(context.Background(), []string{"ls"}, func(sbx.StreamEvent) error {
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("error = %v, want the emit error", err)
	}

	streamer := &streamStub{events: []sbx.StreamEvent{{Stream: "stdout", Data: "x"}}}
	err = (sbx.Client{Runner: streamer}).Stream(context.Background(), []string{"ls"}, func(sbx.StreamEvent) error {
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("streamer error = %v, want the emit error", err)
	}
}

func TestStreamWrapsStreamerAndContextErrors(t *testing.T) {
	sentinel := errors.New("failed")
	err := (sbx.Client{Runner: &streamStub{err: sentinel}}).Stream(context.Background(), []string{"ls"}, func(sbx.StreamEvent) error {
		return nil
	})
	var cmdErr *sbx.Error
	if !errors.As(err, &cmdErr) || !errors.Is(err, sentinel) {
		t.Fatalf("error = %v, want *sbx.Error wrapping the failure", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = (sbx.Client{Runner: &streamStub{err: sentinel}}).Stream(ctx, []string{"ls"}, func(sbx.StreamEvent) error {
		return nil
	})
	if !errors.As(err, &cmdErr) || !cmdErr.Canceled() {
		t.Fatalf("error = %v, want a canceled *sbx.Error", err)
	}
}

func TestExecRunnerStreamsLines(t *testing.T) {
	var got []sbx.StreamEvent
	err := (sbx.ExecRunner{}).Stream(context.Background(), "sh", []string{
		"-c", "printf 'partial'; printf 'err\\n' >&2",
	}, func(event sbx.StreamEvent) error {
		got = append(got, event)
		return nil
	})
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("events = %+v, want a flushed stdout line and a stderr line", got)
	}
	seen := map[string]string{}
	for _, event := range got {
		seen[event.Data] = event.Stream
	}
	if seen["partial"] != "stdout" || seen["err\n"] != "stderr" {
		t.Fatalf("events = %+v", got)
	}
}

func TestExecRunnerStreamErrors(t *testing.T) {
	err := (sbx.ExecRunner{}).Stream(context.Background(), "sh", []string{"-c", "echo x; exit 3"}, func(sbx.StreamEvent) error {
		return nil
	})
	if err == nil {
		t.Fatal("Stream = nil error, want the exit failure")
	}

	sentinel := errors.New("stop")
	err = (sbx.ExecRunner{}).Stream(context.Background(), "sh", []string{"-c", "printf 'one\\ntwo\\n'"}, func(sbx.StreamEvent) error {
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("emit error = %v, want the sentinel", err)
	}

	// A second write after the emit failure exercises the writer's sticky
	// error path rather than only the first failing line.
	err = (sbx.ExecRunner{}).Stream(context.Background(), "sh", []string{"-c", "printf 'a\\n'; sleep 0.1; printf 'b\\n'"}, func(sbx.StreamEvent) error {
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("sticky write error = %v, want the sentinel", err)
	}

	// A partial stderr line only fails during Flush, after a successful command.
	err = (sbx.ExecRunner{}).Stream(context.Background(), "sh", []string{"-c", "printf 'err' >&2"}, func(sbx.StreamEvent) error {
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("flush error = %v, want the sentinel", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	err = (sbx.ExecRunner{CancelGrace: 20 * time.Millisecond}).Stream(ctx, "sleep", []string{"5"}, func(sbx.StreamEvent) error {
		return nil
	})
	if err == nil {
		t.Fatal("Stream = nil error, want the deadline to abort it")
	}
}

func TestApprovalsCommands(t *testing.T) {
	raw := `[{"id":"network:abc","sandbox_name":"demo","title":"example.com:443",` +
		`"detail":"blocked","created_at":"2026-11-29T19:36:07Z","options":[{"id":"allow","label":"Allow"}]}]`
	stub := &stubRunner{res: sbx.Result{Stdout: raw}}
	got, err := (sbx.Client{Runner: stub}).Approvals(context.Background())
	if err != nil {
		t.Fatalf("Approvals: %v", err)
	}
	if len(got) != 1 || got[0].Options[0].ID != "allow" {
		t.Fatalf("approvals = %+v", got)
	}
	if args := argsOf(t, stub); args != "--no-input policy approval ls --json" {
		t.Fatalf("args = %q", args)
	}

	if _, err := (sbx.Client{Runner: &stubRunner{res: sbx.Result{Stdout: "nope"}}}).Approvals(context.Background()); err == nil {
		t.Fatal("Approvals = nil error, want a parse failure")
	}
	if _, err := (sbx.Client{Runner: &stubRunner{err: errors.New("boom")}}).Approvals(context.Background()); err == nil {
		t.Fatal("Approvals = nil error, want the command failure")
	}

	inspectStub := &stubRunner{res: sbx.Result{Stdout: "details"}}
	inspection, err := (sbx.Client{Runner: inspectStub}).InspectApproval(context.Background(), "network:abc")
	if err != nil || inspection != "details" {
		t.Fatalf("InspectApproval = %q, %v", inspection, err)
	}
	if args := argsOf(t, inspectStub); args != "--no-input policy approval inspect network:abc" {
		t.Fatalf("inspect args = %q", args)
	}

	respondStub := &stubRunner{}
	if err := (sbx.Client{Runner: respondStub}).RespondApproval(context.Background(), "network:abc", "allow"); err != nil {
		t.Fatalf("RespondApproval: %v", err)
	}
	if args := argsOf(t, respondStub); args != "--no-input policy approval respond network:abc --option allow" {
		t.Fatalf("respond args = %q", args)
	}
	if err := (sbx.Client{Runner: &stubRunner{err: errors.New("boom")}}).RespondApproval(context.Background(), "x", "allow"); err == nil {
		t.Fatal("RespondApproval = nil error, want the command failure")
	}
}

func TestPolicyCheckInSandbox(t *testing.T) {
	stub := &stubRunner{res: sbx.Result{Stdout: "allowed"}}
	out, err := (sbx.Client{Runner: stub}).CheckNetworkInSandbox(context.Background(), "demo", "api.example.com:443")
	if err != nil || out != "allowed" {
		t.Fatalf("CheckNetworkInSandbox = %q, %v", out, err)
	}
	if args := argsOf(t, stub); args != "--no-input policy check network --sandbox demo api.example.com:443" {
		t.Fatalf("args = %q", args)
	}
	if _, err := (sbx.Client{Runner: &stubRunner{err: errors.New("boom")}}).CheckNetworkInSandbox(context.Background(), "", "x"); err == nil {
		t.Fatal("CheckNetworkInSandbox = nil error, want the command failure")
	}
}

func TestTerminalRunCommand(t *testing.T) {
	cases := []struct {
		binary string
		cloud  bool
		name   string
		want   string
	}{
		{"", false, "demo", `'sbx' run --name 'demo'`},
		{"/opt/my sbx", true, "o'brien", `'/opt/my sbx' --cloud run --name 'o'\''brien'`},
	}
	for _, tc := range cases {
		if got := sbx.TerminalRunCommand(tc.binary, tc.cloud, tc.name); got != tc.want {
			t.Fatalf("TerminalRunCommand = %q, want %q", got, tc.want)
		}
	}
}
