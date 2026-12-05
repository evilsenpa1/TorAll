# TorAll

[Русский](README.md) | **English** | [中文](README.zh-CN.md)

One switch: turn transparent Tor on or off for all traffic on Ubuntu/Kubuntu.
No consoles, torrc, or nftables for the end user.

**Current status: M3/M4 are complete, M5 is in progress.** Transparent Tor, CLI,
and a privileged daemon: `on`, `off`, `status`, `confirm`, `newnym`, `check`,
`logs`, emergency `restore`; `--json`, a man page, and CI. Control is via the
system D-Bus + polkit without sudo; the root socket remains a fallback. The
`.deb` (M4, amd64) has been tested in a systemd container on Ubuntu 26.04. The
Wails v3 GUI is built into a separate `.deb`: tray, window, check, settings, and
protection against accidental activation. The GUI and tray have been tested on
a working KDE desktop (Ubuntu 26.04 + kubuntu-desktop, Plasma 6.6.7, X11);
opt-in autostart has been tested in a systemd container. On GNOME the GUI
deliberately runs window-only, without a tray (see "GNOME" below). Remaining:
stock Kubuntu/Plasma Wayland and HiDPI, system notifications, Tor Browser mode,
and arm64.

Applying changes modifies real nftables rules. Before turning it on, read the
"Rollback" section.

---

## ⚠️ If networking breaks — rollback

### 1. Standard rollback

```bash
sudo torall restore
```

It does four things:

1. stops `torall.service` so the daemon does not put the rules back;
2. removes the `inet torall` table;
3. stops `torall-tor.service`;
4. clears `/var/lib/torall/state.json` and `prev.json`.

### 2. If the binary is missing or broken

```bash
sudo systemctl stop torall
sudo nft delete table inet torall
sudo systemctl stop torall-tor
```

### 3. Script

```bash
sudo ./scripts/emergency-restore.sh
# or, after install-dev.sh:
sudo /usr/share/doc/torall/emergency-restore.sh
```

### 4. If the graphics stack is not working

`Ctrl+Alt+F3`, log in, and run the commands from item 2. To return:
`Ctrl+Alt+F2` (or F1/F7).

### 5. Reboot

```bash
sudo reboot
```

nftables rules live only in the kernel and do not survive a reboot. By default,
`torall-tor` and `torall` are not enabled at boot. The application does not
modify `/etc/resolv.conf` or sysctl.

After a reboot, networking is direct. If you start the daemon manually, it will
see a new `boot_id`, reset the old state to `off`, and will **not** block
networking.

If the user has enabled the separate "Autostart at boot" switch, the system
starts differently: `torall.service` starts before `network-online.target`,
applies the firewall, brings up Tor, runs the checks, and only then transitions
to `ON`. Other applications are already blocked during this time. If Tor or the
checks fail, the shield rolls back and networking opens.

### 6. Full removal of a dev install

```bash
sudo torall restore
sudo systemctl disable --now torall torall-tor 2>/dev/null || true
sudo rm -f /etc/systemd/system/torall*.service
sudo rm -f /usr/bin/torall /usr/bin/toralld
sudo rm -f /etc/dbus-1/system.d/org.torall.conf
sudo rm -f /usr/share/dbus-1/system-services/org.torall.Control1.service
sudo rm -f /usr/share/polkit-1/actions/org.torall.policy
sudo rm -f /usr/share/man/man1/torall.1
sudo apparmor_parser -R /etc/apparmor.d/usr.bin.toralld 2>/dev/null || true
sudo rm -f /etc/apparmor.d/usr.bin.toralld
sudo rm -rf /etc/torall /etc/tor/torall /var/lib/tor/torall /var/lib/torall
sudo rm -rf /usr/lib/torall /usr/share/doc/torall
sudo systemctl daemon-reload
sudo systemctl reload dbus 2>/dev/null || true
```

### What the application changes on disk

