package main

import (
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"sbx-ui/internal/browser"
	"sbx-ui/internal/settings"
	"sbx-ui/internal/web"
)

// distFS holds the compiled frontend. `all:` also embeds files whose names start
// with a dot or underscore, which Vite emits for some assets.
//
//go:embed all:dist
var distFS embed.FS

const (
	pidFile     = ".sbx-ui.pid"
	logFile     = ".sbx-ui.log"
	detachedEnv = "SBX_UI_DETACHED"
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
	logRequests := flag.Bool("log", false, "log every HTTP request (access log)")
	detach := flag.Bool("detach", false, "run in the background and return")
	tokenFlag := flag.String("token", "", "API token (generated when empty)")
	flag.Parse()

	if *detach && os.Getenv(detachedEnv) != "1" {
		if err := startServerDetached(os.Args[1:]); err != nil {
			log.Fatal(err)
		}
		return
	}

	configDir, err := os.UserConfigDir()
	if err != nil {
		log.Fatalf("locate config directory: %v", err)
	}
	store, err := settings.Open(filepath.Join(configDir, "sbx-ui"))
	if err != nil {
		log.Fatalf("open settings: %v", err)
	}

	assets, err := fs.Sub(distFS, "dist")
	if err != nil {
		log.Fatalf("locate embedded UI: %v", err)
	}

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}

	token := *tokenFlag
	if token == "" {
		token, err = newToken()
		if err != nil {
			log.Fatalf("generate auth token: %v", err)
		}
	}

	ui := web.New(store, assets)
	ui.AuthToken = token
	ui.LogRequests = *logRequests
	srv := &http.Server{
		Handler:           ui.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	uiAddr := uiURL(ln.Addr())
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	}()
	fmt.Printf("sbx-ui running at %s\n", uiAddr)
	fmt.Printf("auth token: %s\n", token)

	if *openBrowser {
		openCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		openURL := uiAddr + "/?token=" + url.QueryEscape(token)
		if err := browser.Open(openCtx, openURL); err != nil {
			log.Printf("open browser: %v (open %s manually with ?token=...)", err, uiAddr)
		}
		cancel()
	}

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("shutdown: %v", err)
	}
	log.Print("stopped")
}

// startServerDetached re-executes this binary in a new session, with its output
// going to a log file, then returns. The child inherits the environment marker
// so its own -detach flag does not fork again.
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
	case <-time.After(500 * time.Millisecond):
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

// uiURL turns the bound address into a URL a browser can open. A wildcard
// listen address accepts every interface but is not a useful destination, so
// the browser is pointed at loopback instead.
func uiURL(addr net.Addr) string {
	host, port, err := net.SplitHostPort(addr.String())
	if err != nil {
		return "http://" + addr.String()
	}
	switch host {
	case "", "0.0.0.0", "::":
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}
