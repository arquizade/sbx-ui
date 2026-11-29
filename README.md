# sbx-ui

A browser view of Docker Sandboxes.

The `sbx` CLI answers one question at a time. "What is running, what is it allowed
to reach, and why was that connection blocked?" means several commands and reading
their output in sequence. sbx-ui puts those answers on one page: every sandbox and
its state, the policy rules in force, allowed and blocked network activity, and
the settings that drive the CLI.

It is deliberately one process and one file. A small Go `net/http` server wraps
the `sbx` CLI, turns its output into JSON, and serves a React + TypeScript +
Tailwind UI embedded in the binary with `go:embed`. Nothing else to deploy, no
database, no duplicated configuration: `sbx` stays the source of truth, and the UI
is a view of its state plus a control surface for settings.

What it is for:

- **Sandboxes** — every sandbox and its state, without repeated `sbx ls` calls;
  start, stop, exec, remove, and full details from a row.
- **Policy** — the rules that decide what sandboxes may reach.
- **Activity** — allowed and blocked connections in one place.
- **Settings** — CLI path, cloud mode, and request timeout, editable from the
  page instead of a file.

Design, testing and security notes: [`docs/explainer.md`](docs/explainer.md).

## Quick start

Requirements: Go 1.22+ and Bun 1.3+, with the `sbx` CLI on `PATH`. Run everything
from the repository root.

```bash
./install.sh     # initial setup: bun install in web/ + go mod download
./build.sh       # build UI into dist/, then the binary into bin/
./start.sh       # background on :8787, opens browser, log .sbx-ui.log
./stop.sh        # graceful SIGTERM, KILL after 5s if needed
```

For the same detached mode without the shell wrapper:

```bash
./bin/sbx-ui -detach   # returns immediately, keeps running
./bin/sbx-ui stop      # graceful stop
```

`-detach` writes `.sbx-ui.pid` and appends to `.sbx-ui.log`, just like
`./start.sh`. Both entry points use those files, so `./bin/sbx-ui stop` also
stops a server started with `./start.sh`.

`./start.sh` builds the binary first if it is missing, and refuses to start a
second copy. Flags are passed through to the server:

```bash
./start.sh -addr 127.0.0.1:9000
```

Once the listener is bound, the server opens `http://127.0.0.1:8787` in your
default browser. Pass `-open=false` to skip that, for example over SSH or when
running it as a background service:

```bash
./start.sh -open=false
```

The server always prints one startup line. Add `--log` to stream a line for
every HTTP request as well:

```bash
./bin/sbx-ui --log
```

`./start.sh` writes stdout and stderr to `.sbx-ui.log`; with `--log` that file
also gets the access log:

```bash
./start.sh --log
tail -f .sbx-ui.log
```

To run it in the foreground instead, or to run the build steps yourself:

```bash
./build.sh && ./bin/sbx-ui -addr 127.0.0.1:8787

(cd web && bun install --frozen-lockfile && bun run build)
go build -trimpath -o bin/sbx-ui .
```

The `sbx` CLI path, cloud mode and request timeout are set in the UI under
Settings. If the scripts lost their executable bit when unpacking, run
`chmod +x install.sh build.sh start.sh stop.sh` once.

## Development

```bash
go run .                  # API + last built UI on :8787, opens the browser
cd web && bun run dev     # Vite+ dev server on :5173, /api proxied to Go
```

Use `go run . -open=false` when you only want the API, or `go run . --log` to
include request logs.

Frontend tooling is Vite+ (`vp`) on Bun. Rebuild with `./build.sh` after changing
`web/src`, since `dist/` is embedded at compile time.

## Checks

```bash
./check.sh      # format, lint, types, 100% coverage gates, build, tests
./security.sh   # govulncheck, gosec, bun audit, gitleaks
```

Both run in CI on every push and pull request. `check.sh` drives the frontend
through `vp check`, `vp test --coverage` and `vp build` before `gofmt`,
`go build`, `go vet` and `go test`; `security.sh` is separate because it
downloads scanners and a vulnerability database. See
[Testing](docs/explainer.md#testing) and
[Security checks](docs/explainer.md#security-checks).

## API

| Method | Path                           | Returns                                |
| ------ | ------------------------------ | -------------------------------------- |
| GET    | `/api/status`                  | CLI version, binary, settings path      |
| GET    | `/api/sandboxes`               | sandboxes and count                     |
| POST   | `/api/sandboxes/{name}/start`  | restarts a stopped sandbox              |
| POST   | `/api/sandboxes/{name}/stop`   | stops it, state preserved               |
| POST   | `/api/sandboxes/{name}/exec`   | opens `sbx exec` in a terminal window   |
| POST   | `/api/sandboxes/{name}/remove` | deletes it with `sbx rm --force`        |
| GET    | `/api/policy`                  | policy rules                            |
| GET    | `/api/activity`                | allowed and blocked connections         |
| GET    | `/api/settings`                | settings and file path                  |
| PUT    | `/api/settings`                | validated, persisted settings           |

A missing CLI is reported as `ok: false` with a `kind` rather than failing the
page. `exec` opens Terminal.app on the host, so it answers `501
terminal-unsupported` outside macOS. Rule mutations are not routed yet.