| Path | What it is | Does it affect networking? |
|------|------------|----------------------------|
| `/etc/tor/torall/torrc` | Tor config | no, as long as the unit is not running |
| `/var/lib/tor/torall/` | Tor DataDirectory | no |
| `/etc/torall/config.json` | settings | no |
| `/var/lib/torall/state.json`, `prev.json` | daemon state | no |
| `torall-tor.service` | Tor unit | started only by the daemon |
| `torall.service` | daemon unit | not enabled by default; opt-in autostart |
| `/var/lib/torall/autostart` | opt-in autostart marker | no |
| `/etc/systemd/system/multi-user.target.wants/torall.service` | enable symlink, only if autostart is enabled | no |
| `/usr/lib/torall/on-failure.sh` | OnFailure guard | no |
| `/etc/dbus-1/system.d/org.torall.conf` | D-Bus policy | no |
| `/usr/share/dbus-1/system-services/org.torall.Control1.service` | on-demand daemon start | no |
| `/usr/share/polkit-1/actions/org.torall.policy` | polkit action | no |
| `/etc/apparmor.d/usr.bin.toralld` | daemon AppArmor profile | no |
| the `inet torall` table | nftables rules in the kernel | yes, removed with one command |

In v1 the following are **not touched**: `/etc/tor/torrc`, `/etc/resolv.conf`,
`/etc/systemd/resolved.conf`, `/etc/sysctl.d/*`. systemd autostart is not
changed by default; only an explicit opt-in switch in the GUI.

---

## How it works

```
torall (CLI) ── D-Bus + polkit (regular user) ──┐
              └─ Unix socket 0600, uid 0 (root) ────────┤
                                                       ▼
                                              toralld (root, systemd)
                                              │
                          ┌───────────────────┼───────────────────┐
                          ▼                   ▼                   ▼
                  torall-tor.service    nftables inet torall   checks
                  (debian-tor)          (redirect + drop)      (exit IP,
                          │                                     DNS, IPv6)
                          ▼
                  ControlPort 127.0.0.1:9051
```

### Turn-on sequence

1. Prepare `/etc/tor/torall` and `/var/lib/tor/torall` (owner `debian-tor`).
2. Generate the torrc and verify it with `tor --verify-config` as `debian-tor`.
3. Generate nftables with the **real** UID of `debian-tor` and apply it. From
   that second on, traffic is blocked — fail-closed.
4. Start `torall-tor.service` and wait for 100% bootstrap.
5. Check the exit IP via `check.torproject.org`, DNS, and IPv6. If the check is
   unavailable, the turn-on rolls back: "we could not confirm it" is better
   than "we hope it works".
6. Transition to `PENDING_CONFIRM`. The user confirms within 60 seconds,
   otherwise an automatic rollback occurs.
7. Only after confirmation — `ON`.

If any step fails, the daemon stops Tor and removes the rules. Networking
returns. If Tor dies after turn-on, the rules remain, traffic is blocked, and
the state is `DEGRADED`.

The `protected` field in the status means "no direct leaks": the rules table is
loaded. It does not mean that Tor is reachable — for that, look at
`tor active`. During `PENDING_CONFIRM`, protection is already in effect, but it
still needs to be confirmed.

### Self-lockout protection

- `torall on` refuses to run when an SSH session is visible without
  `--allow-remote`.
- A 60-second confirmation: if you do not confirm, it rolls back.
- If the daemon crashes, systemd first tries to restart it. The
  `torall-restore.service` guard waits 30–35 seconds and checks that the daemon
  is actually responding. If it came up, protection stays. If not, it removes
  the rules so as not to leave the user without networking. This is a
  deliberate trade-off: a single crash does not open traffic, a prolonged
  crash-loop does.
- `torall restore` does not depend on the daemon or on a valid config; if the
  daemon did not stop cleanly, restore sends it SIGKILL.

---

## Commands

```bash
# Show what will be done. Applies nothing.
torall plan
torall plan --out /tmp/torall-plan
torall plan --json

# Check the environment (no root required)
torall doctor
torall doctor --json

# Enable. On an active desktop, without sudo, via D-Bus/polkit.
torall on
torall on --yes          # no interactive confirmation
torall on --json --yes   # machine-readable output, no prompts
torall on --allow-remote # deliberately, over SSH (usually needs sudo)

# Status
torall status
torall status --json

# Confirm that we keep it on
torall confirm
torall confirm --json

# Ask Tor to build new circuits for new connections
torall newnym
torall newnym --json

# Diagnostics: exit IP, DNS, IPv6, HTTP timings
torall check
torall check --json
torall logs -n 50
torall logs --json

# Disable
torall off
torall off --json

# Emergency teardown (root required)
sudo torall restore
sudo torall restore --dry-run --json
```

