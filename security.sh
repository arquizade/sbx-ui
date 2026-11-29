#!/usr/bin/env bash
#
# Security checks, kept separate from ./check.sh because these download a
# vulnerability database and a scanner toolchain (network access), while the
# regular gate is expected to run offline and fast.
#
#   ./security.sh
#
set -euo pipefail

cd "$(dirname "$0")"
export PATH="$(go env GOPATH)/bin:$PATH"

# Pinned so CI and laptops report the same findings. Both scanner modules
# require Go 1.26; with GOTOOLCHAIN=auto (the default) `go install` fetches it
# when the local toolchain is older.
GOVULNCHECK_VERSION="v1.10.0"
GOSEC_VERSION="v2.30.0"
GITLEAKS_VERSION="v8.30.1"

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

command -v go >/dev/null 2>&1 || die "go not found"
command -v bun >/dev/null 2>&1 || die "bun not found (https://bun.sh)"

# ---- Go --------------------------------------------------------------------

step "install scanners (govulncheck ${GOVULNCHECK_VERSION}, gosec ${GOSEC_VERSION}, gitleaks ${GITLEAKS_VERSION})"
command -v govulncheck >/dev/null 2>&1 || go install "golang.org/x/vuln/cmd/govulncheck@${GOVULNCHECK_VERSION}"
command -v gosec >/dev/null 2>&1 || go install "github.com/securego/gosec/v2/cmd/gosec@${GOSEC_VERSION}"
# gitleaks' go.mod still declares the pre-rename module path, so this is the
# target even though releases live under github.com/gitleaks.
command -v gitleaks >/dev/null 2>&1 || go install "github.com/zricethezav/gitleaks/v8@${GITLEAKS_VERSION}"
ok "govulncheck, gosec and gitleaks available"

step "go: known vulnerabilities in dependencies (govulncheck)"
# Reachability-aware: only reports vulnerabilities in code paths this module
# actually calls, so it does not flag unused transitive packages.
govulncheck ./...

step "go: static security analysis (gosec, all supported GOOS)"
# A host-only scan never loads another platform's build-tagged files: macOS
# does not see browser_linux.go, and Linux does not see browser_darwin.go. Scan
# every supported GOOS so a platform-specific finding cannot hide until CI.
#
# dist/ is gitignored, so a fresh checkout has nothing for `//go:embed all:dist`
# to match. A temporary placeholder keeps package loading clean; it is removed
# on exit and is not needed for static analysis.
created_dist_dir=0
created_placeholder=0
if [ ! -d dist ]; then
  mkdir -p dist
  created_dist_dir=1
fi
if [ -z "$(find dist -type f -print -quit)" ]; then
  : > dist/.security-placeholder
  created_placeholder=1
fi
cleanup_dist() {
  if [ "$created_placeholder" = 1 ]; then rm -f dist/.security-placeholder; fi
  if [ "$created_dist_dir" = 1 ]; then rmdir dist 2>/dev/null || true; fi
}
trap cleanup_dist EXIT
for target in darwin linux windows; do
  printf '  %s\n' "$target"
  GOOS="$target" gosec -quiet ./...
done
cleanup_dist
trap - EXIT
ok "gosec clean for darwin, linux and windows"

# ---- frontend --------------------------------------------------------------

step "frontend: dependency advisories (bun audit)"
(cd web && bun audit)
ok "no advisories"

# ---- repository -------------------------------------------------------------

step "repo: secret scan (gitleaks)"
# A scanner that never fires looks exactly like a clean repository, so prove it
# still works before trusting the result: plant a token and require gitleaks to
# flag it, then plant the same token under node_modules/ and require silence.
# The token is assembled from fragments so this script does not itself match.
probe_dir="$(mktemp -d)"
plant="ghp_""16C7e42F292c6912E7710c838347Ae178B4a"
printf 'token = %s\n' "$plant" > "$probe_dir/creds.env"
if out="$(gitleaks dir "$probe_dir" --config .gitleaks.toml --no-banner --redact --exit-code 1 2>&1)"; then
  rm -rf "$probe_dir"
  die "gitleaks self-test: planted token was not detected"
fi
case "$out" in
  *"leaks found"*) ;;
  *)
    rm -rf "$probe_dir"
    die "gitleaks self-test could not run: $out"
    ;;
esac

rm -f "$probe_dir/creds.env"
mkdir -p "$probe_dir/node_modules/pkg"
printf 'token = %s\n' "$plant" > "$probe_dir/node_modules/pkg/x.env"
if ! gitleaks dir "$probe_dir" --config .gitleaks.toml --no-banner --redact --exit-code 1 >/dev/null 2>&1; then
  rm -rf "$probe_dir"
  die "gitleaks self-test: vendored path was not allowlisted"
fi
rm -rf "$probe_dir"
ok "detects a planted token; vendored paths stay quiet"

# dir mode, not git mode: this checkout may have no history and CI clones are
# shallow, so scanning the tree that exists is the honest check. --redact keeps
# a found secret out of CI logs.
gitleaks dir . --config .gitleaks.toml --no-banner --redact --exit-code 1
ok "no secrets in the working tree"

printf '\n%s✓ security checks passed%s\n' "$green" "$reset"
