package dbusapi

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"

	"torall/internal/engine"
	"torall/internal/state"
)

type fakeCtrl struct {
	mu           sync.Mutex
	st           engine.Status
	onCalls      int
	offCalls     int
	autostart    bool
	autostartSet int
}

func (f *fakeCtrl) Status(context.Context) engine.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.st
}

func (f *fakeCtrl) TurnOn(context.Context, bool, bool) (engine.Status, error) {
	f.mu.Lock()
	f.onCalls++
	st := f.st
	f.mu.Unlock()
	return st, nil
}

func (f *fakeCtrl) TurnOff(context.Context) (engine.Status, error) {
	f.mu.Lock()
	f.offCalls++
	st := f.st
	f.mu.Unlock()
	return st, nil
}

func (f *fakeCtrl) Confirm(context.Context) (engine.Status, error) {
	return f.Status(context.Background()), nil
}

func (f *fakeCtrl) NewCircuit(context.Context) (engine.Status, error) {
	return f.Status(context.Background()), nil
}

func (f *fakeCtrl) GetAutostart(context.Context) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.autostart, nil
}

func (f *fakeCtrl) SetAutostart(_ context.Context, enabled bool) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.autostart = enabled
	f.autostartSet++
	return enabled, nil
}

type recordAuth struct {
	mu     sync.Mutex
	sender string
	err    error
}

func (a *recordAuth) Authorize(_ context.Context, sender string, _ bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sender = sender
	return a.err
}

func (a *recordAuth) setErr(err error) {
	a.mu.Lock()
	a.err = err
	a.mu.Unlock()
}

func (a *recordAuth) lastSender() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.sender
}

func TestServiceOverSessionBus(t *testing.T) {
	if os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		t.Skip("no session bus; run under dbus-run-session")
	}

	ctrl := &fakeCtrl{st: engine.Status{Phase: state.PhaseOff, Instance: "test"}}
	auth := &recordAuth{}
	svc := &Service{Ctrl: ctrl, Auth: auth}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.Start(ctx, "session"); err != nil {
		t.Fatal(err)
	}

	client, err := Dial("session")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	st, err := client.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Instance != "test" {
		t.Fatalf("status instance = %q", st.Instance)
	}

	if _, err := client.TurnOn(ctx, true, false); err != nil {
		t.Fatal(err)
	}
	if ctrl.onCalls != 1 {
		t.Fatalf("TurnOn calls = %d", ctrl.onCalls)
	}
	if auth.lastSender() == "" {
		t.Fatal("authorizer did not receive the D-Bus sender")
	}

	enabled, err := client.SetAutostart(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	if !enabled || ctrl.autostartSet != 1 {
		t.Fatalf("SetAutostart = %v, calls = %d", enabled, ctrl.autostartSet)
	}
	got, err := client.GetAutostart(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !got {
		t.Fatal("GetAutostart = false")
	}

	auth.setErr(errors.New("denied by test"))
	if _, err := client.TurnOff(ctx); err == nil {
		t.Fatal("TurnOff succeeded despite denial")
	}
	if ctrl.offCalls != 0 {
		t.Fatalf("denied TurnOff reached the controller (%d calls)", ctrl.offCalls)
	}

	// Read-only status does not require polkit.
	if _, err := client.Status(ctx); err != nil {
		t.Fatalf("GetStatus after denial: %v", err)
	}
}
