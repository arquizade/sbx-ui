package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	laravel "go.laravel.com"

	"sbx-ui/bootstrap"
	"sbx-ui/browser"
)

const (
	pidFile     = ".sbx-ui.pid"
	logFile     = ".sbx-ui.log"
	detachedEnv = "SBX_UI_DETACHED"

	tokenEnv = "SBX_UI_TOKEN" // #nosec G101 -- an environment variable name, not a credential.
)

var errInvalidPID = errors.New("invalid pid file")

func main() {
	if len(os.Args) > 1 && os.Args[1] == "stop" {
		if err := stopServer(); err != nil {
			log.Fatal(err)
		}
		return
	}

	addr := flag.String("addr", "127.0.0.1:8787", "address to serve the UI on")
	openBrowser := flag.Bool("open", true, "open the UI in the default browser")
	detach := flag.Bool("detach", false, "run in the background and return")
	tokenFlag := flag.String("token", "", "API token (generated when empty)")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), `Usage: sbx-ui [OPTIONS] [COMMAND]

Options:
  --addr string
        address to serve the UI on (default "127.0.0.1:8787")
  --open[=false]
        open the UI in the default browser (default true)
  --detach
        run in the background and return
  --token string
        API token (generated when empty)

Commands:
  stop
        stop a server started with --detach

Run 'sbx-ui list' for framework commands.
`)
	}
	flag.Parse()

	addrSet := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "addr" {
			addrSet = true
		}
	})
	rawArgs := append([]string(nil), os.Args[1:]...)

	if *detach && os.Getenv(detachedEnv) != "1" {
		if err := startServerDetached(rawArgs); err != nil {
			log.Fatal(err)
		}
		return
	}

	if addrSet {
		if err := useAddr(*addr); err != nil {
			log.Fatal(err)
		}
	}

	token := *tokenFlag
	if token == "" {
		token = os.Getenv(tokenEnv)
	}
	if token == "" {
		token = envFileValue(tokenEnv)
	}
	if token == "" {
		var err error
		token, err = newToken()
		if err != nil {
			log.Fatalf("generate auth token: %v", err)
		}
	}
	if err := os.Setenv(tokenEnv, token); err != nil {
		log.Fatalf("set %s: %v", tokenEnv, err)
	}
	// The framework parses the command line itself, so hand it only the
	// arguments that were not consumed by this binary's flags.
	os.Args = append([]string{os.Args[0]}, flag.Args()...)

	if err := prepareRuntime(); err != nil {
		log.Fatal(err)
	}

	// Console commands (`route:list`, `list`, ...) do not serve, so they get no
	// startup banner and open no browser.
	if len(flag.Args()) == 0 {
		uiAddr := uiURL(*addr)
		fmt.Printf("sbx-ui running at %s\n", uiAddr)
		fmt.Printf("auth token: %s\n", token)
		// The UI is token-gated, so print a URL that already carries the token.
		// It sets the cookie and redirects to /.
		fmt.Printf("open: %s/?token=%s\n", uiAddr, url.QueryEscape(token))

		if *openBrowser {
			openURL := uiAddr + "/?token=" + url.QueryEscape(token)
			go func() {
				// Give the HTTP server a moment to bind before the browser hits it.
				time.Sleep(700 * time.Millisecond)
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				if err := browser.Open(ctx, openURL); err != nil {
					log.Printf("open browser: %v (open %s manually)", err, openURL)
				}
			}()
		}
	}

	laravel.Run(bootstrap.Options())
}

// prepareRuntime supplies the settings a portable binary cannot get from a
// project .env: a persisted encryption key, no-database defaults, and the
// directory that holds public/.
func prepareRuntime() error {
	if os.Getenv("APP_BASE_PATH") == "" {
		if base := locateBasePath(); base != "" {
			if err := os.Setenv("APP_BASE_PATH", base); err != nil {
				return fmt.Errorf("set APP_BASE_PATH: %w", err)
			}
		}
	}

	defaults := map[string]string{
		"LOG_CHANNEL":      "stderr",
		"SESSION_DRIVER":   "cookie",
		"CACHE_STORE":      "memory",
		"QUEUE_CONNECTION": "sync",
		"FEATURE_STORE":    "memory",
		"WORKFLOW_STORE":   "memory",
		"INERTIA_SSR":      "false",
	}
	for key, value := range defaults {
		if os.Getenv(key) == "" {
			if err := os.Setenv(key, value); err != nil {
				return fmt.Errorf("set %s: %w", key, err)
			}
		}
	}

	if os.Getenv("APP_KEY") == "" && envFileValue("APP_KEY") == "" {
		key, err := loadOrCreateKey()
		if err != nil {
			return err
		}
		if err := os.Setenv("APP_KEY", "base64:"+key); err != nil {
			return fmt.Errorf("set APP_KEY: %w", err)
		}
	}
	return nil
}

// locateBasePath finds the directory that holds public/ and .env. The binary
// usually lives in bin/, so the parent directory counts too.
func locateBasePath() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(exe)
	candidates := []string{dir, filepath.Dir(dir)}
	if cwd, err := os.Getwd(); err == nil {
		candidates = append(candidates, cwd)
	}
	for _, candidate := range candidates {
		for _, name := range []string{"public", ".env"} {
			if _, err := os.Stat(filepath.Join(candidate, name)); err == nil {
				return candidate
			}
		}
	}
	return ""
}

