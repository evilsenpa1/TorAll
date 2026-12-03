#!/bin/sh
# TorAll emergency restore.
#
# Safe to run at any time: stops the daemon so it cannot reapply rules, removes
# only TorAll's own nftables table, stops the TorAll instance, and clears state.
# It never flushes the global ruleset, never edits /etc/resolv.conf and never
# changes sysctl.
set -u

PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
export PATH

if [ "$(id -u)" -ne 0 ]; then
    echo "Run as root: sudo $0" >&2
    exit 1
fi

echo "[1/4] stopping torall.service (so it cannot reapply rules)"
if systemctl stop torall 2>/dev/null; then
    echo "      stopped"
else
    echo "      not running, or the unit is not installed"
fi

if systemctl is-active --quiet torall 2>/dev/null; then
    echo "[1b/4] daemon is still active; sending SIGKILL"
    systemctl kill --signal=KILL torall 2>/dev/null || true
    sleep 0.5
fi

echo "[2/4] removing nftables table inet torall"
if nft delete table inet torall 2>/dev/null; then
    echo "      removed"
else
    echo "      nothing to remove"
fi

echo "[3/4] stopping torall-tor.service"
if systemctl stop torall-tor 2>/dev/null; then
    echo "      stopped"
else
    echo "      not running, or the unit is not installed"
fi

echo "[4/4] clearing persisted state"
rm -f /var/lib/torall/state.json /var/lib/torall/prev.json 2>/dev/null || true

if [ -e /var/lib/torall/resolv.conf.bak ]; then
    echo "      WARNING: backup exists: /var/lib/torall/resolv.conf.bak"
    echo "      v1 does not touch DNS; see README if DNS is broken"
else
    echo "      no DNS changes were made by TorAll"
fi

echo
echo "Done. Test connectivity with:"
echo "  curl -sS https://ifconfig.me; echo"
echo
echo "If networking is still broken, reboot. Runtime firewall rules do not"
echo "survive a reboot, and TorAll does not enable autostart in v1."
