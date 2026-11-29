#!/usr/bin/env bash
#
# Install everything needed to build and run sbx-ui.
#
#   ./install.sh
#
set -euo pipefail

cd "$(dirname "$0")"

command -v bun >/dev/null 2>&1 || {
  echo "bun not found: https://bun.sh" >&2
  exit 1
}
command -v go >/dev/null 2>&1 || {
  echo "go not found: https://go.dev/dl/" >&2
  exit 1
}

echo "▸ frontend: bun install"
(cd web && bun install --frozen-lockfile)

echo "▸ go: module download"
go mod download

echo "✓ installed"
