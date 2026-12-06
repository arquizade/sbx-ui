#!/usr/bin/env bash
#
# Start sbx-ui in the background.
#
#   ./start.sh                     # http://127.0.0.1:8787
#   ./start.sh --addr 127.0.0.1:9000
#
# Writes .sbx-ui.pid and appends the server log to .sbx-ui.log.
#
set -euo pipefail

cd "$(dirname "$0")"

bin="bin/sbx-ui"
pid_file=".sbx-ui.pid"
log_file=".sbx-ui.log"

# Only used for the banner at the end; the binary owns the real default, so read
# --addr just to print the URL that was actually requested.
addr="127.0.0.1:8787"
args=("$@")
for ((i = 0; i < ${#args[@]}; i++)); do
  case "${args[i]}" in
    -addr|--addr) addr="${args[i+1]:-}" ;;
    -addr=*|--addr=*) addr="${args[i]#*=}" ;;
  esac
done

if [ -f "$pid_file" ]; then
  pid="$(cat "$pid_file")"
  if [ -n "$pid" ] && kill -0 "$pid" 2>/dev/null; then
    echo "already running (pid $pid)"
    exit 0
  fi
  rm -f "$pid_file"
fi

[ -x "$bin" ] || ./build.sh

# The binary's detached path creates the log and pid as 0600. Match that here;
# nohup's redirection would otherwise use the caller's umask.
umask 077
rm -f "$log_file"
nohup "$bin" "$@" >"$log_file" 2>&1 &
pid=$!
echo "$pid" >"$pid_file"

# A bad --addr or a missing embedded UI kills the process immediately; report it
# here instead of leaving a pid file pointing at nothing.
sleep 1
if ! kill -0 "$pid" 2>/dev/null; then
  echo "failed to start; last lines of $log_file:" >&2
  tail -n 20 "$log_file" >&2 || true
  rm -f "$pid_file"
  exit 1
fi

echo "started pid $pid → http://$addr"
echo "log: $log_file"
