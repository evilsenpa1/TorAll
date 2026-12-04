package gui

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"torall/internal/checks"
	"torall/internal/engine"
	"torall/internal/state"
)

type fakeController struct {
	status    engine.Status
	on        int
	off       int
	confirm   int
	nym       int
	autostart bool
	err       error
}

func (f *fakeController) Status(context.Context) (engine.Status, error) {
	return f.status, f.err
}

func (f *fakeController) TurnOn(context.Context, bool, bool) (engine.Status, error) {
	f.on++
	f.status.Phase = state.PhasePending
	return f.status, f.err
}

func (f *fakeController) TurnOff(context.Context) (engine.Status, error) {
	f.off++
	f.status.Phase = state.PhaseOff
	return f.status, f.err
}

func (f *fakeController) Confirm(context.Context) (engine.Status, error) {
	f.confirm++
	f.status.Phase = state.PhaseOn
	return f.status, f.err
}

func (f *fakeController) NewNym(context.Context) (engine.Status, error) {
	f.nym++
	return f.status, f.err
}

func (f *fakeController) GetAutostart(context.Context) (bool, error) {
	return f.autostart, f.err
}

func (f *fakeController) SetAutostart(_ context.Context, enabled bool) (bool, error) {
	f.autostart = enabled
	return enabled, f.err
}

type fakeChecker struct {
	report checks.Report
}

func (f fakeChecker) Diagnose(context.Context) checks.Report { return f.report }

func newTestService(t *testing.T, c *fakeController) (*Service, string) {
	t.Helper()
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	settingsPath := filepath.Join(dir, "torall", "gui.json")
	svc := New(
		func() (Controller, error) { return c, nil },
		fakeChecker{report: checks.Report{ExitIP: "203.0.113.1", IsTor: true}},
		configPath,
		settingsPath,
		nil,
	)
	t.Cleanup(svc.Close)
	return svc, settingsPath
}

func TestStatusAndToggle(t *testing.T) {
	c := &fakeController{status: engine.Status{Phase: state.PhaseOff, Instance: "torall"}}
	svc, _ := newTestService(t, c)

	st, err := svc.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Phase != state.PhaseOff {
		t.Fatalf("phase = %q", st.Phase)
	}
	if _, err := svc.TurnOn(context.Background()); err != nil {
		t.Fatal(err)
	}
	if c.on != 1 {
		t.Fatalf("TurnOn calls = %d", c.on)
	}
	if _, err := svc.Confirm(context.Background()); err != nil {
		t.Fatal(err)
	}
	if c.confirm != 1 {
		t.Fatalf("Confirm calls = %d", c.confirm)
	}
	if _, err := svc.TurnOff(context.Background()); err != nil {
		t.Fatal(err)
	}
	if c.off != 1 {
		t.Fatalf("TurnOff calls = %d", c.off)
	}
	if _, err := svc.Toggle(context.Background()); err != nil {
		t.Fatal(err)
	}
	if c.on != 2 {
		t.Fatalf("Toggle should turn on from off, TurnOn calls = %d", c.on)
	}
	enabled, err := svc.SetAutostart(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if !enabled {
		t.Fatal("SetAutostart = false")
	}
	if got, err := svc.GetAutostart(context.Background()); err != nil || !got {
		t.Fatalf("GetAutostart = %v, %v", got, err)
	}
}

func TestSettingsPersistence(t *testing.T) {
	svc, path := newTestService(t, &fakeController{})

	if got := svc.GetSettings(context.Background()); !got.Notifications {
		t.Fatal("notifications should default to true")
	}
	got, err := svc.SetNotifications(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if got.Notifications {
		t.Fatal("notifications should be disabled")
	}

	loaded, err := loadSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Notifications {
		t.Fatal("settings were not persisted")
	}
	mode, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if mode.Mode().Perm()&0o077 != 0 {
		t.Fatalf("settings dir permissions = %o", mode.Mode().Perm())
	}
}

func TestConfigSummary(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{
		"instance": "torall",
		"trans_port": 9040,
		"dns_port": 9053,
		"control_port": 9051,
		"virtual_network": "10.192.0.0/10",
		"allow_lan": true
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := New(
		func() (Controller, error) { return &fakeController{}, nil },
		fakeChecker{},
		configPath,
		filepath.Join(dir, "gui.json"),
		nil,
	)
	t.Cleanup(svc.Close)

	got, err := svc.ConfigSummary(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !got.AllowLAN || got.Instance != "torall" || got.TransPort != 9040 {
		t.Fatalf("summary = %+v", got)
	}
}

func TestCheck(t *testing.T) {
	svc := New(
		func() (Controller, error) { return &fakeController{}, nil },
		fakeChecker{report: checks.Report{ExitIP: "203.0.113.1", IsTor: true}},
		filepath.Join(t.TempDir(), "config.json"),
		filepath.Join(t.TempDir(), "gui.json"),
		nil,
	)
	t.Cleanup(svc.Close)

	got := svc.Check(context.Background())
	if !got.IsTor || got.ExitIP != "203.0.113.1" {
		t.Fatalf("report = %+v", got)
	}
}