// envFileValue reads one simple KEY=value entry from the project's .env. The
// framework loads that file itself, but only after main has already decided
// whether to generate a token or key, so those two decisions peek first.
func envFileValue(key string) string {
	base := locateBasePath()
	if base == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(base, ".env")) // #nosec G304 -- the app's own .env.
	if err != nil {
		return ""
	}
	last := ""
	for _, line := range strings.Split(string(data), "\n") {
		name, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || strings.TrimSpace(name) != key {
			continue
		}
		// A later entry wins, as it does for the framework's own loader; an
		// empty template line does not hide a value set further down.
		if value = strings.Trim(strings.TrimSpace(value), `"'`); value != "" {
			last = value
		}
	}
	return last
}

func configDir() (string, error) {
	if dir := os.Getenv("SBX_UI_CONFIG_DIR"); dir != "" {
		return dir, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("locate config directory: %w", err)
	}
	return filepath.Join(dir, "sbx-ui"), nil
}

func loadOrCreateKey() (string, error) {
	dir, err := configDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", fmt.Errorf("create config directory: %w", err)
	}

	path := filepath.Join(dir, "app.key")
	if data, err := os.ReadFile(path); err == nil { // #nosec G304 -- app.key lives in the app's own config directory.
		key := strings.TrimSpace(string(data))
		if decoded, err := base64.StdEncoding.DecodeString(key); err == nil && len(decoded) == 32 {
			return key, nil
		}
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate app key: %w", err)
	}
	key := base64.StdEncoding.EncodeToString(raw)
	if err := os.WriteFile(path, []byte(key+"\n"), 0o600); err != nil {
		return "", fmt.Errorf("write %s: %w", path, err)
	}
	return key, nil
}

// useAddr copies the --addr flag into the SERVER_HOST and SERVER_PORT variables
// the framework's serve command reads. The framework owns the listener now, so
// an invalid address is reported by it during startup.
func useAddr(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1 || number > 65535 {
		return fmt.Errorf("listen: invalid port %q", port)
	}
	if err := os.Setenv("SERVER_HOST", host); err != nil {
		return fmt.Errorf("set SERVER_HOST: %w", err)
	}
	if err := os.Setenv("SERVER_PORT", port); err != nil {
		return fmt.Errorf("set SERVER_PORT: %w", err)
	}
	return nil
}

// startServerDetached re-executes this binary in a new session, with its output
// going to a log file, then returns. The child inherits the environment marker
// so its own --detach flag does not fork again.
func startServerDetached(args []string) error {
	if pid, err := readPID(); err == nil && processAlive(pid) {
		fmt.Printf("already running (pid %d)\n", pid)
		return nil
	}
	_ = os.Remove(pidFile)

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate executable: %w", err)
	}
	logHandle, err := os.OpenFile(logFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return fmt.Errorf("open log %s: %w", logFile, err)
	}
	defer func() { _ = logHandle.Close() }()

	cmd := exec.Command(exe, args...) // #nosec G204 G702 -- re-exec this binary with the user's own flags, never through a shell.
	cmd.Stdout = logHandle
	cmd.Stderr = logHandle
	cmd.Env = append(os.Environ(), detachedEnv+"=1")
	if err := detachProcess(cmd); err != nil {
		return fmt.Errorf("detach: %w", err)
	}
	pid := cmd.Process.Pid
	if err := os.WriteFile(pidFile, []byte(strconv.Itoa(pid)+"\n"), 0o600); err != nil {
		_ = cmd.Process.Kill()
		return fmt.Errorf("write %s: %w", pidFile, err)
	}

	// Catch an immediate failure (bad address, port in use) instead of
	// reporting a server that is already gone. Wait also reaps the child if it
	// exits; a healthy child keeps running after this process returns.
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		_ = os.Remove(pidFile)
		if err == nil {
			err = errors.New("exited during startup")
		}
		return fmt.Errorf("server exited during startup: %w; see %s", err, logFile)
	case <-time.After(1500 * time.Millisecond):
	}

	fmt.Printf("started pid %d\nlog: %s\nstop: sbx-ui stop\n", pid, logFile)
	return nil
}

// stopServer stops the process named by the pid file, waiting up to five
// seconds for a graceful SIGTERM before falling back to SIGKILL.
func stopServer() error {
	pid, err := readPID()
	switch {
	case errors.Is(err, fs.ErrNotExist):
		fmt.Println("not running")
		return nil
	case errors.Is(err, errInvalidPID):
		_ = os.Remove(pidFile)
		fmt.Printf("not running (stale %s)\n", pidFile)
		return nil
	case err != nil:
		return err
	}
	if !processAlive(pid) {
		_ = os.Remove(pidFile)
		fmt.Printf("not running (stale %s)\n", pidFile)
		return nil
	}

	if err := terminateProcess(pid); err != nil && processAlive(pid) {
		return fmt.Errorf("stop pid %d: %w", pid, err)
	}
	for range 50 {
		if !processAlive(pid) {
			_ = os.Remove(pidFile)
			fmt.Printf("stopped pid %d\n", pid)
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err := killProcess(pid); err != nil && processAlive(pid) {
		return fmt.Errorf("kill pid %d: %w", pid, err)
	}
	_ = os.Remove(pidFile)
	fmt.Printf("killed pid %d after 5s\n", pid)
	return nil
}

func readPID() (int, error) {
	data, err := os.ReadFile(pidFile)
	if err != nil {
		return 0, err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0, fmt.Errorf("%w: %s", errInvalidPID, pidFile)
	}
	return pid, nil
}

func newToken() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// uiURL turns the requested address into a URL a browser can open. A wildcard
// listen address accepts every interface but is not a useful destination, so
// the browser is pointed at loopback instead.
func uiURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	switch host {
	case "", "0.0.0.0", "::":
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}
