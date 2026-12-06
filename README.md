# sbx-ui

A browser view of Docker Sandboxes.

The `sbx` CLI answers one question at a time. "What is running, what is it allowed
to reach, and why was that connection blocked?" means several commands and reading
their output in sequence. sbx-ui puts those answers on one page: every sandbox and
its state, the policy rules in force, allowed and blocked network activity, and
the settings that drive the CLI.

It is deliberately one process and no database. The server is a
[Laravel for Go](https://laravel.com/go) application: routes, middleware and
handlers wrap the `sbx` CLI and expose a JSON API, and [Inertia](https://inertiajs.com)
renders a React + TypeScript + Tailwind dashboard. Assets are built by Vite into
`public/build` and served by the same binary, so there is nothing else to deploy
and no duplicated configuration: `sbx` stays the source of truth, and the UI is a
view of its state plus a control surface for sandboxes, policy, approvals and
settings.

What it is for:

- **Sandboxes** — every sandbox and its state, without repeated `sbx ls` calls;
  create, start, stop, run, exec, remove, and full details from a row. Create
  streams `sbx create` output into the dialog.
- **Policy** — the rules that decide what sandboxes may reach; add allow or deny
  network rules and check a target against the current policy.
- **Approvals** — pending requests from the local daemon, with inspect and
  allow/dismiss responses.
- **Activity** — allowed and blocked connections in one place.
- **Settings** — CLI path, cloud mode, and request timeout, editable from the
  page instead of a file.

## Layout

The project follows the standard Laravel for Go structure:

```
bootstrap/app.go      application options: routes, middleware, views, services
routes/               web.go (pages) and api.go (/api routes)
handlers/             resource packages: sandboxes, policy, approvals, activity,
                      settings, status, dashboard, api
services/             shared clients built once at startup
middleware/            token authentication
resources/js/         Inertia entry point, pages, views, components and hooks
resources/css/        Tailwind entry point
resources/views/      Inertia root view
sbx/ settings/        CLI core: runner, parsing, policy, settings file
terminal/ browser/    host integration
tests/feature/        HTTP tests against the real application
tests/js/             frontend tests
tests/sbx/ ...        external tests for the CLI packages
public/build/         generated Vite bundle, embedded into the binary
```

## Quick start

Requirements: Go 1.27+ (the framework's minimum) and Bun 1.3+, with the `sbx` CLI
on `PATH`. Run everything from the repository root.

```bash
cp .env.example .env   # optional: the binary also works without a .env
./install.sh           # checks the toolchain, installs Bun and Go dependencies
./build.sh             # UI into public/build, then the binary into bin/
./start.sh             # background on :8787, opens the browser
./stop.sh              # graceful SIGTERM, KILL after 5s if needed
```

`install.sh` is safe to rerun. It verifies Go and Bun versions, warns when the
optional `sbx` or `laravel` CLI is missing, then runs `bun install
--frozen-lockfile` and `go mod download`. This is a Laravel for Go application,
so there is no PHP toolchain to check.

On startup, the server generates an API token, prints it, and opens
`http://127.0.0.1:8787/?token=...` in your default browser. The token is
exchanged for an HttpOnly, SameSite cookie, so the page's API calls authenticate
automatically.

Flags are passed through to the server:

```bash
./start.sh --addr 127.0.0.1:9000
./start.sh --token my-local-token
```

Pass `--open=false` to skip opening a browser, for example over SSH or when
running it as a background service. The token is printed to `.sbx-ui.log`; open
the URL shown there with `?token=...` once:

```bash
./start.sh --open=false
grep 'auth token' .sbx-ui.log
```

`start.sh` refuses to start a second copy, builds the binary first if it is
missing, and writes `.sbx-ui.pid` and `.sbx-ui.log`. The server prints a startup
line and the auth token, and the framework logs each request with its status and
duration:

```bash
tail -f .sbx-ui.log
```

Settings are environment-driven (`SERVER_HOST`, `SERVER_PORT`, `SBX_UI_TOKEN`,
`SBX_UI_CONFIG_DIR`). APP_KEY is generated once and kept in the settings
directory, so the binary also runs without a project `.env`. The `sbx` CLI path,
cloud mode and request timeout are set in the UI under Settings.

## Running the built binary

`start.sh` is a convenience wrapper around the binary's own detached mode:

```bash
./bin/sbx-ui --detach   # returns immediately, prints the token URL
./bin/sbx-ui stop      # graceful stop
```

`--detach` writes the same `.sbx-ui.pid` and `.sbx-ui.log` files, so
`./bin/sbx-ui stop` also stops a server started with `./start.sh` and vice
versa. To run in the foreground instead:

```bash
./bin/sbx-ui --addr 127.0.0.1:8787
```

Useful flags: `--addr` to change the listen address, `--token` to pin a token,
`--open=false` to skip the browser (the token is then printed to the log), and
`--detach` together with the `stop` command for background operation.

## Development

```bash
./install.sh              # once: toolchain check + dependencies
laravel dev               # Go server (Air reload) + Vite, opens :8787
```

`laravel dev` starts both processes and prints an `open:` URL. Open it once:

```
http://127.0.0.1:8787/?token=dev
```

`dev:server` pins the dev token to `dev` unless `SBX_UI_TOKEN` is already set, so
Air rebuilds do not invalidate the cookie. Air rebuilds and restarts the server
on `.go`, `.env` and `resources/views/` changes; Vite hot-reloads `resources/js`.
If `:5173` is taken, Vite picks the next free port and the Go server follows the
hot file, so no configuration is needed. `npm run dev` runs the same two
processes when the Laravel CLI is unavailable.

To run the pieces separately:

```bash
go run . --open=false     # API + last built UI on :8787
bun run dev:vite          # frontend dev server only
```

Framework commands are available too, for example `go run . route:list` and
`go run . list`. Frontend tooling is Vite+ (`vp`) on Bun; `./build.sh` (or
`bun run build`) type checks and rebuilds `public/build`, which the server reads
when no Vite hot file is present.

## Checks

```bash
./check.sh      # format, lint, types, 100% coverage gates, build, tests
./security.sh   # govulncheck, gosec, bun audit, gitleaks
```

Both run in CI on every push and pull request. `check.sh` drives the frontend
through `vp check`, `vp test --coverage` and `vp build` before `gofmt`,
`go build`, `go vet` and `go test`; the feature tests in `tests/feature` build
the real application, and the 100% coverage gate covers the CLI packages
(`sbx/`, `settings/`, `terminal/`, `browser/`). `security.sh` is separate because
it downloads scanners and a vulnerability database. See
[Testing](docs/explainer.md#testing) and
[Security checks](docs/explainer.md#security-checks).

## API

Routes are defined in `routes/web.go` and `routes/api.go`, with handlers under
`handlers/`. Every `/api/` request requires the token cookie or a `Bearer` token,
and cross-origin requests are rejected. A missing CLI is reported as `ok: false`
with a `kind` rather than failing the page; `exec` and `run` open Terminal.app on
the host, so they answer `501 terminal-unsupported` outside macOS.
