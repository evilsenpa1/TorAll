#!/bin/sh
# TorAll OnFailure guard.
#
# systemd triggers this unit on the *first* daemon failure, not only after a
# crash loop. Restarting takes a couple of seconds, so wait, verify that the
# daemon is actually responsive, and only then open the network. This keeps
# fail-closed semantics for a single crash while still preventing a permanent
# lockout if the daemon cannot come back at all.
set -u

PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin
export PATH

check() {
    systemctl is-active --quiet torall && /usr/bin/torall status >/dev/null 2>&1
}

sleep 30
if check; then
    exit 0
fi

sleep 5
if check; then
    exit 0
fi

echo "torall: daemon did not recover after a failure; opening the network"
/usr/bin/torall restore --emergency
