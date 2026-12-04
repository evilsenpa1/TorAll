package boot

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeRunner struct {
	calls []string
	err   error
}

func (f *fakeRunner) run(_ context.Context, name string, args ...string) error {
	f.calls = append(f.calls, strings.Join(append([]string{name}, args...), " "))
	return f.err
}

func newTestManager(t *testing.T) (Manager, *fakeRunner, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "autostart")
	runner := &fakeRunner{}
	return Manager{
		Path:      path,
		Unit:      "torall.service",
		Systemctl: "systemctl",
		Run:       runner.run,
	}, runner, path
}

func TestSetEnabledRoundTrip(t *testing.T) {
	m, runner, path := newTestManager(t)
	ctx := context.Background()

	enabled, err := m.SetEnabled(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	if !enabled {
		t.Fatal("SetEnabled(true) = false")
	}
	if !m.AutoOn() {
		t.Fatal("marker was not written")
	}
	if got := runner.calls[len(runner.calls)-1]; got != "systemctl enable torall.service" {
		t.Fatalf("last command = %q", got)
	}
	if enabled, err := m.Enabled(ctx); err != nil || !enabled {
		t.Fatalf("Enabled() = %v, %v", enabled, err)
	}
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm()&0o077 != 0 {
		t.Fatalf("marker permissions = %o", st.Mode().Perm())
	}

	enabled, err = m.SetEnabled(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	if enabled {
		t.Fatal("SetEnabled(false) = true")
	}
	if m.AutoOn() {
		t.Fatal("marker still exists")
	}
	if got := runner.calls[len(runner.calls)-1]; got != "systemctl disable torall.service" {
		t.Fatalf("last command = %q", got)
	}
}

func TestEnabledRequiresUnit(t *testing.T) {
	m, runner, _ := newTestManager(t)
	ctx := context.Background()
	if err := writeMarker(m.path(), true); err != nil {
		t.Fatal(err)
	}
	runner.err = errors.New("disabled")
	enabled, err := m.Enabled(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if enabled {
		t.Fatal("Enabled() = true with a disabled unit")
	}
}

func TestEnableFailureLeavesNoMarker(t *testing.T) {
	m, runner, _ := newTestManager(t)
	runner.err = errors.New("systemd failed")
	if _, err := m.SetEnabled(context.Background(), true); err == nil {
		t.Fatal("SetEnabled(true) = nil error")
	}
	if m.AutoOn() {
		t.Fatal("marker was written after systemctl failure")
	}
}
