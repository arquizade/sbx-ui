#!/usr/bin/env bash
#
# Stop the background server started by ./start.sh.
#
#   ./stop.sh
#
set -euo pipefail

cd "$(dirname "$0")"

pid_file=".sbx-ui.pid"

if [ ! -f "$pid_file" ]; then
  echo "not running (no $pid_file)"
  exit 0
fi

pid="$(cat "$pid_file")"
if [ -z "$pid" ] || ! kill -0 "$pid" 2>/dev/null; then
  echo "not running (stale $pid_file)"
  rm -f "$pid_file"
  exit 0
fi

kill -TERM "$pid"

# main() shuts down gracefully on SIGTERM; fall back to KILL if it does not.
for _ in $(seq 1 50); do
  if ! kill -0 "$pid" 2>/dev/null; then
    rm -f "$pid_file"
    echo "stopped pid $pid"
    exit 0
  fi
  sleep 0.1
done

echo "pid $pid did not exit after 5s; sending KILL" >&2
kill -KILL "$pid" 2>/dev/null || true
rm -f "$pid_file"
echo "killed pid $pid"
