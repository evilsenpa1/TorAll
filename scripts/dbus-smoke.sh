#!/bin/sh
# End-to-end D-Bus smoke test in dry-run mode.
# Uses a private session bus, a real D-Bus service and the real CLI.
set -eu

root="$(cd "$(dirname "$0")/.." && pwd)"

exec dbus-run-session -- env TORALL_ROOT="$root" sh -c '
set -eu
tmp="$(mktemp -d)"
pid=""
cleanup() {
    if [ -n "$pid" ]; then
        kill "$pid" 2>/dev/null || true
        wait "$pid" 2>/dev/null || true
    fi
    rm -rf "$tmp"
}
trap cleanup EXIT INT TERM

"$TORALL_ROOT/bin/toralld" --dry-run --dbus=session \
    --socket "$tmp/control.sock" --state-dir "$tmp/state" \
    --log-level warn &
pid=$!

i=0
until "$TORALL_ROOT/bin/torall" status --dbus=session >/dev/null 2>&1; do
    i=$((i + 1))
    if [ "$i" -gt 100 ]; then
        echo "D-Bus service did not become ready" >&2
        exit 1
    fi
    sleep 0.05
done

echo "--- status before ---"
"$TORALL_ROOT/bin/torall" status --dbus=session

echo "--- on --yes ---"
"$TORALL_ROOT/bin/torall" on --dbus=session --yes

echo "--- newnym ---"
"$TORALL_ROOT/bin/torall" newnym --dbus=session

echo "--- status after on ---"
"$TORALL_ROOT/bin/torall" status --dbus=session

echo "--- off ---"
"$TORALL_ROOT/bin/torall" off --dbus=session

echo "--- status after off ---"
"$TORALL_ROOT/bin/torall" status --dbus=session

echo "dbus smoke test passed"
'