`on` returns immediately after the operation starts and prints the final
status. In an interactive terminal it asks `Keep it? [y/N]`. With `--json` the
question is not asked: without `--yes` the command returns the `pending_confirm`
status, and the decision is made with a separate `torall confirm`.

In `--json` mode, only a single JSON document is written to stdout; service
messages and errors go to stderr. This is convenient for scripts and the
future GUI.

The installed man page: `man torall`.

On an active local desktop, polkit permits control without a password
(`allow_active=yes`). Over SSH the session is inactive, so the D-Bus call will
be rejected; use the local console or `sudo torall on --allow-remote`. Root can
always use the Unix socket: `sudo torall ...`.

The transport can be selected explicitly:

```bash
torall status --dbus=system   # system bus + polkit
sudo torall status --dbus=none   # root socket only (needs root)
torall status --socket /tmp/torall.sock --dbus=none  # dry-run
```

### Circuit renewal

`torall newnym` sends Tor the `SIGNAL NEWNYM` signal:

- new connections will use new circuits;
- tabs/connections that are already open stay on the old circuits until they
  are closed or the page is reloaded;
- the exit may remain the same — Tor does not guarantee a different exit node;
- Tor itself rate-limits the signal, so TorAll enforces a 10-second cooldown.

This is a manual operation. Automatic IP rotation every few seconds is harmful:
it breaks downloads and logins, does not guarantee a new exit, increases load,
and does not create a new "identity" — cookies and the fingerprint stay the
same.

---

## Installing from .deb (M4)

The package is built with nfpm. Currently only `amd64` is supported:

```bash
# once: install nfpm
go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.49.0
export PATH="$(go env GOPATH)/bin:$PATH"

make package
make package-gui      # after make gui-build, if you need the GUI
ls dist/*.deb
sudo apt install ./dist/torall_0.2.0~dev0-1_amd64.deb \
                  ./dist/torall-gui_0.2.0~dev0-1_amd64.deb
```

`make package-all` builds the GUI binary and both `.deb` files with a single
command (the GTK4/WebKitGTK dev packages are required).

The default version is `0.2.0~dev0-1`. For a release build:
`make package VERSION=0.2.0-1`.

`apt install` pulls in the dependencies itself: `tor`, `nftables`, `polkitd`,
`dbus`, `systemd`, `ca-certificates`, `apparmor`.

The package installs:

- `/usr/bin/torall`, `/usr/bin/toralld`
- `/usr/lib/systemd/system/torall*.service`
- `/etc/torall/config.json` (conffile)
- `/etc/dbus-1/system.d/org.torall.conf`
- `/usr/share/dbus-1/system-services/org.torall.Control1.service`
- `/usr/share/polkit-1/actions/org.torall.policy`
- `/usr/lib/torall/on-failure.sh`
- `/etc/apparmor.d/usr.bin.toralld`
- `/usr/share/man/man1/torall.1`
- `/usr/share/doc/torall/README.md`, `LICENSE`, `copyright`,
  `emergency-restore.sh`

`torall-gui` additionally installs:

- `/usr/bin/torall-gui`
- `/usr/share/applications/torall-gui.desktop`
- `/usr/share/icons/hicolor/scalable/apps/torall.svg`
- `/usr/share/man/man1/torall-gui.1`

The package does **not** enable the service at boot. The daemon starts on the
first request via D-Bus activation, so a manual `systemctl start` is not
required:

```bash
torall doctor
torall status        # the first request starts toralld
torall-gui           # or from the application menu
torall on
```

If you want to start the daemon in advance:

```bash
sudo systemctl start torall
```

By default there is no autostart at boot: after a reboot the daemon does not run
until the GUI/CLI asks for it. It can be enabled with a separate "Autostart at
boot" switch; it is off by default.

Removal:

- `sudo apt remove torall-gui` — GUI only, the settings in
  `~/.config/torall/gui.json` remain.
- `sudo apt remove torall` — stops the units, removes the `inet torall` table,
  clears state; the conffile and Tor data remain.
- `sudo apt purge torall-gui torall` — additionally removes `/etc/torall`,
  `/etc/tor/torall`, `/var/lib/torall`, `/var/lib/tor/torall`.

