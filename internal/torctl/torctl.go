// Package torctl manages the TorAll Tor instance and its control port.
package torctl

import (
	"bufio"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"torall/internal/config"
	"torall/internal/torrc"
)

// Controller owns the instance unit and talks to its ControlPort.
type Controller struct {
	Systemctl   string
	TorPath     string
	SetprivPath string
	Unit        string
	TorrcPath   string
	DataDir     string
	CookiePath  string
	ControlAddr string
	UID         uint32
	GID         uint32
	Log         *slog.Logger
}

var progressPattern = regexp.MustCompile(`PROGRESS=(\d+)`)

// New builds a controller for the configured instance and resolves the
// debian-tor account. No files are changed.
func New(cfg config.Config) (*Controller, error) {
	uid, gid, err := lookupUser(cfg.TorUser())
	if err != nil {
		return nil, err
	}
	return &Controller{
		Systemctl:   "systemctl",
		TorPath:     "tor",
		SetprivPath: "setpriv",
		Unit:        cfg.TorUnit(),
		TorrcPath:   cfg.TorrcPath(),
		DataDir:     cfg.DataDir(),
		CookiePath:  cfg.CookiePath(),
		ControlAddr: cfg.ControlAddr(),
		UID:         uid,
		GID:         gid,
		Log:         slog.Default(),
	}, nil
}

// TorUID is the numeric uid used to exempt Tor's own traffic from nftables.
func (c *Controller) TorUID() uint32 { return c.UID }

