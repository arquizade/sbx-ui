package maintest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

var (
	buildOnce sync.Once
	binPath   string
	buildErr  error
	repoRoot  = filepath.Join("..", "..", "..")
	mainToken = "test-token"
)

// binaryPath builds the server once and shares it between tests.
func binaryPath(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		dir, err := os.MkdirTemp("", "sbx-ui-bin")
		if err != nil {
			buildErr = err
			return
		}
		binPath = filepath.Join(dir, "sbx-ui")

		cmd := exec.Command("go", "build", "-o", binPath, ".")
		cmd.Dir = repoRoot
		if out, err := cmd.CombinedOutput(); err != nil {
			buildErr = fmt.Errorf("go build: %v\n%s", err, out)
		}
	})
	if buildErr != nil {
		t.Fatalf("build server: %v", buildErr)
	}
	return binPath
}

// requireDist skips when the embedded frontend has not been built, since
// `go build` itself cannot succeed without dist/.
func requireDist(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(repoRoot, "dist", "index.html")); err != nil {
		t.Skip("dist/ not built; run: cd web && bun run build")
	}
}

func freeAddr(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("release port: %v", err)
	}
	return addr
}

func isolatedEnv(home string) []string {
	env := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "HOME=") || strings.HasPrefix(entry, "XDG_CONFIG_HOME=") {
			continue
		}
		env = append(env, entry)
	}
	return append(env, "HOME="+home, "XDG_CONFIG_HOME="+filepath.Join(home, ".config"))
}

func authorizedGet(t *testing.T, url string) (*http.Response, error) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+mainToken)
	return http.DefaultClient.Do(req)
}

func waitForReady(t *testing.T, base string, logs *bytes.Buffer) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := authorizedGet(t, base+"/api/status")
		if err == nil {
			resp.Body.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("server never became ready\n%s", logs.String())
}

func TestMainServesEmbeddedUIAndShutsDownOnSIGTERM(t *testing.T) {
	requireDist(t)
	binary := binaryPath(t)

	addr := freeAddr(t)
	home := t.TempDir()

	var logs bytes.Buffer
	cmd := exec.Command(binary, "-addr", addr, "-open=false", "-token", mainToken)
	cmd.Env = isolatedEnv(home)
	cmd.Stdout = &logs
	cmd.Stderr = &logs

	if err := cmd.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	})

	base := "http://" + addr
	waitForReady(t, base, &logs)
	if !strings.Contains(logs.String(), "sbx-ui running at http://") {
		t.Fatalf("missing startup line\n%s", logs.String())
	}
	if !strings.Contains(logs.String(), "auth token: "+mainToken) {
		t.Fatalf("missing auth token line\n%s", logs.String())
	}

	// The SPA is served from the binary, not from disk.
	page, err := authorizedGet(t, base+"/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	body, err := io.ReadAll(page.Body)
	page.Body.Close()
	if err != nil {
		t.Fatalf("read index: %v", err)
	}
	if page.StatusCode != http.StatusOK || !strings.Contains(string(body), `<div id="root">`) {
		t.Fatalf("GET / = %d, body %q", page.StatusCode, body)
	}

	// A deep link falls back to the same page.
	deep, err := authorizedGet(t, base+"/sandboxes/anything")
	if err != nil {
		t.Fatalf("GET deep link: %v", err)
	}
	deep.Body.Close()
	if deep.StatusCode != http.StatusOK {
		t.Fatalf("deep link = %d, want 200", deep.StatusCode)
	}

	// Settings are written under the isolated HOME, proving the startup path
	// resolved the config directory rather than using the developer's own.
	settingsResp, err := authorizedGet(t, base+"/api/settings")
	if err != nil {
		t.Fatalf("GET /api/settings: %v", err)
	}
	defer settingsResp.Body.Close()
	var settingsPayload struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(settingsResp.Body).Decode(&settingsPayload); err != nil {
		t.Fatalf("decode settings: %v", err)
	}
	if !strings.HasPrefix(settingsPayload.Path, home) {
		t.Fatalf("settings path %q is not under the isolated HOME %q", settingsPayload.Path, home)
	}
	if _, err := os.Stat(filepath.Dir(settingsPayload.Path)); err != nil {
		t.Fatalf("settings directory was not created: %v", err)
	}

	// SIGTERM must trigger the graceful shutdown path.
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("signal: %v", err)
	}

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	select {
	case err := <-exited:
		if err != nil {
			t.Fatalf("server exited with %v, want a clean shutdown\n%s", err, logs.String())
		}
	case <-time.After(15 * time.Second):
		t.Fatalf("server did not exit after SIGTERM\n%s", logs.String())
	}

	if !strings.Contains(logs.String(), "stopped") {
		t.Fatalf("missing shutdown log\n%s", logs.String())
	}
}

