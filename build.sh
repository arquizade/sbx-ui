#!/usr/bin/env bash
#
# Build the embedded frontend and the server binary.
#
#   ./build.sh          # → dist/ and bin/sbx-ui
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

echo "▸ frontend: tsc --noEmit && vp build → dist/"
(cd web && bun run build)

echo "▸ go: build → bin/sbx-ui"
mkdir -p bin
go build -trimpath -o bin/sbx-ui .

echo "✓ built bin/sbx-ui"
