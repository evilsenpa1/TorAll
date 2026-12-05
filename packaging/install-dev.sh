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
install -d -m 0755 /usr/share/doc/torall /usr/lib/torall /usr/share/man/man1
install -d -m 0755 /etc/dbus-1/system.d /usr/share/dbus-1/system-services /usr/share/polkit-1/actions /etc/apparmor.d
install -m 0755 "$src/packaging/on-failure.sh" /usr/lib/torall/on-failure.sh

install -m 0755 "$src/bin/torall" /usr/bin/torall
install -m 0755 "$src/bin/toralld" /usr/bin/toralld
install -m 0644 "$src/README.md" /usr/share/doc/torall/README.md
install -m 0644 "$src/README.en.md" /usr/share/doc/torall/README.en.md
install -m 0644 "$src/README.zh-CN.md" /usr/share/doc/torall/README.zh-CN.md
install -m 0644 "$src/LICENSE" /usr/share/doc/torall/LICENSE
install -m 0644 "$src/packaging/copyright" /usr/share/doc/torall/copyright
install -m 0644 "$src/packaging/man/torall.1" /usr/share/man/man1/torall.1

if [ ! -e /etc/torall/config.json ]; then
    install -m 0644 "$src/packaging/config.json" /etc/torall/config.json
fi

install -m 0644 "$src/packaging/systemd/torall.service" /etc/systemd/system/torall.service
install -m 0644 "$src/packaging/systemd/torall-tor.service" /etc/systemd/system/torall-tor.service
install -m 0644 "$src/packaging/systemd/torall-restore.service" /etc/systemd/system/torall-restore.service
install -m 0755 "$src/scripts/emergency-restore.sh" /usr/share/doc/torall/emergency-restore.sh

install -m 0644 "$src/packaging/dbus/org.torall.conf" /etc/dbus-1/system.d/org.torall.conf
install -m 0644 "$src/packaging/dbus/org.torall.Control1.service" /usr/share/dbus-1/system-services/org.torall.Control1.service
install -m 0644 "$src/packaging/polkit/org.torall.policy" /usr/share/polkit-1/actions/org.torall.policy
install -m 0644 "$src/packaging/apparmor/usr.bin.toralld" /etc/apparmor.d/usr.bin.toralld

if command -v apparmor_parser >/dev/null 2>&1; then
    apparmor_parser -r /etc/apparmor.d/usr.bin.toralld || \
        echo "warning: could not load the AppArmor profile" >&2
fi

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
  sudo rm -f /usr/share/dbus-1/system-services/org.torall.Control1.service
  sudo rm -f /usr/share/polkit-1/actions/org.torall.policy
  sudo rm -f /usr/share/man/man1/torall.1
  sudo apparmor_parser -R /etc/apparmor.d/usr.bin.toralld 2>/dev/null || true
  sudo rm -f /etc/apparmor.d/usr.bin.toralld
  sudo rm -rf /etc/torall /etc/tor/torall /var/lib/tor/torall /var/lib/torall /usr/lib/torall
  sudo systemctl daemon-reload
  sudo systemctl reload dbus 2>/dev/null || true
EOF