If after installation `torall on` fails because of AppArmor, temporarily disable
the profile and report the bug:

```bash
sudo apparmor_parser -R /etc/apparmor.d/usr.bin.toralld
```

### arm64

The package is currently built for `amd64` only. `arm64` has not been built or
tested: a person with an ARM machine or ARM VM is needed. `make package
ARCH=arm64` on an amd64 host deliberately refuses to build, so that it does not
package foreign binaries. After testing on ARM we will add full support and run
the same checklist.

### GitHub Releases and CI

On every push, CI builds the `.deb` and puts it in an artifact (not in Releases)
together with `SHA256SUMS`. A GitHub Release is created only for a `v*` tag, for
example `v0.2.0-1`. This way a `git push` to `main` does not spam releases.

## Installing from source (dev)

```bash
make build
sudo systemctl stop torall 2>/dev/null || true
sudo ./packaging/install-dev.sh
sudo systemctl start torall
torall doctor
torall status        # no sudo for the active user
torall on
```

`install-dev.sh` installs:

- `/usr/bin/torall`, `/usr/bin/toralld`
- `/etc/systemd/system/torall*.service`
- `/etc/torall/config.json` (if the file does not exist yet)
- `/etc/tor/torall/`
- `/etc/dbus-1/system.d/org.torall.conf`
- `/usr/share/dbus-1/system-services/org.torall.Control1.service`
- `/usr/share/polkit-1/actions/org.torall.policy`
- `/usr/lib/torall/on-failure.sh`
- `/etc/apparmor.d/usr.bin.toralld`
- `/usr/share/man/man1/torall.1`

It does **not** start or enable the services. You do that. The script reloads
the D-Bus policy if `dbus` is active and loads the AppArmor profile.

## GUI (M5)

The GUI is a separate unprivileged process built on Wails v3.1.0. It
communicates with the daemon only over the system D-Bus.

Installing from `.deb`:

```bash
sudo apt install ./torall_0.2.0~dev0-1_amd64.deb ./torall-gui_0.2.0~dev0-1_amd64.deb
torall-gui
```

`torall-gui` depends on `torall`, `libgtk-4-1`, and `libwebkitgtk-6.0-4`. The
application appears in the KDE menu as `TorAll`.

Building:

```bash
sudo apt install build-essential pkg-config libgtk-4-dev libwebkitgtk-6.0-dev
make gui-build
make gui-run
# or build both .debs at once:
make package-all
```

What is already there:

- tray: status, enable/disable, open, check, quit;
- window: a large toggle, honest status, confirmation, "Check protection",
  details, settings, "About protection";
- RU/EN, dark theme, `degraded` detection;
- `allow_lan` is shown read-only: only root can change
  `/etc/torall/config.json`;
- a separate "Autostart at boot" switch, off by default;
- notifications are currently in-app toasts; system notifications come later.

### Protection against accidental activation

- Before `enable`, the GUI shows a separate confirmation with a warning.
- The tray does not enable the shield with a single click: it opens the window
  with the confirmation.
- The daemon keeps `pending_confirm` for 60 seconds; without confirmation the
  shield turns itself off.
- If the window was opened during `arming`/`pending_confirm`, a recovery banner
  with a "Turn off now" button is shown.
- **Closing the window does not change the state of the shield.** If Tor was on,
  it stays on. This is deliberate: an accidentally closed GUI must not reset
  protection. Turning it off is only via the explicit toggle/`torall off`.
- If the tray is unavailable (GNOME, or no StatusNotifierItem host), closing
  the window quits the application instead of leaving an invisible process.
- The GUI does not change KDE/Plasma configs, nftables, DNS, or sysctl.
- The emergency path remains console-based: `sudo torall restore`.

### GNOME

GNOME Shell has no native tray: icons come from an AppIndicator/
KStatusNotifierItem extension. On Ubuntu 26.04 (GNOME Shell 50) that extension
is currently unreliable — an item registers and is then dropped
(`ubuntu/gnome-shell-extension-appindicator#628`), so tray icons disappear in
many applications.

To avoid an invisible process, `torall-gui` runs **window-only** on GNOME by
default:

- no tray is created;
- closing the window quits the GUI (the shield itself is unchanged: if it was
  `ON`, it stays `ON`);
