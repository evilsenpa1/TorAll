#!/bin/sh
# TorAll prerm.
#
# Removing the package must not leave the machine firewalled. On remove or
# purge, stop the daemon first so it cannot reapply rules, delete only
# TorAll's own table, stop the Tor instance and clear the persisted state.
# On upgrade, leave everything running.

set -u

case "${1:-}" in
    remove|purge)
        if command -v systemctl >/dev/null 2>&1; then
            systemctl stop torall >/dev/null 2>&1 || true
            if systemctl is-active --quiet torall 2>/dev/null; then
                echo "torall: daemon is still active; sending SIGKILL" >&2
                systemctl kill --signal=KILL torall >/dev/null 2>&1 || true
            fi
            systemctl stop torall-tor >/dev/null 2>&1 || true
            if systemctl is-active --quiet torall-tor 2>/dev/null; then
                systemctl kill --signal=KILL torall-tor >/dev/null 2>&1 || true
                sleep 1
            fi
        fi

        if command -v nft >/dev/null 2>&1; then
            nft delete table inet torall >/dev/null 2>&1 || true
        fi

        # Do not let a reinstall recover an "on" state that no longer matches
        # the running system.
        rm -f /var/lib/torall/state.json /var/lib/torall/prev.json

        if command -v apparmor_parser >/dev/null 2>&1 && [ -f /etc/apparmor.d/usr.bin.toralld ]; then
            apparmor_parser -R /etc/apparmor.d/usr.bin.toralld >/dev/null 2>&1 || true
        fi
        ;;
esac

exit 0
