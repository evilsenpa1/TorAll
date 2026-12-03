#!/bin/sh
# Install a development build on a TEST VM. Do not run on a working machine.
set -eu

if [ "$(id -u)" -ne 0 ]; then
    echo "Run as root: sudo $0" >&2
    exit 1
fi

src="$(cd "$(dirname "$0")/.." && pwd)"

if ! getent passwd debian-tor >/dev/null 2>&1; then
    echo "The tor package is not installed (debian-tor user missing)." >&2
    exit 1
fi

if [ ! -x "$src/bin/torall" ] || [ ! -x "$src/bin/toralld" ]; then
    echo "Build first: make build" >&2
    exit 1
fi

install -d -m 0755 /etc/torall /etc/tor/torall
install -d -m 0700 -o debian-tor -g debian-tor /var/lib/tor/torall
install -d -m 0755 /usr/share/doc/torall /usr/lib/torall
install -d -m 0755 /etc/dbus-1/system.d /usr/share/polkit-1/actions
install -m 0755 "$src/packaging/on-failure.sh" /usr/lib/torall/on-failure.sh

install -m 0755 "$src/bin/torall" /usr/bin/torall
install -m 0755 "$src/bin/toralld" /usr/bin/toralld
install -m 0644 "$src/README.md" /usr/share/doc/torall/README.md

if [ ! -e /etc/torall/config.json ]; then
    install -m 0644 "$src/packaging/config.json" /etc/torall/config.json
fi

install -m 0644 "$src/packaging/systemd/torall.service" /etc/systemd/system/torall.service
install -m 0644 "$src/packaging/systemd/torall-tor.service" /etc/systemd/system/torall-tor.service
install -m 0644 "$src/packaging/systemd/torall-restore.service" /etc/systemd/system/torall-restore.service
install -m 0755 "$src/scripts/emergency-restore.sh" /usr/share/doc/torall/emergency-restore.sh

install -m 0644 "$src/packaging/dbus/org.torall.conf" /etc/dbus-1/system.d/org.torall.conf
install -m 0644 "$src/packaging/polkit/org.torall.policy" /usr/share/polkit-1/actions/org.torall.policy

systemctl daemon-reload
if systemctl is-active --quiet dbus; then
    systemctl reload dbus 2>/dev/null || true
fi

cat <<'EOF'
Installed.

Next steps (on a test VM only):
  sudo systemctl restart torall
  sudo torall doctor
  torall status          # now works without sudo for the active user
  torall on

Uninstall / rollback:
  sudo systemctl stop torall torall-tor
  sudo nft delete table inet torall
  sudo rm -f /etc/systemd/system/torall*.service
  sudo rm -f /usr/bin/torall /usr/bin/toralld
  sudo rm -f /etc/dbus-1/system.d/org.torall.conf
  sudo rm -f /usr/share/polkit-1/actions/org.torall.policy
  sudo rm -rf /etc/torall /etc/tor/torall /var/lib/tor/torall /var/lib/torall /usr/lib/torall
  sudo systemctl daemon-reload
  sudo systemctl reload dbus 2>/dev/null || true
EOF