func TestDetachedServerStopsWithStopCommand(t *testing.T) {
	requireDist(t)
	if runtime.GOOS == "windows" {
		t.Skip("detached mode uses Unix sessions")
	}

	binary := binaryPath(t)
	dir := t.TempDir()
	home := t.TempDir()
	addr := freeAddr(t)

	start := exec.Command(binary, "-detach", "-addr", addr, "-open=false", "-token", mainToken)
	start.Dir = dir
	start.Env = isolatedEnv(home)
	out, err := start.CombinedOutput()
	if err != nil {
		serverLog, _ := os.ReadFile(filepath.Join(dir, ".sbx-ui.log"))
		t.Fatalf("detach: %v\n%s\n%s", err, out, serverLog)
	}
	if !strings.Contains(string(out), "started pid") {
		t.Fatalf("detach output = %q, want the started pid", out)
	}

	pidPath := filepath.Join(dir, ".sbx-ui.pid")
	pidData, err := os.ReadFile(pidPath)
	if err != nil {
		t.Fatalf("read pid: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(pidData)))
	if err != nil {
		t.Fatalf("parse pid %q: %v", pidData, err)
	}
	t.Cleanup(func() {
		// Only kill a process this test still owns; a failed stop leaves the
		// pid file in place, a successful one removes it.
		if data, err := os.ReadFile(pidPath); err == nil && strings.TrimSpace(string(data)) == strconv.Itoa(pid) {
			if proc, err := os.FindProcess(pid); err == nil {
				_ = proc.Kill()
			}
		}
	})

	base := "http://" + addr
	var readyLogs bytes.Buffer
	readyLogs.Write(out)
	waitForReady(t, base, &readyLogs)

	serverLog, err := os.ReadFile(filepath.Join(dir, ".sbx-ui.log"))
	if err != nil {
		t.Fatalf("read server log: %v", err)
	}
	if !strings.Contains(string(serverLog), "sbx-ui running at "+base) {
		t.Fatalf("server log = %q, want the startup line", serverLog)
	}

	stop := exec.Command(binary, "stop")
	stop.Dir = dir
	stop.Env = isolatedEnv(home)
	out, err = stop.CombinedOutput()
	if err != nil {
		t.Fatalf("stop: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "stopped pid") {
		t.Fatalf("stop output = %q, want the stopped pid", out)
	}
	if _, err := os.Stat(pidPath); !os.IsNotExist(err) {
		t.Fatalf("pid file still exists after stop: %v", err)
	}
}

func TestStopCommandReportsNotRunning(t *testing.T) {
	requireDist(t)

	cmd := exec.Command(binaryPath(t), "stop")
	cmd.Dir = t.TempDir()
	cmd.Env = isolatedEnv(t.TempDir())
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("stop: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "not running") {
		t.Fatalf("output = %q, want not running", out)
	}
}

func TestMainExitsNonZeroWhenItCannotListen(t *testing.T) {
	requireDist(t)

	out, err := exec.Command(binaryPath(t), "-addr", "127.0.0.1:not-a-port").CombinedOutput()
	if err == nil {
		t.Fatalf("expected a non-zero exit, output: %s", out)
	}
	if !strings.Contains(string(out), "listen:") {
		t.Fatalf("output = %q, want the listen failure to be logged", out)
	}
}
