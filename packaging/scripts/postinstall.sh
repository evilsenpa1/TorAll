#!/bin/sh
# TorAll postinst.
#
# Creates the directories the daemon expects, refreshes systemd and D-Bus
# policy, and loads the AppArmor profile. It never enables or starts a unit:
# autostart is opt-in (AGENTS.md D25).

set -u

case "${1:-}" in
    configure)
        if getent passwd debian-tor >/dev/null 2>&1; then
            install -d -m 0755 /etc/tor/torall
            install -d -m 0700 -o debian-tor -g debian-tor /var/lib/tor/torall
        else
            echo "torall: warning: user debian-tor is missing; install the tor package" >&2
            install -d -m 0755 /etc/tor/torall
        fi
        install -d -m 0700 /var/lib/torall

        if command -v systemctl >/dev/null 2>&1; then
            systemctl daemon-reload >/dev/null 2>&1 || true
            if systemctl is-active --quiet dbus 2>/dev/null; then
                systemctl reload dbus >/dev/null 2>&1 || true
            fi
        fi

        if command -v apparmor_parser >/dev/null 2>&1 && [ -f /etc/apparmor.d/usr.bin.toralld ]; then
            if ! apparmor_parser -r /etc/apparmor.d/usr.bin.toralld >/dev/null 2>&1; then
                echo "torall: warning: could not load the AppArmor profile" >&2
                echo "torall: run: apparmor_parser -r /etc/apparmor.d/usr.bin.toralld" >&2
            fi
        fi
        ;;
esac

exit 0
