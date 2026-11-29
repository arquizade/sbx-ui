#!/usr/bin/env bash
#
# One-command verification for the whole project.
#
# Order matters: the frontend builds dist/, and Go embeds it, so the asset build
# has to happen before any go command. Every step runs without a pipe so the
# script exits with the status of the command that actually failed.
#
#   ./check.sh
#
set -euo pipefail

cd "$(dirname "$0")"

if [ -t 1 ]; then
  bold=$'\033[1m'
  red=$'\033[31m'
  green=$'\033[32m'
  reset=$'\033[0m'
else
  bold=""
  red=""
  green=""
  reset=""
fi

step() { printf '\n%s▸ %s%s\n' "$bold" "$1" "$reset"; }
ok() { printf '%s  ✓ %s%s\n' "$green" "$1" "$reset"; }
die() {
  printf '%s  ✗ %s%s\n' "$red" "$1" "$reset" >&2
  exit 1
}

started=$SECONDS

command -v bun >/dev/null 2>&1 || die "bun not found (https://bun.sh)"
command -v go >/dev/null 2>&1 || die "go not found"

# ---- frontend --------------------------------------------------------------

if [ ! -x web/node_modules/.bin/vp ]; then
  step "frontend: install dependencies (bun install)"
  (cd web && bun install --frozen-lockfile)
fi

step "frontend: format, lint, type-check (vp check)"
(cd web && bun run check)

step "frontend: tests + coverage gate (vp test --coverage)"
(cd web && bun run test:coverage)

step "frontend: production build into dist/ (vp build)"
(cd web && bun run build)

# ---- Go --------------------------------------------------------------------

step "go: gofmt"
unformatted="$(gofmt -l main.go internal)"
if [ -n "$unformatted" ]; then
  printf '%s\n' "$unformatted" >&2
  die "unformatted files (fix with: gofmt -w main.go internal)"
fi
ok "gofmt clean"

step "go: build"
go build ./...

step "go: vet"
go vet ./...

step "go: tests"
# -count=1 defeats the test cache: a green gate should mean the tests ran.
# -coverpkg aggregates the external tests in internal/tests over the real
# packages; without it each test binary would only report its own (empty) package.
profile="$(mktemp)"
trap 'rm -f "$profile"' EXIT
# Run every internal package so the white-box tests next to settings and web
# are included, not just the external tests under internal/tests.
go test -coverpkg=./internal/... -count=1 -coverprofile="$profile" ./internal/...
coverage="$(go tool cover -func="$profile" | tail -1 | awk '{print $3}')"
if [ "$coverage" != "100.0%" ]; then
  die "coverage $coverage over ./internal/... (want 100.0%)"
fi
ok "coverage $coverage over ./internal/..."

printf '\n%s✓ all checks passed in %ss%s\n' "$green" "$((SECONDS - started))" "$reset"
