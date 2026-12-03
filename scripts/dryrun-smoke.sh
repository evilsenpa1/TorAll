#!/bin/sh
# End-to-end smoke test of the M2 daemon in dry-run mode.
# Uses a real Unix socket and the real CLI, but touches no system state.
set -eu

root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
sock="$tmp/control.sock"
state="$tmp/state"
pid=""

cleanup() {
    if [ -n "$pid" ]; then
        kill "$pid" 2>/dev/null || true
        wait "$pid" 2>/dev/null || true
    fi
    rm -rf "$tmp"
}
trap cleanup EXIT INT TERM

"$root/bin/toralld" --dry-run --socket "$sock" --state-dir "$state" --log-level warn &
pid=$!

i=0
while [ ! -S "$sock" ]; do
    i=$((i + 1))
    if [ "$i" -gt 100 ]; then
        echo "daemon did not create $sock" >&2
        exit 1
    fi
    sleep 0.05
done

echo "--- status before ---"
"$root/bin/torall" status --socket "$sock"

echo "--- on --yes ---"
"$root/bin/torall" on --socket "$sock" --yes

echo "--- status after on ---"
"$root/bin/torall" status --socket "$sock"

echo "--- newnym ---"
"$root/bin/torall" newnym --socket "$sock"

echo "--- off ---"
"$root/bin/torall" off --socket "$sock"

echo "--- status after off ---"
"$root/bin/torall" status --socket "$sock"

echo "dry-run smoke test passed"
