package sbxtest

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"sbx-ui/internal/sbx"
)

// stubRunner records the command it was asked to run and returns canned output.
type stubRunner struct {
	res  sbx.Result
	err  error
	name string
	args []string
	n    int
}

func (s *stubRunner) Run(_ context.Context, name string, args ...string) (sbx.Result, error) {
	s.n++
	s.name = name
	s.args = args
	return s.res, s.err
}

func argsOf(t *testing.T, r *stubRunner) string {
	t.Helper()
	return strings.Join(r.args, " ")
}

func TestClientDefaults(t *testing.T) {
	stub := &stubRunner{}
	client := sbx.Client{Binary: "", Runner: stub}

	if _, err := client.ListSandboxes(context.Background()); err != nil {
		t.Fatalf("ListSandboxes: %v", err)
	}
	if stub.name != "sbx" {
		t.Fatalf("command = %q, want sbx", stub.name)
	}
}

func TestArgvAlwaysPassesNoInput(t *testing.T) {
	stub := &stubRunner{}
	if _, err := (sbx.Client{Runner: stub}).ListSandboxes(context.Background()); err != nil {
		t.Fatalf("ListSandboxes: %v", err)
	}
	if got, want := argsOf(t, stub), "--no-input ls"; got != want {
		t.Fatalf("args = %q, want %q", got, want)
	}
}

func TestCloudFlagComesFirst(t *testing.T) {
	stub := &stubRunner{}
	if _, err := (sbx.Client{Cloud: true, Runner: stub}).Version(context.Background()); err != nil {
		t.Fatalf("Version: %v", err)
	}
	if got, want := argsOf(t, stub), "--cloud --no-input --version"; got != want {
		t.Fatalf("args = %q, want %q", got, want)
	}
}

func TestRunTrimsStdout(t *testing.T) {
	stub := &stubRunner{res: sbx.Result{Stdout: "  v1.2.3\n\n"}}
	got, err := (sbx.Client{Runner: stub}).Version(context.Background())
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	if got != "v1.2.3" {
		t.Fatalf("Version = %q, want v1.2.3", got)
	}
}

func TestRunResultWrapsFailures(t *testing.T) {
	stub := &stubRunner{
		res: sbx.Result{Stdout: "partial", Stderr: "denied", ExitCode: 2},
		err: errors.New("exit status 2"),
	}
	_, err := (sbx.Client{Runner: stub}).ListSandboxes(context.Background())

	var sbxErr *sbx.Error
	if !errors.As(err, &sbxErr) {
		t.Fatalf("error %T is not *sbx.Error", err)
	}
	if sbxErr.ExitCode != 2 || sbxErr.Stderr != "denied" || sbxErr.Stdout != "partial" {
		t.Fatalf("unexpected error fields: %+v", sbxErr)
	}
	if !strings.Contains(err.Error(), "sbx --no-input ls") {
		t.Fatalf("message should name the command: %s", err)
	}
}

func TestRunResultKeepsContextError(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	stub := &stubRunner{err: errors.New("signal: killed")}
	_, err := (sbx.Client{Runner: stub}).ListSandboxes(ctx)

	var sbxErr *sbx.Error
	if !errors.As(err, &sbxErr) {
		t.Fatalf("error %T is not *sbx.Error", err)
	}
	if !sbxErr.Canceled() {
		t.Fatal("Canceled() = false, want true")
	}
}

func TestSandboxesParsesJSON(t *testing.T) {
	raw := `[{"name":"demo","id":"abc","agent":"shell","status":"running",` +
		`"last_used_at":"2026-11-16T22:13:35Z","mounts":["/a:/a"],"workspaces":["/a"],` +
		`"created_at":"2026-11-08T00:00:25Z"}]`
	list, err := (sbx.Client{Runner: &stubRunner{res: sbx.Result{Stdout: raw}}}).Sandboxes(context.Background())
	if err != nil {
		t.Fatalf("Sandboxes: %v", err)
	}
	if len(list) != 1 || list[0].Name != "demo" || list[0].Mounts[0] != "/a:/a" {
		t.Fatalf("unexpected decode: %+v", list)
	}
}

func TestEmptyOutputYieldsNilSlices(t *testing.T) {
	client := sbx.Client{Runner: &stubRunner{res: sbx.Result{Stdout: "  \n"}}}

	list, err := client.Sandboxes(context.Background())
	if err != nil || list != nil {
		t.Fatalf("Sandboxes = %v, %v; want nil, nil", list, err)
	}

	rules, err := client.PolicyRules(context.Background())
	if err != nil || rules != nil {
		t.Fatalf("PolicyRules = %v, %v; want nil, nil", rules, err)
	}
}

