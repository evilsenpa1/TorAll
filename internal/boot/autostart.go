// Package boot manages the optional boot-time shield.
//
// Autostart is opt-in and disabled by default: the systemd unit is enabled and
// a marker file tells toralld to turn the shield on at boot. The marker file
// is separate from the runtime state so a reboot can tell "the user wants the
// shield at boot" from "the shield happened to be on before reboot".
package boot

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// DefaultPath is the persistent autostart marker.
const DefaultPath = "/var/lib/torall/autostart"

const defaultUnit = "torall.service"

// Manager reads and writes the autostart preference and enables the unit.
type Manager struct {
	Path      string
	Unit      string
	Systemctl string
	// Run is injectable for tests. It must run a command without a shell.
	Run func(ctx context.Context, name string, args ...string) error
}

func (m Manager) path() string {
	if m.Path == "" {
		return DefaultPath
	}
	return m.Path
}

func (m Manager) unit() string {
	if m.Unit == "" {
		return defaultUnit
	}
	return m.Unit
}

func (m Manager) systemctl() string {
	if m.Systemctl == "" {
		return "systemctl"
	}
	return m.Systemctl
}

func (m Manager) run(ctx context.Context, name string, args ...string) error {
	if m.Run != nil {
		return m.Run(ctx, name, args...)
	}
	return exec.CommandContext(ctx, name, args...).Run()
}

// AutoOn reports whether toralld should turn the shield on at startup. It is
// intentionally a cheap file read: the unit is only started when it is
// enabled, so a stale marker without an enabled unit is harmless.
func (m Manager) AutoOn() bool {
	data, err := os.ReadFile(m.path())
	if err != nil {
		return false
	}
	return strings.TrimSpace(string(data)) == "1"
}

// Enabled reports whether autostart is effective: marker present and the unit
// enabled. A mismatch means the user or an admin changed systemd manually.
func (m Manager) Enabled(ctx context.Context) (bool, error) {
	if !m.AutoOn() {
		return false, nil
	}
	if err := m.run(ctx, m.systemctl(), "is-enabled", "--quiet", m.unit()); err != nil {
		return false, nil
	}
	return true, nil
}

// SetEnabled enables or disables the systemd unit and writes the marker.
func (m Manager) SetEnabled(ctx context.Context, enabled bool) (bool, error) {
	if enabled {
		if err := m.run(ctx, m.systemctl(), "enable", m.unit()); err != nil {
			return false, fmt.Errorf("enable %s: %w", m.unit(), err)
		}
		if err := writeMarker(m.path(), true); err != nil {
			// Do not leave a half-enabled unit behind.
			_ = m.run(ctx, m.systemctl(), "disable", m.unit())
			return false, err
		}
		return true, nil
	}

	if err := writeMarker(m.path(), false); err != nil {
		return true, err
	}
	if err := m.run(ctx, m.systemctl(), "disable", m.unit()); err != nil {
		return false, fmt.Errorf("disable %s: %w", m.unit(), err)
	}
	return false, nil
}

func writeMarker(path string, enabled bool) error {
	if !enabled {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove autostart marker: %w", err)
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create autostart dir: %w", err)
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".autostart-*")
	if err != nil {
		return fmt.Errorf("create autostart temp: %w", err)
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return fmt.Errorf("chmod autostart temp: %w", err)
	}
	if _, err := f.WriteString("1\n"); err != nil {
		f.Close()
		return fmt.Errorf("write autostart marker: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close autostart marker: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replace autostart marker: %w", err)
	}
	return nil
}
