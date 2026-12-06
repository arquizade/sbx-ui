#!/usr/bin/env bash
#
# Install everything needed to build and run sbx-ui.
#
#   ./install.sh
#
# Checks the toolchain, then installs the frontend and Go dependencies.
#
set -euo pipefail

cd "$(dirname "$0")"

fail() {
  echo "✗ $*" >&2
  exit 1
}

warn() {
  echo "! $*" >&2
}

# --- toolchain checks -------------------------------------------------------

command -v go >/dev/null 2>&1 || fail "go not found: https://go.dev/dl/"

go_version="$(go env GOVERSION)" # go1.27.0
go_number="${go_version#go}"
go_major="${go_number%%.*}"
go_rest="${go_number#*.}"
go_minor="${go_rest%%.*}"
if ((go_major < 1 || (go_major == 1 && go_minor < 27))); then
  fail "go 1.27+ required, found $go_version"
fi
echo "✓ go $go_number"

command -v bun >/dev/null 2>&1 || fail "bun not found: https://bun.sh"

bun_version="$(bun --version)" # 1.3.4
bun_major="${bun_version%%.*}"
bun_rest="${bun_version#*.}"
bun_minor="${bun_rest%%.*}"
if ((bun_major < 1 || (bun_major == 1 && bun_minor < 3))); then
  fail "bun 1.3+ required, found $bun_version"
fi
echo "✓ bun $bun_version"

if command -v sbx >/dev/null 2>&1; then
  echo "✓ sbx $(command -v sbx)"
else
  warn "sbx not found on PATH; sbx-ui will report it as unavailable until installed"
fi

if command -v laravel >/dev/null 2>&1; then
  echo "✓ laravel $(command -v laravel)"
else
  warn "laravel CLI not found; use 'npm run dev' instead of 'laravel dev'"
fi

# --- dependencies -----------------------------------------------------------

echo "▸ frontend: bun install"
bun install --frozen-lockfile

echo "▸ go: module download"
go mod download

echo "✓ installed — next: ./build.sh, then ./start.sh"