// EnsureInstance creates the config and data directories with the right
// ownership. It never creates users.
func (c *Controller) EnsureInstance(context.Context) error {
	if _, err := os.Stat("/var/lib/tor"); err != nil {
		return fmt.Errorf("tor data directory /var/lib/tor is missing; install the tor package: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(c.TorrcPath), 0o755); err != nil {
		return fmt.Errorf("create torrc dir: %w", err)
	}
	if err := os.MkdirAll(c.DataDir, 0o700); err != nil {
		return fmt.Errorf("create data dir: %w", err)
	}
	if err := os.Chown(c.DataDir, int(c.UID), int(c.GID)); err != nil {
		return fmt.Errorf("chown data dir: %w", err)
	}
	if err := os.Chmod(c.DataDir, 0o700); err != nil {
		return fmt.Errorf("chmod data dir: %w", err)
	}
	return nil
}

// WriteTorrc writes the generated config atomically as root:root 0644.
func (c *Controller) WriteTorrc(_ context.Context, content []byte) error {
	dir := filepath.Dir(c.TorrcPath)
	f, err := os.CreateTemp(dir, ".torrc-*")
	if err != nil {
		return fmt.Errorf("create temp torrc: %w", err)
	}
	tmp := f.Name()
	defer os.Remove(tmp)

	if err := f.Chmod(0o644); err != nil {
		f.Close()
		return fmt.Errorf("chmod temp torrc: %w", err)
	}
	if _, err := f.Write(content); err != nil {
		f.Close()
		return fmt.Errorf("write temp torrc: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close temp torrc: %w", err)
	}
	if err := os.Rename(tmp, c.TorrcPath); err != nil {
		return fmt.Errorf("replace torrc: %w", err)
	}
	return nil
}

// Verify runs tor --verify-config as the instance user.
func (c *Controller) Verify(ctx context.Context) error {
	v := torrc.Verifier{
		TorPath:     c.TorPath,
		SetprivPath: c.SetprivPath,
		UID:         c.UID,
		GID:         c.GID,
	}
	return v.Verify(ctx, c.TorrcPath)
}

// Start starts the systemd unit and waits for systemd to accept it.
func (c *Controller) Start(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, c.Systemctl, "start", c.Unit)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("systemctl start %s failed: %w: %s", c.Unit, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Stop stops the unit. A missing or already stopped unit is not an error.
func (c *Controller) Stop(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, c.Systemctl, "stop", c.Unit)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	s := string(out)
	if strings.Contains(s, "not loaded") || strings.Contains(s, "not found") || strings.Contains(s, "No such file") {
		return nil
	}
	return fmt.Errorf("systemctl stop %s failed: %w: %s", c.Unit, err, strings.TrimSpace(s))
}

// Active reports whether systemd considers the unit active.
func (c *Controller) Active(ctx context.Context) (bool, error) {
	cmd := exec.CommandContext(ctx, c.Systemctl, "is-active", "--quiet", c.Unit)
	err := cmd.Run()
	if err == nil {
		return true, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && (exit.ExitCode() == 3 || exit.ExitCode() == 4) {
		return false, nil
	}
	return false, fmt.Errorf("systemctl is-active %s: %w", c.Unit, err)
}

// WaitBootstrap waits until the control port reports 100%.
func (c *Controller) WaitBootstrap(ctx context.Context, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var lastErr error
	var lastSummary string

	for {
		attemptCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		progress, summary, err := c.Progress(attemptCtx)
		cancel()

		if err == nil && progress >= 100 {
			return nil
		}
		if err != nil {
			lastErr = err
		}
		if summary != "" {
			lastSummary = summary
		}

		if time.Now().After(deadline) {
			return fmt.Errorf("tor bootstrap timed out: last error=%v, last summary=%q", lastErr, lastSummary)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// Progress returns the bootstrap percentage and summary.
func (c *Controller) Progress(ctx context.Context) (int, string, error) {
	value, err := c.getInfo(ctx, "status/bootstrap-phase")
	if err != nil {
		return 0, "", err
	}
	m := progressPattern.FindStringSubmatch(value)
	if m == nil {
		return 0, value, fmt.Errorf("cannot parse bootstrap phase %q", value)
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return 0, value, fmt.Errorf("parse bootstrap progress: %w", err)
	}
	return n, value, nil
}

func (c *Controller) getInfo(ctx context.Context, key string) (string, error) {
	lines, err := c.control(ctx, "GETINFO "+key)
	if err != nil {
		return "", fmt.Errorf("getinfo: %w", err)
	}

	prefix := key + "="
	for _, line := range lines {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimPrefix(line, prefix), nil
		}
	}
	return "", fmt.Errorf("getinfo: %q not found in reply", key)
}

// NewNym asks Tor to use fresh circuits for new connections. Existing streams
// keep their current circuits. Tor rate-limits this signal.
func (c *Controller) NewNym(ctx context.Context) error {
	lines, err := c.control(ctx, "SIGNAL NEWNYM")
	if err != nil {
		return fmt.Errorf("SIGNAL NEWNYM: %w", err)
	}
	for _, line := range lines {
		if line == "OK" {
			return nil
		}
	}
	return fmt.Errorf("SIGNAL NEWNYM: unexpected reply %q", strings.Join(lines, "; "))
}

// control authenticates and sends one command, returning the reply lines.
func (c *Controller) control(ctx context.Context, command string) ([]string, error) {
	dialer := &net.Dialer{}
	conn, err := dialer.DialContext(ctx, "tcp", c.ControlAddr)
	if err != nil {
		return nil, fmt.Errorf("control port: %w", err)
	}
	defer conn.Close()

	deadline := time.Now().Add(5 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline)

	cookie, err := os.ReadFile(c.CookiePath)
	if err != nil {
		return nil, fmt.Errorf("read control cookie: %w", err)
	}
	reader := bufio.NewReader(conn)

	if _, err := fmt.Fprintf(conn, "AUTHENTICATE %s\r\n", hex.EncodeToString(cookie)); err != nil {
		return nil, fmt.Errorf("send AUTHENTICATE: %w", err)
	}
	auth, err := readReply(reader)
	if err != nil {
		return nil, fmt.Errorf("authenticate: %w", err)
	}
	if len(auth) == 0 || auth[len(auth)-1] != "OK" {
		return nil, fmt.Errorf("authenticate: unexpected reply %q", strings.Join(auth, "; "))
	}

	if _, err := fmt.Fprintf(conn, "%s\r\n", command); err != nil {
		return nil, fmt.Errorf("send %q: %w", command, err)
	}
	return readReply(reader)
}

// readReply reads one Tor control reply, including 250- continuation lines.
func readReply(r *bufio.Reader) ([]string, error) {
	var lines []string
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return lines, err
		}
		line = strings.TrimRight(line, "\r\n")
		if len(line) < 4 {
			return lines, fmt.Errorf("short reply %q", line)
		}
		code := line[:3]
		sep := line[3]
		switch {
		case code[0] == '4' || code[0] == '5':
			return lines, fmt.Errorf("tor control error: %s", line)
		case sep == '-':
			lines = append(lines, line[4:])
		case sep == ' ':
			lines = append(lines, line[4:])
			return lines, nil
		case sep == '+':
			return lines, fmt.Errorf("unexpected data reply: %s", line)
		default:
			return lines, fmt.Errorf("bad reply %q", line)
		}
	}
}

func lookupUser(name string) (uint32, uint32, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return 0, 0, fmt.Errorf("user %q not found; install the tor package: %w", name, err)
	}
	uid, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		return 0, 0, fmt.Errorf("parse uid of %s: %w", name, err)
	}
	gid, err := strconv.ParseUint(u.Gid, 10, 32)
	if err != nil {
		return 0, 0, fmt.Errorf("parse gid of %s: %w", name, err)
	}
	return uint32(uid), uint32(gid), nil
}
