// Package state stores the daemon's desired and last-applied state.
//
// The file is written atomically and mirrored to prev.json, so a crash during
// a write cannot leave the daemon without a readable state.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Phase is the externally visible shield state.
type Phase string

const (
	PhaseOff      Phase = "off"
	PhaseArming   Phase = "arming"
	PhasePending  Phase = "pending_confirm"
	PhaseOn       Phase = "on"
	PhaseDegraded Phase = "degraded"
	PhaseError    Phase = "error"
)

// Valid reports whether p is a known phase.
func (p Phase) Valid() bool {
	switch p {
	case PhaseOff, PhaseArming, PhasePending, PhaseOn, PhaseDegraded, PhaseError:
		return true
	}
	return false
}

// Snapshot is the persisted state.
type Snapshot struct {
	Phase           Phase     `json:"phase"`
	Since           time.Time `json:"since"`
	Updated         time.Time `json:"updated"`
	ConfirmDeadline time.Time `json:"confirm_deadline,omitempty"`
	LastError       string    `json:"last_error,omitempty"`
	FirewallApplied bool      `json:"firewall_applied"`
	TorStarted      bool      `json:"tor_started"`
	// BootID lets the daemon distinguish a restart from a reboot. Runtime
	// firewall rules do not survive a reboot, so the old "on" state must not
	// be replayed and block the machine after the user starts the daemon.
	BootID string `json:"boot_id,omitempty"`
}

// Store reads and writes state files in Dir.
type Store struct {
	Dir string
}

func (s Store) statePath() string { return filepath.Join(s.Dir, "state.json") }
func (s Store) prevPath() string  { return filepath.Join(s.Dir, "prev.json") }

// Load returns the current snapshot. A missing file means a clean OFF state.
func (s Store) Load() (Snapshot, error) {
	snap, err := s.read(s.statePath())
	if err == nil {
		return snap, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		// Fall back to the mirror before giving up.
		if prev, perr := s.read(s.prevPath()); perr == nil {
			return prev, nil
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		return Snapshot{Phase: PhaseOff}, nil
	}
	return Snapshot{Phase: PhaseOff}, err
}

// Save writes state.json and its mirror atomically.
func (s Store) Save(snap Snapshot) error {
	if !snap.Phase.Valid() {
		return fmt.Errorf("invalid phase %q", snap.Phase)
	}
	if snap.Updated.IsZero() {
		snap.Updated = time.Now()
	}
	if err := writeAtomic(s.statePath(), snap); err != nil {
		return err
	}
	if err := writeAtomic(s.prevPath(), snap); err != nil {
		return err
	}
	return nil
}

func (s Store) read(path string) (Snapshot, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Snapshot{}, err
	}
	var snap Snapshot
	if err := json.Unmarshal(b, &snap); err != nil {
		return Snapshot{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if !snap.Phase.Valid() {
		return Snapshot{}, fmt.Errorf("parse %s: unknown phase %q", path, snap.Phase)
	}
	return snap, nil
}

func writeAtomic(path string, snap Snapshot) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}

	f, err := os.CreateTemp(dir, ".state-*")
	if err != nil {
		return fmt.Errorf("create temp state: %w", err)
	}
	tmp := f.Name()
	defer os.Remove(tmp)

	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return fmt.Errorf("chmod temp state: %w", err)
	}
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(snap); err != nil {
		f.Close()
		return fmt.Errorf("encode state: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close temp state: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}