- launching it again from the app grid reopens the window (single instance);
- `TORALL_GUI_TRAY=1 torall-gui` enables the tray if you have a fixed
  AppIndicator extension or another working StatusNotifierItem host.

Check the extension with
`gnome-extensions list --enabled | grep -i appindicator`. On Ubuntu 26.04 it
comes from the `gnome-shell-ubuntu-extensions` package.

On Kubuntu/Plasma, XFCE, and other desktops with a working StatusNotifierItem
the tray works as before. This is a GNOME/Ubuntu limitation, not a shield one:
`toralld`, nftables, and Tor do not depend on the desktop environment.

### Autostart at boot

A separate switch in the GUI settings. Off by default.

When enabled:

- `torall.service` is enabled in systemd;
- the marker `/var/lib/torall/autostart` is written;
- on the next boot the daemon starts before `network-online.target`;
- a fail-closed firewall is applied first, then Tor is started;
- after bootstrap and the checks, the shield transitions to `ON` by itself
  without a human;
- if Tor or the checks fail — rollback and networking opens.

Warning: do not enable this on a remote machine that you access over SSH. If Tor
fails, SSH may drop before the automatic rollback.

Turning the switch off does not change the current state of the shield — only
the next boot.

## Tor Browser

The regular Tor Browser starts **its own Tor**. If you launch it while
transparent Tor is on, its Tor will go out through our TransPort — resulting in
Tor over Tor or breakage. So "just launch them together" is not an option.

This is not implemented yet. In M6/Q5 one of the options needs to be chosen:

1. a separate cgroup for Tor Browser + a temporary exception in nftables;
2. a local `SocksPort` on our Tor and launching Tor Browser through the system
   Tor;
3. temporarily turning the shield off while Tor Browser is running.

After the choice is made, a separate "Tor Browser" button will appear in the
GUI. Until then, use Tor Browser separately, without the shield enabled.

A regular `go build ./...` builds a stub without GTK, so `make check` does not
require GUI libraries. The GUI requires `-tags gui` and CGO.

Not done yet: system notifications, editing AllowLAN, a stock Kubuntu ISO,
Plasma Wayland, and HiDPI. GNOME is covered only in window-only mode: its tray
is absent for the reasons above.

### Tested on a working KDE (M5)

2026-12-04, Ubuntu 26.04.1 + `kubuntu-desktop`, Plasma 6.6.7, X11:

- the GUI starts, the assets and the Wails runtime load;
- the first `torall status` brings up `toralld` via D-Bus activation without
  sudo;
- the GUI and tray work on a live Plasma desktop;
- the polkit path `org.torall.control` passes for an active session;
- closing the window does not turn off the shield.

This is not a stock Kubuntu ISO and not a Wayland session: those should be
tested separately, but for M5 the KDE specifics are already covered. GNOME was
not tested as a tray environment: the GUI runs window-only there (see "GNOME"),
and the tray depends on the state of the distribution's AppIndicator extension.

### Tested: autostart at boot

2026-12-04, Ubuntu 26.04 systemd container:

- `SetAutostart(true)` over D-Bus enables `torall.service` and writes
  `/var/lib/torall/autostart`;
- after the container restarts, the daemon starts by itself, applies the
  firewall, brings up Tor, and automatically confirms `pending_confirm`;
- result: `phase: on`, `protected: true`, `torall check` → `IsTor: true`;
- `SetAutostart(false)` disables the unit and removes the marker.

### Manual checklist (in a VM)

1. `torall on`, confirm, `torall status` → `on`.
2. `curl -sS https://check.torproject.org/api/ip` → `"IsTor": true`.
3. `curl -6 -sS https://ifconfig.me` → error/timeout.
4. Open a website in a browser → it works, but slower.
5. `sudo systemctl stop torall-tor` → after a couple of seconds the status is
   `degraded`, the internet disappears, the rules remain.
6. `torall off` → networking returns, the status is `off`.
7. If the shield is off — `torall on`, then `sudo kill -9 $(pidof toralld)` →
   systemd restarts the daemon and the state is restored; on a crash-loop
   `torall-restore` kicks in.
8. `sudo reboot` → networking is as it was, protection is off.
9. `sudo torall restore` → clean state.

