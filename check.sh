#!/usr/bin/env bash
#
# One-command verification for the whole project.
#
# Order matters: the frontend builds public/build, and the Go tests render the
# Inertia root view against it. Every step runs without a pipe so the script
# exits with the status of the command that actually failed.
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

if [ ! -x node_modules/.bin/vp ]; then
  step "frontend: install dependencies (bun install)"
  bun install --frozen-lockfile
fi

step "frontend: format, lint, type-check (vp check)"
bun run check

step "frontend: tests + coverage gate (vp test --coverage)"
bun run test:coverage

step "frontend: production build into public/build (vp build)"
bun run build

# ---- Go --------------------------------------------------------------------

step "go: gofmt"
unformatted="$(gofmt -l main.go sbx settings terminal browser handlers routes bootstrap services middleware tests resources)"
if [ -n "$unformatted" ]; then
  printf '%s\n' "$unformatted" >&2
  die "unformatted files (fix with: gofmt -w main.go sbx settings terminal browser handlers routes bootstrap services middleware tests resources)"
fi
ok "gofmt clean"

step "go: build"
go build ./...

step "go: vet"
go vet ./...

step "go: tests"
# -count=1 defeats the test cache: a green gate should mean the tests ran.
go test -count=1 ./...

# The 100% gate covers the CLI-facing packages that predate the port. The
# framework packages (handlers, routes, middleware) have their own feature
# tests under tests/feature.
step "go: coverage over CLI packages"
profile="$(mktemp)"
trap 'rm -f "$profile"' EXIT
go test -coverpkg=./sbx/...,./settings/...,./terminal/...,./browser/... -count=1 -coverprofile="$profile" \
  ./sbx/... ./settings/... ./terminal/... ./browser/... \
  ./tests/sbx/... ./tests/settings/... ./tests/terminal/... ./tests/browser/...
coverage="$(go tool cover -func="$profile" | tail -1 | awk '{print $3}')"
if [ "$coverage" != "100.0%" ]; then
  die "coverage $coverage over the CLI packages (want 100.0%)"
fi
ok "coverage $coverage over the CLI packages"

printf '\n%s✓ all checks passed in %ss%s\n' "$green" "$((SECONDS - started))" "$reset"
