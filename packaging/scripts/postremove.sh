#!/bin/sh
# TorAll postrm.
#
# remove keeps the conffile and Tor data so a reinstall can reuse them.
# purge removes TorAll's configuration and data, but never touches shared
# paths such as /etc/resolv.conf or /etc/sysctl.d.

set -u

case "${1:-}" in
    purge)
        rm -rf /etc/torall /etc/tor/torall /var/lib/torall /var/lib/tor/torall /usr/lib/torall
        ;;
esac

if command -v systemctl >/dev/null 2>&1; then
    systemctl daemon-reload >/dev/null 2>&1 || true
    if systemctl is-active --quiet dbus 2>/dev/null; then
        systemctl reload dbus >/dev/null 2>&1 || true
    fi
fi

exit 0