For a D-Bus check without root: `make dbus-smoke` (session bus, dry-run).

**Do not test this on your working machine.** For experiments, use a VM with a
snapshot.

### Passed in a KVM VM

2026-12-03, Ubuntu 26.04.1, `allow_lan: true` (so SSH would not drop):

- `on` → `IsTor: true`, IPv6 is unreachable from outside, DNS works;
- `systemctl stop torall-tor` → `degraded`, traffic is blocked, SSH stays up;
- `off` → direct IP, `IsTor: false`, the table is removed;
- `kill -9` of the daemon → systemd restarted it, protection remained;
- a broken daemon binary → after ~35 s the guard opened networking (emergency
  valve);
- reboot → units inactive, no table, the internet is direct;
- starting the daemon after a reboot → `off` (boot-id), networking stayed
  direct;
- `restore` → clean.

### Tested in a systemd container (M4)

2026-12-04, Ubuntu 26.04, privileged systemd container with a separate netns
(not a working machine):

- `apt install ./torall_0.2.0~dev0-1_amd64.deb` — the dependencies were pulled
  in;
- `torall on` → `on`, `protected: true`, HTTP 200 through Tor, `IsTor: true`,
  IPv6 blocked;
- `apt remove` while the shield was on → the `inet torall` table was removed,
  the units were stopped, direct HTTP 200, the conffile remained;
- `apt purge` → the config and Tor data were removed;
- the AppArmor enforce profile was loaded in the AppArmor namespace: `on/off`
  passed without denials;
- `pkcheck` for `org.torall.control` on an active session returns 0
  (authorization without a password).

### Tested on the host (M3)

2026-12-03, Ubuntu 26.04:

- `torall status` without sudo → `on`, the D-Bus service `org.torall.Control1`
  is active;
- `torall newnym` without sudo → polkit allowed it, new circuits were
  requested;
- `torall check` → `IsTor: true`, IPv6 blocked, HTTP 200;
- `torall logs` and `status --json` work;
- the policy files are installed in `/etc/dbus-1/system.d` and
  `/usr/share/polkit-1/actions`.

---

## Security

- root only for `toralld`; there are no setuid binaries.
- `toralld` is confined by an AppArmor profile; `nft`, `systemctl`, `pkcheck`,
  and `tor` are launched as separate utilities (`Ux`). That is why the unit
  has `NoNewPrivileges=no`: otherwise AppArmor forbids these transitions. The
  rest of the systemd hardening is preserved. If the profile gets in the way, it
  can be temporarily removed:
  `sudo apparmor_parser -R /etc/apparmor.d/usr.bin.toralld`.
- Only its own `inet torall` table; a global `flush ruleset` is forbidden.
- Control: polkit `org.torall.control` (`allow_active=yes`) and a root socket
  0600 as a fallback.
- No telemetry.
- Transparent Tor does not make a regular browser anonymous: the fingerprint,
  cookies, and WebRTC remain. For anonymity, use Tor Browser/Tails/Whonix.
- New builds are best tested in a VM first.

---

## Dry-run without root

The full daemon and CLI cycle can be run without changing anything:

```bash
make smoke
```

The script starts `toralld --dry-run` on a temporary socket, runs
`status → on --yes → status → off → status`, and cleans everything up. Neither
nftables, nor systemd, nor `/etc` are touched.

The D-Bus path is tested separately on a private session bus:

```bash
make dbus-smoke
```

Manually:

```bash
./bin/toralld --dry-run --socket /tmp/torall.sock \
  --state-dir /tmp/torall-state --log-level debug
# in another terminal:
./bin/torall status --socket /tmp/torall.sock
./bin/torall on --socket /tmp/torall.sock --yes
./bin/torall off --socket /tmp/torall.sock
```

---

## Config

`/etc/torall/config.json`:

```json
{
  "instance": "torall",
  "trans_port": 9040,
  "dns_port": 9053,
  "control_port": 9051,
  "virtual_network": "10.192.0.0/10",
  "allow_lan": false
}
```

- `allow_lan: false` — all traffic, including the local network, goes through
  Tor. Safer, but it breaks printers, NAS, and SSH to your own machines.
- `allow_lan: true` — RFC1918, link-local, CGNAT, and multicast go directly.
- `instance` — in v1 only `torall` is allowed: the unit and AppArmor paths are
  hardcoded for it. Profiles will come later.

