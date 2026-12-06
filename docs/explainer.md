# How sbx-ui works

> **Note:** this document describes the original `net/http` server. sbx-ui now
> runs on Laravel for Go with Inertia + React (see the README for the layout).
> The CLI logic, API contract, screens and security model described below are
> unchanged; only the serving layer moved.

## About

`sbx-ui` is a local browser front end for Docker Sandboxes. It is a single Go
binary that shells out to the `sbx` CLI, serves the results as JSON, and hands
the browser a compiled React app embedded in the same executable. It shows every
sandbox, the policy rules in force, and allowed or blocked connections onone page, and lets you create and run sandboxes, add policy rules, answer
pending approvals, and edit the settings that drive the CLI. The CLI remains the
source of truth; the UI is a view of its state plus a control surface.

Version `0.1.0`.

- [The one-paragraph version](#the-one-paragraph-version)
- [Request lifecycle](#request-lifecycle)
- [Layers](#layers)
- [What each screen does](#what-each-screen-does)
- [How failures become status codes](#how-failures-become-status-codes)
- [Why `--no-input` is always passed](#why-no-input-is-always-passed)
- [Build and embed pipeline](#build-and-embed-pipeline)
- [Scripts](#scripts)
- [Settings](#settings)
- [Testing](#testing)
- [Security checks](#security-checks)
- [File map](#file-map)
- [Common changes](#common-changes)
- [Not built yet](#not-built-yet)

## The one-paragraph version

There is no database and no background worker. Reads are thin projections of
stateless CLI commands; writes run the matching `sbx` verb. When you open
`http://127.0.0.1:8787/?token=...`, the token is exchanged for a cookie and the
browser asks Go for JSON; Go reads your saved settings, runs `sbx` as a child
process with a per-request deadline, parses stdout as JSON, and returns it.
React renders it. Refresh means "run the CLI again"; create streams its output
over SSE.

## Request lifecycle

```mermaid
sequenceDiagram
    participant B as Browser (React)
    participant H as Go http.Server
    participant W as internal/web
    participant S as settings.Store
    participant C as sbx.Client
    participant CLI as sbx CLI

    B->>H: GET /api/policy
    H->>W: ServeMux route (GET /api/policy)
    W->>S: Load() — read on every request
    S-->>W: binary, cloud, timeoutSeconds
    W->>C: context.WithTimeout(15s)
    C->>CLI: sbx --no-input policy ls --json
    CLI-->>C: JSON on stdout, or exit code ≠ 0
    C-->>W: []PolicyRule, or *sbx.Error
    W-->>B: 200 { rules, fetchedAt } or 502/503/504 { error, kind }
```

Two properties matter here:

1. **Settings are read per request, not at startup.** Changing the binary path
   or timeout in the UI takes effect on the next click, with no restart. The
   cost is one small file read per request.
2. **Every request gets its own `context` with a deadline.** One hung `sbx`
   call cannot block the next one; it dies at the deadline and returns 504.

## Layers

```
main.go                 flag parsing, go:embed of dist/, HTTP server, shutdown
├── internal/web        routing, status mapping, SPA fallback, request logging
│   ├── internal/sbx    argv assembly, process execution, JSON models
│   └── internal/settings  JSON file store (atomic writes)
└── internal/browser    opens the UI in the default browser
web/                    React + TypeScript + Tailwind, built by Vite into dist/
```

### `main.go`

- `--addr` flag, default `127.0.0.1:8787`. Loopback-only by default on purpose:
  this process can run `sbx` commands on your behalf, so it should not be
  reachable from the network without you deciding to change the address.
- `--open` flag, default `true`, launches the UI in the default browser. The
  listener is bound first, so a bad address is reported before any page opens;
  a failed opener is logged and the server keeps running. Pass `--open=false`
  over SSH or when running as a background service.
- `--token` flag, default generated, is the API token. The browser is opened
  with `?token=...`; `web.withAuth` exchanges it for an HttpOnly, SameSite
  cookie. `--token` pins a stable value for scripts or remote use.
- `-log` flag, default `false`, enables the per-request access log. The startup
  line, auth token, shutdown message and errors always print; request logs are
  opt-in because a normal run would otherwise fill the terminal.
- `--detach` re-executes the binary in a new session, redirects its output to a
  `0600` `.sbx-ui.log`, writes a `0600` `.sbx-ui.pid`, and returns.
  `sbx-ui stop` reads that
  PID, sends SIGTERM, waits up to five seconds, then sends SIGKILL. The shell
  scripts use the same files, so the binary and scripts can stop each other.
- `service_unix.go` provides the Unix implementation of detached mode — a new
  session via `Setsid`, plus the `SIGTERM`/`SIGKILL` and liveness primitives
  behind `sbx-ui stop`. `service_other.go` supplies unsupported-platform stubs,
  mirroring how `internal/terminal/terminal_other.go` stubs out macOS-only
  Terminal.app execution.
- `//go:embed all:dist` puts the compiled frontend inside the binary. `all:`
  includes files whose names start with `.` or `_`, which Vite emits.
- `http.Server` sets `ReadHeaderTimeout: 5s` and nothing else; per-request
  deadlines come from settings.
- `signal.NotifyContext` on SIGINT/SIGTERM starts a 5s graceful `Shutdown`.

### `internal/web`

`Server{store, assets}` exposes `Handler()`, which builds a `http.ServeMux`:

```go
mux.HandleFunc("GET /api/status", s.handleStatus)
mux.HandleFunc("GET /api/sandboxes", s.handleSandboxes)
mux.HandleFunc("POST /api/sandboxes", s.handleCreateSandbox) // SSE
mux.HandleFunc("POST /api/sandboxes/{name}/start", s.handleStartSandbox)
mux.HandleFunc("POST /api/sandboxes/{name}/stop", s.handleStopSandbox)
mux.HandleFunc("POST /api/sandboxes/{name}/run", s.handleRunSandbox)
mux.HandleFunc("POST /api/sandboxes/{name}/exec", s.handleExecSandbox)
mux.HandleFunc("POST /api/sandboxes/{name}/remove", s.handleRemoveSandbox)
mux.HandleFunc("GET /api/policy", s.handlePolicy)
mux.HandleFunc("POST /api/policy/allow", s.handlePolicyAllow)
mux.HandleFunc("POST /api/policy/deny", s.handlePolicyDeny)
mux.HandleFunc("GET /api/policy/check", s.handlePolicyCheck)
mux.HandleFunc("GET /api/approvals", s.handleApprovals)
mux.HandleFunc("GET /api/approvals/{id}", s.handleInspectApproval)
mux.HandleFunc("POST /api/approvals/{id}/respond", s.handleRespondApproval)
mux.HandleFunc("GET /api/activity", s.handleActivity)
mux.HandleFunc("GET /api/settings", s.handleGetSettings)
mux.HandleFunc("PUT /api/settings", s.handlePutSettings)
mux.HandleFunc("/api/", s.handleAPI)   // 405 for known paths, 404 otherwise
mux.Handle("/", s.static())            // embedded assets + SPA fallback
```

Three details that are easy to get wrong:

- **`apiRoutes` is a second copy of the route table.** Go's mux only knows the
  method+path patterns, so a wrong method falls through to the catch-all and
  would answer `200` with `index.html`. The map lets `handleAPI` answer `405`
  with an `Allow` header instead. Add a route, add it to the map. The lifecycle
  routes contain a parameter, so `isSandboxActionPath` performs the same check
  for `/api/sandboxes/{name}/(start|stop|run|exec|remove)`; `isApprovalPath`
  covers the approval detail and respond routes.
- **`static()` checks the file exists before delegating.** If it did not, the
  file server's own 404 would be swallowed and every typo would return HTML.
  Missing assets get a 200 `index.html` so client-side routes survive a reload;
  a genuinely empty `dist/` returns 503 with the command to run.
- **`withLogging` wraps a `statusRecorder`,** so the log line shows the real
  status code rather than always 200.

### `internal/sbx`

- `Client{Binary, Cloud, Runner}` is a value type — cheap to copy, no state.
- `argv()` prepends global flags before the subcommand: `--cloud` when settings
  ask for it, then always `--no-input` (see below).
- `Runner` is the minimal capture interface; tests inject a fake and never
  shell out: `fakeRunner{stdout: rawJSON}`. `Streamer` is the optional progress
  interface used by create. `Client.Stream` falls back to `Runner.Run` and emits
  the captured output in two chunks when a runner does not stream.
- `ExecRunner` sets `cmd.Cancel` to send **SIGTERM**, not SIGKILL, and
  `WaitDelay: 2s`. Killing a `create`/`run` outright can leave a half-created
  sandbox behind.
- `*Error` keeps `Args`, `Stdout`, `Stderr`, `ExitCode` and the wrapped error.
  `NotInstalled()`, `TimedOut()` and `Canceled()` are `errors.Is` checks, which
  is what the HTTP layer maps to statuses.
- `stream.go` adds `ExecRunner.Stream`, which forwards complete lines from
  stdout and stderr while the process runs. `CreateSandbox` uses it. Approvals
  have their own list/inspect/respond methods in `approvals.go`.
- Models are plain structs with the CLI's JSON tags. `decodeJSON` treats empty
  output as "no rows" because several `sbx` commands print nothing rather than
  an empty array. Handlers then normalise a nil slice to `[]` so the UI never
  receives `null` where it expects a list.

### `internal/terminal`

`exec` needs a TTY, so it cannot go through the captured `Runner`: the request
would hang until the shell exited. `sbx.TerminalCommand` builds
`sbx exec -it NAME bash` with every argument shell-quoted, and `TerminalRunCommand`
builds `sbx run --name NAME` for the interactive Run action. `terminal.Open`
hands either command to Terminal.app through `osascript`. The HTTP call returns
once the window exists, not when the agent or shell inside it closes. Non-macOS
hosts return `ErrUnsupported`, which the handler maps to `501
terminal-unsupported`.

### `internal/browser`

`browser.Open` maps `runtime.GOOS` to `open` on macOS, `xdg-open` on Linux or
`rundll32` on Windows, runs it with the URL as a single argument, and returns
when the opener exits. `main` calls it only after binding the port. A failure is
logged rather than fatal, so a headless or locked-down host still serves the UI.
`Command(goos, url)` keeps the mapping separate, which lets tests check every
platform without launching anything.

### `internal/settings`

A single JSON file in the OS config directory. `Open` creates the directory
once; `Load` runs on every request; `Save` validates, writes to a `0600` temp
file in the same directory, then `os.Rename`s over the target. A crash mid-write
cannot leave a truncated config.

## What each screen does

| Screen | API call | CLI command | Notes |
| --- | --- | --- | --- |
| Sandboxes | `GET /api/sandboxes` | `sbx ls --format json` | Filter over name, agent, status, workspaces; Create dialog streams output; row Start/Stop/Run/Exec/Remove actions; details drawer |
| Policy | `GET /api/policy` | `sbx policy ls --json` | Filter by decision + resource type; add allow/deny network rules; check a target against policy |
| Approvals | `GET /api/approvals` | `sbx policy approval ls --json` | Pending requests; inspect and respond with an offered option |
| Activity | `GET /api/activity` | `sbx policy log --json` | Allowed/blocked tabs |
| Settings | `GET`/`PUT /api/settings` | — | Writes the JSON file, no CLI call |

Activity entries render as a generic key/value list rather than a fixed schema,
because the CLI does not document the per-entry shape and it varies by attempt
kind. A typed model would silently drop fields the day the CLI adds one.

Create posts to `POST /api/sandboxes` and consumes an SSE stream with `start`,
`output`, `done` and `error` events. Start, Stop, Run, Exec and Remove on the
Sandboxes table post to `/api/sandboxes/{name}/start|stop|run|exec|remove`.
`sbx` has no `start` verb, so start is `sbx run --detach --name NAME`: the agent
is read from the sandbox's stored spec, and detaching avoids opening an
interactive session the browser cannot show. Stop is `sbx stop NAME`, which
keeps the sandbox and its state. Remove is `sbx rm --force NAME`; `--force`
answers the confirmation prompt that `--no-input` would otherwise turn into a
failure. Run and Exec are interactive: the server has no TTY, so it builds
`sbx run --name NAME` or `sbx exec -it NAME bash` and asks Terminal.app to run
it. All lifecycle routes reject names outside
`[A-Za-z0-9][A-Za-z0-9._-]*` with `400 invalid-name` before doing anything, so a
name like `--force` cannot be parsed as a CLI flag.

`App.tsx` holds the tab state and a `nonce`. Incrementing the nonce remounts the
active view with `key={nonce}`, which is how Refresh refetches without any
global state library.

## How failures become status codes

| Situation | Status | `kind` |
| --- | --- | --- |
| `sbx` binary not found | 503 | `not-installed` |
| Deadline exceeded | 504 | `timeout` |
| Request context cancelled | 408 | `canceled` |
| Non-zero exit, bad JSON, other spawn error | 502 | `command-failed` |
| Terminal.app could not be opened | 502 | `terminal-failed` |
| `exec` on a non-macOS host | 501 | `terminal-unsupported` |
| Wrong method on a known path | 405 + `Allow` | `method-not-allowed` |
| Unknown `/api/*` | 404 | `not-found` |
| Invalid or oversized PUT body | 400 | `invalid-body` / `invalid-settings` |
| Invalid sandbox name on a lifecycle route | 400 | `invalid-name` |
| Missing or invalid auth token | 401 | `unauthorized` |
| Cross-origin browser request | 403 | `cross-origin` |
| Invalid policy host, approval id or create request | 400 | `invalid-host` / `invalid-id` / `invalid-agent` |

`GET /api/status` is the exception: it always answers `200`, with `ok: false`
and a `kind`. A missing CLI is a configuration problem, not a request failure,
and the header needs a payload to render "cli unavailable" plus a pointer to
Settings instead of an empty page.

## Why `--no-input` is always passed

`sbx` prompts for decisions (policy presets, confirmations) when it needs input.
A browser request has no TTY. Without the flag, a prompt would block until the
context deadline expired and the user would see a timeout with no explanation.
With it, the command fails fast and the error text tells you which command to
run in a terminal.

## Build and embed pipeline

```
web/src/*.tsx  ──vite──▶  dist/  ──go:embed──▶  binary  ──▶  browser
```

```bash
cd web
bun install                  # first time only
bun run build                # tsc --noEmit && vp build → ../dist
go run .                     # serves dist/ from memory on :8787
```

The build runs through **Vite+** (`vp build`, Vite 8 + Rolldown) and packages
are installed with **Bun**. `vite` is aliased to `@voidzero-dev/vite-plus-core`
in `web/package.json` so the React and Tailwind plugins share Vite+'s single
Vite instance.

`web/go.mod` is a deliberate stub: it marks `web/` as a nested module so the Go
build never walks `node_modules/`, where `flatted` ships a Go port that would
otherwise show up as a package of this application.

`go build` fails until `dist/` exists — the embed pattern needs at least one
matching file. That is deliberate: it makes a stale-assets mistake impossible to
ship, because you cannot compile without having built the frontend.

For frontend work, run both halves and let Vite proxy `/api` to Go, so you get
hot reload without rebuilding the binary:

```bash
go run .                    # terminal 1, API on :8787
cd web && bun run dev       # terminal 2, UI (vp dev) on :5173
```

`bun run check` is the one-pass quality gate: Oxlint, Oxfmt and type-aware
type checks (`vp check`). It ignores `node_modules/` and `dist/` through
`lint.ignorePatterns` in `vite.config.ts`; without that, `vp check` lints
dependency sources and reports findings this repo cannot fix.

Styling is Tailwind v4. There is no `tailwind.config.js`: the palette lives in
`web/src/styles.css` under `@theme`, which generates `bg-surface`, `text-ink`,
`text-accent` and friends.

### UI components

Reusable controls are vendored from [shadcn/ui](https://ui.shadcn.com) into
`web/src/components/ui` instead of being rewritten per view. They keep shadcn's
API and `class-variance-authority` variants, but are themed to this project's
palette (`border-edge`, `bg-surface`, `text-muted`, emerald accents) rather than
shadcn's `background`/`border`/`muted` variables, because those names already
mean app-specific colors here. `src/lib/utils.ts` holds the standard `cn`
helper, and `@/*` aliases `src/*` in both `tsconfig.json` and `vite.config.ts`.

To add one, run `bunx shadcn@latest add <component>` from `web/`, then swap its
token classes to the palette. `Panel`, the tone-aware `Badge`, the dense
`table.grid` styles and the underline/segment tab strips stay local: they encode
this UI's layout. `Select`, `Checkbox` and `Tabs` are still native because
shadcn's versions are Radix-based and would change their DOM and keyboard
behavior.

## Scripts

Four scripts wrap the toolchain so the README can stay short:

| Script | What it runs |
| --- | --- |
| `./install.sh` | `bun install --frozen-lockfile` in `web/`, then `go mod download` |
| `./build.sh` | `bun run build` (`tsc --noEmit && vp build` → `dist/`), then `go build -trimpath -o bin/sbx-ui .` |
| `./start.sh` | builds if `bin/sbx-ui` is missing, then starts it under `nohup` (opening the browser unless `--open=false`), writing `.sbx-ui.pid` and a fresh `.sbx-ui.log` |
| `./stop.sh` | reads the pid file, sends SIGTERM, waits up to 5s, then KILL; removes the pid file |

The running server writes `.sbx-ui.log` and `.sbx-ui.pid`. Those are runtime
state, not source, and are ignored by Git along with other `*.log` and `*.err`
files. The explainer itself is tracked documentation, not a log.

`start.sh` forwards its arguments to the binary, so `./start.sh --addr
127.0.0.1:9000` needs no edits, `./start.sh --open=false` starts without a
browser, and `./start.sh -log` writes the access log to `.sbx-ui.log` as well.
The binary's own `./bin/sbx-ui --detach` and `./bin/sbx-ui stop` use the same pid
and log files, so either entry point can stop a server started by the other. It refuses to start a second copy while the pid
file points at a live process, and after a one-second grace period it reports the
log tail if the process died (port already in use, missing embedded UI) instead of
leaving a stale pid file. `stop.sh` is idempotent: no pid file, or one pointing at
a dead process, prints `not running` and exits 0, so a teardown step can run
twice. Both scripts only track the binary they started; for a foreground run use
`go run .` and Ctrl-C.

`./check.sh` and `./security.sh` are the verification pair described in
[Testing](#testing) and [Security checks](#security-checks); these four only
install, build and run.

## Settings

`<os-config-dir>/sbx-ui/settings.json`; on macOS
`~/Library/Application Support/sbx-ui/settings.json`.

```json
{
  "binary": "sbx",
  "cloud": false,
  "timeoutSeconds": 15
}
```

- `binary`: name on `PATH` or an absolute path. Empty means `sbx`.
- `cloud`: adds `--cloud` to every command.
- `timeoutSeconds`: 1–300, rejected outside that range on `PUT`. Zero is
  normalised to the default 15. This is the deadline for a single `sbx` call,
  so it also bounds how long a UI request can hang.

`PUT /api/settings` decodes with `DisallowUnknownFields` and a 16 KiB body cap,
so a typo in a field name is an error rather than a silently ignored setting.

## Testing

### Where the tests live

Most tests live outside the package under `internal/tests/`, one directory per
package under test, each with a `doc.go` marker. A few white-box tests sit
beside the code when an unexported error path needs fault injection:

| Directory | Package | Files |
| --- | --- | --- |
| `internal/tests/sbx` | `sbxtest` | `sbx_test.go`, `client_test.go`, `defaults_test.go` |
| `internal/tests/settings` | `settingstest` | `settings_test.go` |
| `internal/tests/web` | `webtest` | `web_test.go`, `contract_test.go`, `edge_test.go`, `edge_more_test.go` |
| `internal/tests/browser` | `browsertest` | `browser_test.go` |
| `internal/tests/terminal` | `terminaltest` | `terminal_test.go` |
| `internal/tests/main` | `maintest` | `main_test.go` |
| `internal/settings` | `settings` | `save_test.go` (white-box write failures) |
| `internal/web` | `web` | `server_internal_test.go` (white-box helpers) |

The test packages are external on purpose: `package sbxtest` can only import
`sbx`, so the tests exercise exactly the API `main.go` is allowed to use. The
HTTP status mapping, the SPA fallback and the nil-to-`[]` normalisation are
asserted through the real `http.Handler` rather than by exporting internals. The
two white-box exceptions cover what a public API cannot reach: the settings
temp-file failure seam and the unexported route/error helpers. Neither exports a
production helper solely for tests.

`internal/tests/web` builds a real `Handler` with a `fakeRunner` that implements
`sbx.Runner` and returns canned CLI output. That covers JSON parsing, empty
output becoming `[]`, a missing binary mapping to 503 with the right `kind`,
timeouts and cancellations, settings round-trip and rejection, 405 with `Allow`,
404 for unknown paths, the SPA fallback and the missing-asset 503, all without
the real CLI. `contract_test.go` reads `../../../web/src/fixtures/*.json` and
asserts the handlers emit exactly those key paths.

`internal/tests/sbx` covers argv assembly (including the always-present
`--no-input`), JSON parsing, policy commands and cancellation against stub
processes. `internal/tests/settings` covers validation, load/save, defaults and
the temporary-file rename path, including its failure; `internal/settings` adds
the write, close and marshal failures through the injected temp-file seam.
`internal/tests/browser` checks the macOS/Linux/Windows mapping, the
unsupported-platform error, and `Open` against a fake opener on the host,
including the opener's stderr, so no real browser is launched.
`internal/tests/terminal` does the same for `osascript`, checking AppleScript
quoting and failure propagation without opening Terminal.app.

### The test seam, in code

The whole CLI dependency is one interface implementation plus two test doubles:

```go
type fakeRunner struct {
	stdout string
	err    error
}

func (f fakeRunner) Run(context.Context, string, ...string) (sbx.Result, error) {
	return sbx.Result{Stdout: f.stdout, ExitCode: 0}, f.err
}

func newTestServer(t *testing.T, runner sbx.Runner) (*web.Server, *settings.Store) {
	store, err := settings.Open(t.TempDir())          // no real config directory
	if err != nil {
		t.Fatalf("settings.Open: %v", err)
	}
	assets := fstest.MapFS{                            // no real dist/ either
		"index.html": &fstest.MapFile{Data: []byte("<html>ui</html>")},
	}
	srv := web.New(store, assets)
	srv.Runner = runner
	return srv, store
}
```

Requests go through `srv.Handler().ServeHTTP(rec, req)` with
`httptest.NewRecorder()`, so assertions hit the same routing, middleware and
status mapping the browser hits. A runner error carrying an exit code becomes
503 with the right `kind`; a timeout becomes 504; `sbx.Result.Stdout` is the only
input to the JSON parsers. No `PATH` lookup, no child process, no sleeping.

### Testing `main()`

`internal/tests/main/main_test.go` is the only way to reach `main()`: it builds
the binary once (`sync.Once` → `go build -o <tmp>/sbx-ui .` from the repo root),
reserves a free loopback port by binding `127.0.0.1:0`, and starts the server
with `HOME` and `XDG_CONFIG_HOME` pointed at a temp directory so it cannot read
or write real user settings. It then polls `/api/status` until ready and asserts
that `/` and a deep link both return the embedded HTML, that `/api/settings`
reports the temp settings path, and that SIGTERM exits 0 after logging
`stopped`, and that the one-line `sbx-ui running at …` startup message appears.
The server is started with `--open=false`, so the test never opens a browser. A second test passes `--addr 127.0.0.1:not-a-port` and expects the
`listen:` failure to exit non-zero. `requireDist` skips the file when
`dist/index.html` is missing, because the binary cannot be built without it.

The harness is small enough to read in one screen:

```go
addr := freeAddr(t)          // net.Listen("tcp", "127.0.0.1:0"), read port, close
home := t.TempDir()
cmd := exec.Command(binary, "--addr", addr, "--open=false")
cmd.Env = isolatedEnv(home)  // inherited HOME and XDG_CONFIG_HOME are dropped
cmd.Stdout, cmd.Stderr = &logs, &logs

waitForReady(t, base, &logs)          // poll /api/status for 15s
// ... GET /, GET /sandboxes/anything, GET /api/settings ...
cmd.Process.Signal(syscall.SIGTERM)   // expect exit 0 and a "stopped" log line
```

Every assertion is behavioural: the page must contain `<div id="root">`, the
settings path reported by the API must live under the temp `HOME` (and its
directory must exist), and shutdown is judged by the process exit status plus the
log line, not by reaching into server internals. `t.Cleanup` kills the process if
a failure skips the shutdown path. `TestDetachedServerStopsWithStopCommand`
starts the binary with `--detach` in a temp working directory, waits for it, runs
`sbx-ui stop`, and checks that the pid file is gone;
`TestStopCommandReportsNotRunning` covers the empty case.

### Coverage

- **Frontend:** `web/tests/` holds 17 suites (108 tests) and is gated at **100%
  lines, branches, functions and statements** by `thresholds` in
  `vite.config.ts`, with coverage `include` limited to `src/**/*.{ts,tsx}`. The
  suites run through `vp test` in jsdom, mock `fetch`, the loader and the `api`
  module, and cover `api.ts`, `hooks.ts`, every UI primitive, `App.tsx`, all four
  views and the `main.tsx` bootstrap. The reporter is text-only so a JSON summary
  cannot land in `coverage/` and be reformatted on the next check.
- **Contract, both directions:** `web/tests/contract.test.ts` checks that the
  TypeScript types declare every fixture key with `Record<keyof T, true>`, so
  adding a field on one side only fails to compile; the Go contract test checks
  the handlers emit the same keys. The JSON in `web/src/fixtures/` is the single
  source both sides read.
- **Go:** `go test -coverpkg=./internal/... -count=1 -coverprofile=<mktemp>
  ./internal/...`. `-coverpkg` makes the test binaries report on the real
  packages (each would otherwise measure only its own empty package); running
  every internal package includes both the external tests under
  `internal/tests/` and the white-box tests beside `settings` and `web`;
  `-count=1` defeats the test cache so a green run means the tests executed.
  The aggregate is checked with `go tool cover -func | tail -1`.

```bash
profile="$(mktemp)"
trap 'rm -f "$profile"' EXIT
go test -coverpkg=./internal/... -count=1 -coverprofile="$profile" ./internal/...
coverage="$(go tool cover -func="$profile" | tail -1 | awk '{print $3}')"
[ "$coverage" = "100.0%" ]
```

The profile is a temp file removed on exit, so no coverage artifact gets
committed or reformatted. `check.sh` fails unless the aggregate is exactly
`100.0%`. The browser launcher is exercised against a fake host opener (`open`
on macOS, `xdg-open` on Linux) and Terminal against a fake `osascript`; the
Windows mapping is unit-tested without launching `rundll32`. The settings failure
branches use injected temp files, and `ExecRunner` cancellation is exercised with
a real child process. `main()` runs as a child process and is covered
behaviourally by `internal/tests/main`, not by the Go profile.

### The gate

```bash
./check.sh
```

`check.sh` runs in dependency order — `vp check`, `vp test --coverage`,
`vp build` (which produces the embedded `dist/`), then `gofmt -l`, `go build`,
`go vet` and `go test` — and stops at the first failure. The frontend is built
before any `go` command because the Go build embeds `dist/`. Both coverage gates
are enforced at 100%. No step is piped, so the exit status is the failing
command's own; `gofmt -l` prints the offending files and the fix command.

## Security checks

### What runs

`./security.sh` is deliberately separate from `./check.sh`: it downloads a
vulnerability database and installs pinned scanner binaries into `GOPATH/bin`,
so it needs network access and would make the fast, offline gate fragile.

| Check | Tool | Version | Fails on |
| --- | --- | --- | --- |
| Go vulnerabilities | `govulncheck ./...` | v1.10.0 | advisories reachable from this module's call graph |
| Go static analysis | `gosec -quiet ./...` | v2.30.0 | security findings in the Go sources |
| npm dependencies | `bun audit` (in `web/`) | Bun 1.3.14 | advisories in the locked dependency tree |
| secrets in the tree | `gitleaks dir .` | v8.30.1 | provider tokens, private keys and credentials matching the rules |

`govulncheck` is reachability-aware: an advisory in an unused transitive package
does not fail the run, only code this module can actually call. All three tool
versions are pinned in the script so a laptop and CI report the same findings.
The scanner modules need Go 1.24–1.26, all above the project's `go 1.22`, so the
CI security job pins `go-version: "1.26"` instead of using `go-version-file` —
that avoids a surprise toolchain download inside `go install`. Locally, with
`GOTOOLCHAIN=auto` (the default), `go install` fetches the newer toolchain when
the installed Go is older.

The script is a straight sequence, so its exit status is the status of whichever
tool failed:

```bash
GOVULNCHECK_VERSION="v1.10.0"
GOSEC_VERSION="v2.30.0"
GITLEAKS_VERSION="v8.30.1"

command -v govulncheck >/dev/null || go install "golang.org/x/vuln/cmd/govulncheck@${GOVULNCHECK_VERSION}"
command -v gosec >/dev/null || go install "github.com/securego/gosec/v2/cmd/gosec@${GOSEC_VERSION}"
command -v gitleaks >/dev/null || go install "github.com/zricethezav/gitleaks/v8@${GITLEAKS_VERSION}"

govulncheck ./...
gosec -quiet ./...
(cd web && bun audit)
gitleaks dir . --config .gitleaks.toml --no-banner --redact --exit-code 1
```

The install lines are the only network-dependent part and become no-ops once the
binaries exist in `GOPATH/bin`. `go install` is deliberately outside `go.mod`:
the scanners are tools, not dependencies of the server, so they should not appear
in the module graph or in `go.sum`. gitleaks is installed via its pre-rename
module path (`github.com/zricethezav/gitleaks/v8`) because that is what its
`go.mod` still declares, even though releases live under `github.com/gitleaks`.

Secrets are scanned with `gitleaks dir` rather than `gitleaks git`: this checkout
may have no history, and CI clones are shallow, so the tree that exists is the
thing worth checking. `.gitleaks.toml` extends the default rules and allowlists
only vendored or generated paths (`node_modules/`, `dist/`, `coverage/`), which
keeps a finding attributable to a file this repository owns. `--redact` masks
the matched secret in output, so a real leak is not republished into CI logs; the
non-zero exit still fails the job.

The step also self-checks before scanning: it plants a fake GitHub token in a
temporary directory and requires gitleaks to report a leak, then moves the token
under `node_modules/` and requires silence. That covers the failure a green
secret scan cannot: a missing config, a renamed rule set, or an allowlist so
broad it hides everything would all look like "no secrets found". The planted
token is assembled from two string fragments, so the script itself does not
contain a matchable token, and the whole probe costs about two milliseconds.
If gitleaks fails to run at all, the error text is reported as a self-test
failure rather than counted as a detection.

### What gosec found, and what changed

The first run reported six issues, all fixed in code rather than suppressed:

| Rule | Location | Change |
| --- | --- | --- |
| G301 | `internal/settings/settings.go` | config directory `0755` → `0750` |
| G302 | `internal/settings/settings.go` | settings file `0644` → `0600` |
| G104 | `internal/settings/settings.go` | temp-file `Close` on the write-failure path now joins its error into the returned one |
| G104 | `internal/web/server.go` | index `Write` error is logged instead of dropped |
| G104 | `internal/web/server.go` | SPA existence probe uses `fs.Stat` instead of `Open` with an unchecked `Close` |
| G706 | `internal/web/server.go` | request log quotes method and path with `%q` so a crafted URL cannot forge log lines |

The permission tightening is the durable part: settings never travel over the
network, and `0600`/`0750` mean another local account cannot read the file or
traverse the directory. The `fs.Stat` change also removed a file handle from the
static-asset path rather than merely silencing the warning.

A later scan after the detach, platform-launcher, and streaming changes found
six more:

| Rule | Location | Change |
| --- | --- | --- |
| G702/G204 | `main.go` | local suppression: re-exec the same binary with its own flags, no shell |
| G204 | `internal/terminal/terminal_darwin.go` | local suppression: fixed `osascript`, script passed as one argv value |
| G204 | `internal/browser/browser_{darwin,linux,windows}.go` | local suppression: fixed platform opener, URL passed as one argv value |
| G204 | `internal/sbx/stream.go` | local suppression: the streamed create command uses the same argv-only client |
| G302 | `main.go` | detached log file `0644` → `0600` |
| G306 | `main.go` | pid file `0644` → `0600` |

The two file-mode findings were fixed in code. The re-exec, terminal,
browser-opener, and streaming paths are intentional argv-only launches and are
suppressed locally.

A single `gosec` run only loads files matching the host `GOOS`, so a macOS run
never saw `browser_linux.go`; the Linux CI runner did. `security.sh` now scans
`darwin`, `linux`, and `windows` explicitly, and supplies a temporary embed
placeholder when `dist/` is absent so package loading stays clean.

### The suppressions

The `#nosec` markers are all local, with the reason written next to them:

- `G204` in `internal/sbx/runner.go`: the server exists to run the
  user-configured `sbx` binary. Arguments are passed positionally, never through
  a shell, and the browser cannot supply a command line.
- `G204`/`G702` in `main.go`: detached mode must re-exec the same binary with
  the user's own flags. The executable comes from `os.Executable`, the arguments
  are passed as an argv slice, and no shell is involved.
- `G204` in `internal/terminal/terminal_darwin.go`: `osascript` is a fixed
  executable and the AppleScript is a quoted argv value.
- `G204` in `internal/sbx/stream.go`: streamed create runs the same
  user-configured `sbx` binary with argv-only arguments, never a shell.
- `G124` in `internal/web/auth.go`: the default loopback UI is HTTP, so the
  cookie's `Secure` flag is conditional on `r.TLS`; `HttpOnly` and
  `SameSite=Strict` are always set.
- `G204` in `internal/browser/browser_{darwin,linux,windows}.go`: each uses a
  fixed platform opener (`open`, `xdg-open`, or `rundll32`), and the URL is one
  argv value rather than a shell string.
- `G706` in `internal/web/server.go`: gosec's taint analysis cannot see that
  `%q` already escapes the tainted method and path.

The markers look like this in the source:

```go
cmd := exec.CommandContext(ctx, name, args...) // #nosec G204
```

```go
// %q on the request-controlled fields so a crafted path cannot inject
// newlines or fake log entries; gosec's taint rule cannot see that.
// #nosec G706 -- both tainted values are quoted with %q.
log.Printf("%q %q %d %s", r.Method, r.URL.Path, rec.status, ...)
```

A `#nosec` marker on (or directly above) the flagged line, naming the rule and
the reason, keeps the suppression local: no global exclude list, so a genuinely
new `G204` elsewhere still fails the run.

`gosec` runs once per supported `GOOS`; each run prints `Nosec: 7` on macOS or
`Nosec: 6` on Linux and Windows, with `Issues: 0`. The suppression count is
visible in CI output, and a newly added one shows up as a changed number in
review.

### Frontend

Vite+ ships no security command, and Oxlint has no `eslint-plugin-security` port
— its built-in plugins are eslint, import, react, typescript, jsx-a11y and
friends — so there is no security plugin to switch on. The honest equivalent:

- `vite.config.ts` enables high-signal rules under `lint.rules`, and they run on
  every `vp check`: `no-eval`, `no-implied-eval`, `no-new-func`, `no-script-url`,
  `no-prototype-builtins`, `react/no-danger`, `react/jsx-no-target-blank`.
- Dependency risk is `bun audit`, which reads the lockfile-backed tree.
- The rules were verified to bite: a temporary file containing `eval("2 + 2")`
  made `vp lint` exit 1 with a `no-eval` error, and removing it returned the
  project to zero findings. No such file remains.

The rules live next to the rest of the Vite+ config:

```ts
lint: {
  ignorePatterns: ["node_modules/**", "dist/**", "coverage/**"],
  options: { typeAware: true, typeCheck: true },
  rules: {
    "no-eval": "error",
    "no-implied-eval": "error",
    "no-new-func": "error",
    "no-script-url": "error",
    "no-prototype-builtins": "error",
    "react/no-danger": "error",
    "react/jsx-no-target-blank": "error",
  },
},
```

They are errors, not warnings, so `vp check` fails the gate. `bun audit` covers
the other half — a rule cannot see a compromised transitive package.

This is lint-level coverage, not taint analysis. It catches runtime code
evaluation, `javascript:` URLs, raw HTML injection and unsafe
`target="_blank"`, but it will not follow data from `fetch` into a dangerous
sink the way a taint-based scanner would. That gap is why dependency risk is
audited separately and why the Go side uses a real vulnerability scanner.

### What the code already does

The scans matter less than the properties they protect, so it is worth listing
what the implementation does by construction:

- The listener defaults to `127.0.0.1:8787`; exposing it on the network is an
  explicit `--addr` choice, not a default.
- Every `/api/` request requires the generated token cookie or a Bearer token.
  `Origin` and `Sec-Fetch-Site` checks reject cross-site browser requests, and
  the bootstrap token is exchanged for an HttpOnly, SameSite cookie.
- Every request runs the CLI with a context deadline taken from
  `timeoutSeconds`, so a hung `sbx` cannot pin a connection open indefinitely.
- The CLI is invoked with an argv slice, never through a shell, and always with
  `--no-input`; nothing from the browser is concatenated into a command string.
- Settings are written atomically (a `0600` temp file, then rename) inside a
  `0750` directory, and the `PUT` body is capped at 16 KiB with
  `DisallowUnknownFields`.
- Static files come only from the embedded FS; unknown paths fall back to
  `index.html` rather than a directory listing or arbitrary file read.
- Request logs quote the request-controlled method and path with `%q`, so a
  crafted URL cannot forge log lines.

### CI wiring

`.github/workflows/ci.yml` has two jobs. `check` runs the main gate on every push
and pull request. `security` installs Go 1.26 and Bun, installs the frozen
frontend dependencies, and runs `./security.sh`. Keeping it separate means a
network or advisory-database outage fails that job while leaving the gate's
result meaningful. Both jobs share the workflow's `concurrency` group, so a
newer push cancels an in-flight run.

## File map

```
main.go                          entry point, embed, server, detach/stop, shutdown
service_unix.go                  detached session, SIGTERM/SIGKILL, liveness
service_other.go                 unsupported-platform stubs
internal/browser/browser.go      default-browser command mapping and Open
internal/browser/browser_*.go    per-platform browser execution
internal/terminal/terminal.go    terminal opener API
internal/terminal/terminal_*.go  macOS AppleScript / unsupported stub
internal/sbx/runner.go           Runner interface, ExecRunner, *Error
internal/sbx/client.go           argv assembly, run helpers
internal/sbx/models.go           Sandbox, PolicyRule, PolicyActivity + parsers
internal/sbx/policy.go           allow/deny network rules, policy check
internal/sbx/approvals.go        approval list, inspect, respond
internal/sbx/stream.go           streamed process output and sandbox create
internal/settings/settings.go    settings struct, validation, atomic store
internal/web/server.go           routes, handlers, status mapping, SPA fallback
internal/web/actions.go          create, policy mutations, approvals, run
internal/web/auth.go             token auth and cross-origin rejection
internal/tests/web               handler tests (external package, fake runner)
internal/tests/browser           platform mapping + fake-opener tests
internal/tests/terminal          fake-osascript launcher tests
internal/tests/main              binary end-to-end: build, serve, SIGTERM
web/tests/                       21 frontend suites, 100% coverage gate
web/vite.config.ts               build outDir, coverage thresholds, lint rules
install.sh                       bun install + go mod download
build.sh                         vp build → dist/, go build → bin/sbx-ui
start.sh                         background server, pid and log files
stop.sh                          graceful shutdown from the pid file
check.sh                         the verification gate
security.sh                      govulncheck + gosec + bun audit + gitleaks
.gitleaks.toml                   secret rules extension, vendored paths allowlisted
.github/workflows/ci.yml         check and security jobs
web/src/App.tsx                  shell, tabs, header, refresh
web/src/api.ts                   response types, fetch wrapper, formatters
web/src/hooks.ts                 useAsync
web/src/ui.tsx                   Panel, Badge, Button, Filter, states
web/src/views/*.tsx              Sandboxes, Policy, Approvals, Activity, Settings
web/src/styles.css               Tailwind import, theme tokens, table CSS
```

## Common changes

**Add an endpoint.** Write the handler, register it in `Handler()`, add the path
and methods to `apiRoutes`, add a typed method in `web/src/api.ts`.

**Add a command to the client.** Add a method on `sbx.Client` that calls
`c.run(ctx, ...)` with the argv *after* the global flags, and give it a struct
in `models.go` when it returns JSON. Never parse a human-readable table.

**Change the version.** It lives once, as `web.Version` in
`internal/web/server.go`, and ships in both `/api/status` and `/api/settings` as
`uiVersion`. The header and Settings read it from there.

## Not built yet

- Policy editing is limited to adding network allow/deny rules. There is no
  rule removal, HTTP rule editor, filesystem rule editor, or profile editor.
- Sandbox management beyond the current row actions is not exposed: no prune,
  copy, port publishing, volume, template, or move commands.
- Approvals show pending requests only; there is no approval history view.
- Streaming covers create. Start, stop and remove still wait for the command to
  finish, while run and exec hand off to Terminal.app.
- There is no TLS. The token protects the API, but traffic to a non-loopback
  `--addr` is plaintext unless a reverse proxy terminates HTTPS.