func TestParsersReportBadJSON(t *testing.T) {
	cases := []struct {
		name string
		run  func(sbx.Client) error
		want string
	}{
		{
			name: "sandboxes",
			run: func(c sbx.Client) error {
				_, err := c.Sandboxes(context.Background())
				return err
			},
			want: "parse `sbx ls --format json`",
		},
		{
			name: "rules",
			run: func(c sbx.Client) error {
				_, err := c.PolicyRules(context.Background())
				return err
			},
			want: "parse `sbx policy ls --json`",
		},
		{
			name: "activity",
			run: func(c sbx.Client) error {
				_, err := c.Activity(context.Background())
				return err
			},
			want: "parse `sbx policy log --json`",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.run(sbx.Client{Runner: &stubRunner{res: sbx.Result{Stdout: "nope"}}})
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

func TestPolicyRulesParsesWrapper(t *testing.T) {
	raw := `{"rules":[{"id":"r-1","decision":"allow","resources":["a:443"],` +
		`"provenance":{"created_via":"added"}}]}`
	rules, err := (sbx.Client{Runner: &stubRunner{res: sbx.Result{Stdout: raw}}}).PolicyRules(context.Background())
	if err != nil {
		t.Fatalf("PolicyRules: %v", err)
	}
	if len(rules) != 1 || rules[0].Provenance.CreatedVia != "added" {
		t.Fatalf("unexpected decode: %+v", rules)
	}
}

func TestActivityParses(t *testing.T) {
	raw := `{"allowed":[{"host":"a"}],"blocked":[{"host":"b"}]}`
	act, err := (sbx.Client{Runner: &stubRunner{res: sbx.Result{Stdout: raw}}}).Activity(context.Background())
	if err != nil {
		t.Fatalf("Activity: %v", err)
	}
	if len(act.Allowed) != 1 || len(act.Blocked) != 1 {
		t.Fatalf("unexpected decode: %+v", act)
	}
}

func TestModelsReturnCommandFailures(t *testing.T) {
	client := sbx.Client{Runner: &stubRunner{
		res: sbx.Result{ExitCode: 1, Stderr: "boom"},
		err: errors.New("exit status 1"),
	}}

	if _, err := client.Sandboxes(context.Background()); err == nil {
		t.Fatal("Sandboxes = nil error, want the command failure")
	}
	if _, err := client.PolicyRules(context.Background()); err == nil {
		t.Fatal("PolicyRules = nil error, want the command failure")
	}
	if _, err := client.Activity(context.Background()); err == nil {
		t.Fatal("Activity = nil error, want the command failure")
	}
	if _, err := client.Version(context.Background()); err == nil {
		t.Fatal("Version = nil error, want the command failure")
	}
}

func TestPolicyCommands(t *testing.T) {
	cases := []struct {
		name string
		run  func(sbx.Client) error
		want string
	}{
		{
			name: "allow global",
			run: func(c sbx.Client) error {
				return c.AllowHosts(context.Background(), "", []string{"a:443", "b:443"})
			},
			want: "policy allow network a:443,b:443",
		},
		{
			name: "allow for one sandbox",
			run: func(c sbx.Client) error {
				return c.AllowHosts(context.Background(), "demo", []string{"a:443"})
			},
			want: "policy allow network --sandbox demo a:443",
		},
		{
			name: "deny global",
			run: func(c sbx.Client) error {
				return c.DenyHost(context.Background(), "", "evil.example.com")
			},
			want: "policy deny network evil.example.com",
		},
		{
			name: "deny for one sandbox",
			run: func(c sbx.Client) error {
				return c.DenyHost(context.Background(), "demo", "evil.example.com")
			},
			want: "policy deny network --sandbox demo evil.example.com",
		},
		{
			name: "list",
			run: func(c sbx.Client) error {
				_, err := c.ListPolicyRules(context.Background())
				return err
			},
			want: "policy ls --wide",
		},
		{
			name: "log",
			run: func(c sbx.Client) error {
				_, err := c.PolicyLog(context.Background())
				return err
			},
			want: "policy log",
		},
		{
			name: "check",
			run: func(c sbx.Client) error {
				_, err := c.CheckNetwork(context.Background(), "claude.com:443")
				return err
			},
			want: "policy check network claude.com:443",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := &stubRunner{}
			if err := tc.run(sbx.Client{Runner: stub}); err != nil {
				t.Fatalf("command failed: %v", err)
			}
			if got, want := argsOf(t, stub), "--no-input "+tc.want; got != want {
				t.Fatalf("args = %q, want %q", got, want)
			}
		})
	}
}

func TestAllowHostsWithNoHostsDoesNothing(t *testing.T) {
	stub := &stubRunner{}
	if err := (sbx.Client{Runner: stub}).AllowHosts(context.Background(), "", nil); err != nil {
		t.Fatalf("AllowHosts: %v", err)
	}
	if stub.n != 0 {
		t.Fatalf("ran %d commands, want 0", stub.n)
	}
}

func TestErrorFormatting(t *testing.T) {
	cases := []struct {
		name string
		err  *sbx.Error
		want string
	}{
		{
			name: "prefers stderr",
			err:  &sbx.Error{Args: []string{"ls"}, Stderr: " stderr message ", Stdout: "stdout message", ExitCode: 1},
			want: "stderr message",
		},
		{
			name: "falls back to stdout",
			err:  &sbx.Error{Args: []string{"ls"}, Stdout: " stdout message ", ExitCode: 1},
			want: "stdout message",
		},
		{
			name: "falls back to the wrapped error",
			err:  &sbx.Error{Args: []string{"ls"}, Err: errors.New("spawn failed"), ExitCode: -1},
			want: "spawn failed",
		},
		{
			name: "has a final fallback",
			err:  &sbx.Error{Args: []string{"ls"}, ExitCode: -1},
			want: "command failed",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.err.Error()
			if !strings.Contains(got, tc.want) {
				t.Fatalf("Error() = %q, want it to contain %q", got, tc.want)
			}
			if !strings.HasPrefix(got, "sbx ls") {
				t.Fatalf("Error() = %q, want it to start with the command", got)
			}
		})
	}
}

func TestErrorClassification(t *testing.T) {
	if !(&sbx.Error{Err: exec.ErrNotFound}).NotInstalled() {
		t.Fatal("ErrNotFound should classify as not installed")
	}
	if !(&sbx.Error{Err: context.Canceled}).Canceled() {
		t.Fatal("context.Canceled should classify as canceled")
	}
	if !(&sbx.Error{Err: context.DeadlineExceeded}).TimedOut() {
		t.Fatal("DeadlineExceeded should classify as timed out")
	}
	if (&sbx.Error{Err: errors.New("boom")}).NotInstalled() {
		t.Fatal("plain error should not classify as not installed")
	}
	if !errors.Is(&sbx.Error{Err: context.Canceled}, context.Canceled) {
		t.Fatal("Unwrap should expose the context error")
	}
}

func TestExecRunnerCapturesStreamsSeparately(t *testing.T) {
	res, err := sbx.ExecRunner{}.Run(context.Background(), "sh", "-c", "echo out; echo err >&2; exit 3")
	if err == nil {
		t.Fatal("Run = nil error, want a non-zero exit failure")
	}
	if res.ExitCode != 3 {
		t.Fatalf("ExitCode = %d, want 3", res.ExitCode)
	}
	if strings.TrimSpace(res.Stdout) != "out" {
		t.Fatalf("Stdout = %q, want out", res.Stdout)
	}
	if strings.TrimSpace(res.Stderr) != "err" {
		t.Fatalf("Stderr = %q, want err", res.Stderr)
	}
}

func TestExecRunnerClassifiesMissingBinary(t *testing.T) {
	res, err := sbx.ExecRunner{}.Run(context.Background(), "sbx-does-not-exist-xyz")
	if err == nil {
		t.Fatal("Run = nil error, want a spawn failure")
	}
	if res.ExitCode != -1 {
		t.Fatalf("ExitCode = %d, want -1 when the process never started", res.ExitCode)
	}
	if !(&sbx.Error{Err: err}).NotInstalled() {
		t.Fatalf("error %v should classify as not installed", err)
	}
}

func TestExecRunnerHonoursContextDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	started := time.Now()
	_, err := sbx.ExecRunner{CancelGrace: 50 * time.Millisecond}.Run(ctx, "sleep", "5")
	if err == nil {
		t.Fatal("Run = nil error, want the deadline to abort it")
	}
	if elapsed := time.Since(started); elapsed > 3*time.Second {
		t.Fatalf("Run took %s; the grace period was not applied", elapsed)
	}
}