---

## Limitations

- **UDP does not go through Tor.** QUIC/HTTP3, WireGuard, games, VoIP, NTP are
  blocked. Browsers usually fall back to TCP.
- **IPv6 is blocked entirely** (except loopback).
- **DNS**: Tor's `DNSPort` accepts only UDP and only A/AAAA/PTR. TCP/53 goes
  through `TransPort` (not a leak, but slower). The system DNS configuration is
  not changed.
- **The browser fingerprint is not changed.** Tor Browser starts its own Tor and
  conflicts with transparent Tor (Tor over Tor); it needs a separate mode, see
  the "Tor Browser" section.
- **Root malware, the kernel, DMA** — out of scope. TorAll does not replace
  Whonix/Qubes.
- **Captive portals, VPN, Docker/libvirt** may require exceptions.
- **Autostart** — opt-in only via a separate switch, off by default; the `.deb`
  does not enable the units. The reason: fail-closed and captive portals make
  auto-on by default dangerous.

---

## Tests

```bash
make check         # gofmt + vet + go test
go test -race ./...
make smoke         # end-to-end dry-run over the Unix socket
make dbus-smoke    # end-to-end dry-run over session D-Bus
make package       # .deb via nfpm
make package-check # dpkg-deb --info/--contents
make gui-build     # Wails GUI; needs GTK4/WebKitGTK 6.0 dev
```

On every push, GitHub Actions builds the `.deb` and tests install/remove in a
clean `ubuntu:26.04` container (without `torall on`, so the test stays
deterministic). The full `on/off` cycle is covered by `make smoke` and a
separate systemd container. A Release is created only for a `v*` tag.

- `internal/engine` — state transitions, rollback, confirm-timeout, reconcile,
  recovery after a crash.
- `internal/torctl` — the ControlPort protocol (AUTHENTICATE/GETINFO).
- `internal/ipc` — Unix socket, SO_PEERCRED, rejection of a foreign UID, and
  handling of the race where "the response arrives before the client has
  finished writing the request".
- `internal/dbusapi` — system/session D-Bus, polkit via `pkcheck`, rejection of
  an unauthorized call.
- `internal/torrc` — real `tor --verify-config`.
- `internal/firewall` — parsing `nft` in a private netns (`unshare -rn`).
- `internal/state` — atomic writes and fallback to `prev.json`.
- `internal/checks` — `torall check`: exit IP, DNS, IPv6, HTTP timings.
- `cmd/torall` — `--json` for plan/doctor/logs and the control commands,
  including tests against a fake IPC daemon.
- `internal/gui` — the headless GUI logic: D-Bus client, settings, checks,
  status mapping; tests without GTK.
- `internal/boot` — opt-in autostart: marker, `systemctl enable/disable`,
  checking the effective state.
- `cmd/torall-gui` — Wails v3, tray and window; built by `make gui-build`, and a
  regular `go build ./...` uses the stub.

---

## Structure

```
cmd/torall/          CLI
cmd/toralld/         daemon
cmd/torall-gui/      GUI (Wails v3, M5)
internal/config/     config and validation
internal/torrc/      torrc rendering + verify
internal/firewall/   nftables rendering and apply
internal/torctl/     systemd + ControlPort
internal/engine/     state machine, rollback, reconcile
internal/ipc/        Unix socket
internal/dbusapi/    D-Bus service/client + polkit
internal/checks/     exit IP, DNS, IPv6, HTTP timings
internal/state/      state.json / prev.json
internal/doctor/     diagnostics
internal/dryrun/     fake backends for --dry-run
internal/gui/        headless GUI logic (no Wails/GTK)
internal/boot/       opt-in autostart: marker + systemctl enable
packaging/           nfpm, systemd, config, D-Bus/polkit, AppArmor, GUI, icons, man
scripts/             socket/D-Bus smoke, emergency restore
.github/workflows/   CI
```

The plan and decisions are in `AGENTS.md` at the workspace root. The repository
contains a mirror of `AGENTS.md`; the canonical file is the root one.

---

## License

GPL-3.0-or-later. The full text is in `LICENSE`. This means you are free to
use, modify, and distribute TorAll; distributing modified versions requires
providing their source code under the same license.
