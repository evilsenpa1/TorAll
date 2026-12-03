// Package doctor checks whether the machine can run TorAll and explains what
// is missing. It is read-only: it never applies firewall rules or edits files.
package doctor

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/user"
	"strconv"
	"strings"
	"time"

	"torall/internal/config"
	"torall/internal/firewall"
)

// Level is how serious a check result is.
type Level int

const (
	Pass Level = iota
	Info
	Warn
	Fail
)

func (l Level) String() string {
	switch l {
	case Pass:
		return "PASS"
	case Info:
		return "INFO"
	case Warn:
		return "WARN"
	default:
		return "FAIL"
	}
}

// Check is one diagnostic result.
type Check struct {
	Name   string
	Level  Level
	Detail string
}

// Report is the full doctor output.
type Report struct {
	OS     string
	Checks []Check
}

// Failed reports whether any check is fatal.
func (r Report) Failed() bool {
	for _, c := range r.Checks {
		if c.Level == Fail {
			return true
		}
	}
	return false
}

// Run performs all checks. It needs no privileges; privileged checks are
// reported as INFO instead of being attempted.
func Run(parent context.Context, cfg config.Config) Report {
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()

	id, pretty := osRelease()
	r := Report{OS: pretty}

	add := func(c Check) { r.Checks = append(r.Checks, c) }
	addRaw := func(name string, level Level, format string, args ...any) {
		add(Check{Name: name, Level: level, Detail: fmt.Sprintf(format, args...)})
	}

	if id == "ubuntu" || id == "debian" || id == "kubuntu" {
		addRaw("os", Pass, "%s (id=%s)", pretty, id)
	} else {
		addRaw("os", Warn, "%s (id=%s); TorAll is tested on Ubuntu/Kubuntu", pretty, id)
	}

	if os.Geteuid() == 0 {
		addRaw("privileges", Pass, "running as root")
	} else {
		addRaw("privileges", Info, "not root; `torall on` and `torall restore` need sudo")
	}

	if path, err := exec.LookPath("tor"); err != nil {
		addRaw("tor", Fail, "binary not found in PATH")
	} else if out, err := output(ctx, path, "--version"); err != nil {
		addRaw("tor", Fail, "%s: %v", path, err)
	} else {
		addRaw("tor", Pass, "%s (%s)", path, firstLine(out))
	}

	if path, err := exec.LookPath("nft"); err != nil {
		addRaw("nftables", Fail, "binary not found in PATH")
	} else if out, err := output(ctx, path, "--version"); err != nil {
		addRaw("nftables", Fail, "%s: %v", path, err)
	} else {
		addRaw("nftables", Pass, "%s (%s)", path, firstLine(out))
	}

	if path, err := exec.LookPath("setpriv"); err != nil {
		addRaw("setpriv", Fail, "not found; needed to verify torrc as debian-tor")
	} else {
		addRaw("setpriv", Pass, "%s", path)
	}

	if path, err := exec.LookPath("install"); err != nil {
		addRaw("install", Warn, "not found; torall-tor.service uses /usr/bin/install")
	} else {
		addRaw("install", Pass, "%s", path)
	}

	if path, err := exec.LookPath("systemctl"); err != nil {
		addRaw("systemd", Fail, "systemctl not found")
	} else if st, err := os.Stat("/run/systemd/system"); err != nil || !st.IsDir() {
		addRaw("systemd", Fail, "/run/systemd/system not found")
	} else {
		_ = path
		addRaw("systemd", Pass, "running")
	}

	if u, err := user.Lookup(cfg.TorUser()); err != nil {
		addRaw("tor user", Fail, "%s is missing; install the tor package", cfg.TorUser())
	} else {
		addRaw("tor user", Pass, "%s (uid %s, gid %s)", cfg.TorUser(), u.Uid, u.Gid)
	}

	if st, err := os.Stat("/etc/tor"); err == nil && st.IsDir() {
		addRaw("config dir", Pass, "/etc/tor")
	} else {
		addRaw("config dir", Fail, "/etc/tor is missing; install the tor package")
	}
	if st, err := os.Stat(cfg.TorrcDir()); err == nil && st.IsDir() {
		addRaw("instance config", Pass, "%s", cfg.TorrcDir())
	} else {
		addRaw("instance config", Warn, "%s will be created by `torall on`", cfg.TorrcDir())
	}
	if st, err := os.Stat(cfg.DataDir()); err == nil && st.IsDir() {
		addRaw("data dir", Pass, "%s", cfg.DataDir())
	} else {
		addRaw("data dir", Warn, "%s will be created by `torall on`", cfg.DataDir())
	}

	add(checkPort("trans port", "tcp", cfg.TransPort))
	add(checkPort("dns port", "udp", cfg.DNSPort))
	add(checkPort("control port", "tcp", cfg.ControlPort))

	if out, err := output(ctx, "systemctl", "show", "-p", "LoadState", "--value", cfg.TorUnit()); err != nil {
		addRaw("tor unit", Warn, "cannot inspect %s: %v", cfg.TorUnit(), err)
	} else if strings.TrimSpace(out) == "loaded" {
		addRaw("tor unit", Pass, "%s is installed", cfg.TorUnit())
	} else {
		addRaw("tor unit", Warn, "%s is not installed; install packaging/systemd/%s.service", cfg.TorUnit(), cfg.TorUnit())
	}

	if out, err := output(ctx, "systemctl", "is-active", cfg.DaemonUnit()); err != nil {
		addRaw("daemon", Info, "%s is not active (%s)", cfg.DaemonUnit(), strings.TrimSpace(out))
	} else {
		addRaw("daemon", Pass, "%s is active", cfg.DaemonUnit())
	}

	if out, err := output(ctx, "systemctl", "is-active", "systemd-resolved"); err != nil {
		addRaw("resolved", Info, "not active (%s); nftables still redirects DNS", strings.TrimSpace(out))
	} else {
		addRaw("resolved", Pass, "systemd-resolved is %s; when on, nftables redirects DNS to Tor", strings.TrimSpace(out))
	}

	if b, err := os.ReadFile("/proc/sys/net/ipv6/conf/all/disable_ipv6"); err != nil {
		addRaw("ipv6", Info, "cannot read sysctl: %v", err)
	} else if strings.TrimSpace(string(b)) == "1" {
		addRaw("ipv6", Pass, "disabled in the kernel")
	} else {
		addRaw("ipv6", Info, "enabled; the ruleset drops IPv6 except loopback")
	}

	if _, err := os.Stat("/etc/apparmor.d/system_tor"); err == nil {
		addRaw("apparmor", Info, "system_tor covers /var/lib/tor/** and /etc/tor/**; TorAll uses those paths")
	} else {
		addRaw("apparmor", Pass, "no system_tor profile found")
	}

	if v := os.Getenv("SSH_CONNECTION"); v != "" {
		addRaw("remote session", Warn, "SSH_CONNECTION=%s; enabling over SSH can lock you out", v)
	} else {
		addRaw("remote session", Pass, "no SSH session detected")
	}

	if os.Geteuid() == 0 {
		if out, err := output(ctx, "nft", "list", "table", "inet", firewall.Table); err != nil {
			if strings.Contains(out, "No such file") {
				addRaw("leftover table", Pass, "none")
			} else {
				addRaw("leftover table", Info, "could not check: %s", out)
			}
		} else {
			addRaw("leftover table", Warn, "table inet %s already exists; remove it with `torall restore`", firewall.Table)
		}
	} else {
		addRaw("leftover table", Info, "run as root to check for a leftover inet %s table", firewall.Table)
	}

	return r
}

func checkPort(name, network string, port int) Check {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	if network == "tcp" {
		ln, err := net.Listen(network, addr)
		if err != nil {
			return Check{Name: name, Level: Warn, Detail: fmt.Sprintf("%s is busy: %v", addr, err)}
		}
		_ = ln.Close()
	} else {
		conn, err := net.ListenPacket(network, addr)
		if err != nil {
			return Check{Name: name, Level: Warn, Detail: fmt.Sprintf("%s is busy: %v", addr, err)}
		}
		_ = conn.Close()
	}
	return Check{Name: name, Level: Pass, Detail: addr + " is free"}
}

func output(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func osRelease() (id, pretty string) {
	b, err := os.ReadFile("/etc/os-release")
	if err != nil {
		return "unknown", "unknown"
	}
	for _, line := range strings.Split(string(b), "\n") {
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		value = strings.Trim(value, `"`)
		switch key {
		case "ID":
			id = value
		case "PRETTY_NAME":
			pretty = value
		}
	}
	if pretty == "" {
		pretty = id
	}
	if id == "" {
		id = "unknown"
	}
	return id, pretty
}
