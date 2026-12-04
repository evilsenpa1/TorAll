package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"torall/internal/doctor"
	"torall/internal/engine"
	"torall/internal/ipc"
	"torall/internal/state"
)

// captureStdout runs fn with os.Stdout redirected to a pipe.
func captureStdout(t *testing.T, fn func() int) (int, string) {
	t.Helper()

	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	code := fn()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	os.Stdout = old

	data, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = r.Close()
	return code, string(data)
}

func TestPlanJSON(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "missing.json")
	outDir := filepath.Join(dir, "plan")

	code, out := captureStdout(t, func() int {
		return cmdPlan([]string{"--config", configPath, "--out", outDir, "--json"})
	})
	if code != 0 {
		t.Fatalf("cmdPlan = %d, output:\n%s", code, out)
	}

	var p planOutput
	if err := json.Unmarshal([]byte(out), &p); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, out)
	}
	if p.Applied {
		t.Error("applied = true, want false")
	}
	if p.Instance != "torall" {
		t.Errorf("instance = %q, want torall", p.Instance)
	}
	if p.TorUser != "debian-tor" {
		t.Errorf("tor_user = %q, want debian-tor", p.TorUser)
	}
	if p.TorUID == 0 {
		t.Error("tor_uid = 0; the firewall must never exempt root")
	}
	if !strings.Contains(p.Torrc, "DataDirectory /var/lib/tor/torall") {
		t.Errorf("torrc does not contain the data directory:\n%s", p.Torrc)
	}
	if !strings.Contains(p.NFTables, "table inet torall") {
		t.Errorf("nftables does not contain the table:\n%s", p.NFTables)
	}

	for _, name := range []string{"torrc", "torall.nft", "steps.txt"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Errorf("missing generated file %s: %v", name, err)
		}
	}
}

func TestDoctorJSONMapping(t *testing.T) {
	r := doctor.Report{
		OS: "Test OS",
		Checks: []doctor.Check{
			{Name: "tor", Level: doctor.Pass, Detail: "ok"},
			{Name: "nftables", Level: doctor.Warn, Detail: "missing"},
			{Name: "user", Level: doctor.Fail, Detail: "no debian-tor"},
		},
	}

	out := makeDoctorOutput(r)
	if out.OS != "Test OS" {
		t.Errorf("os = %q", out.OS)
	}
	if out.Failed != 1 || out.Warnings != 1 {
		t.Errorf("failed=%d warnings=%d, want 1/1", out.Failed, out.Warnings)
	}
	if len(out.Checks) != 3 {
		t.Fatalf("checks = %d, want 3", len(out.Checks))
	}
	if out.Checks[2].Level != "FAIL" {
		t.Errorf("level = %q, want FAIL", out.Checks[2].Level)
	}
}

func TestLogsJSON(t *testing.T) {
	bin := t.TempDir()
	script := filepath.Join(bin, "journalctl")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf 'first\\nsecond\\n'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))

	code, out := captureStdout(t, func() int {
		return cmdLogs([]string{"--json"})
	})
	if code != 0 {
		t.Fatalf("cmdLogs = %d, output:\n%s", code, out)
	}

	var logs logsOutput
	if err := json.Unmarshal([]byte(out), &logs); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, out)
	}
	want := []string{"first", "second"}
	if len(logs.Lines) != len(want) {
		t.Fatalf("lines = %v, want %v", logs.Lines, want)
	}
	for i := range want {
		if logs.Lines[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, logs.Lines[i], want[i])
		}
	}
}

// fakeDaemon serves the ipc protocol with a tiny in-memory state machine.
type fakeDaemon struct {
	mu     sync.Mutex
	phase  state.Phase
	path   string
	cancel context.CancelFunc
	done   chan struct{}
}

func startFakeDaemon(t *testing.T, phase state.Phase) *fakeDaemon {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "control.sock")
	d := &fakeDaemon{phase: phase, path: path}

	ctx, cancel := context.WithCancel(context.Background())
	d.cancel = cancel
	d.done = make(chan struct{})
	ready := make(chan struct{})

	handler := func(_ context.Context, req ipc.Request) ipc.Response {
		d.mu.Lock()
		defer d.mu.Unlock()
		switch req.Command {
		case "on":
			d.phase = state.PhasePending
		case "confirm":
			d.phase = state.PhaseOn
		case "off":
			d.phase = state.PhaseOff
		}
		st := engine.Status{
			Phase:              d.phase,
			Instance:           "torall",
			TorActive:          d.phase == state.PhaseOn,
			FirewallPresent:    d.phase != state.PhaseOff,
			Protected:          d.phase != state.PhaseOff,
			ConfirmSecondsLeft: 60,
		}
		return ipc.Response{OK: true, Status: &st}
	}

	srv := &ipc.Server{Path: path, Handler: handler, AllowedUIDs: nil, Ready: ready}
	go func() {
		defer close(d.done)
		_ = srv.ListenAndServe(ctx)
	}()

	select {
	case <-ready:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("fake daemon did not start")
	}
	t.Cleanup(func() {
		cancel()
		select {
		case <-d.done:
		case <-time.After(2 * time.Second):
			t.Error("fake daemon did not stop")
		}
	})
	return d
}

func TestOnJSONFakeDaemon(t *testing.T) {
	t.Setenv("SSH_CONNECTION", "")
	t.Setenv("SSH_TTY", "")

	d := startFakeDaemon(t, state.PhaseOff)

	code, out := captureStdout(t, func() int {
		return cmdOn([]string{"--socket", d.path, "--dbus=none", "--json", "--yes"})
	})
	if code != 0 {
		t.Fatalf("cmdOn = %d, output:\n%s", code, out)
	}

	var st engine.Status
	if err := json.Unmarshal([]byte(out), &st); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, out)
	}
	if st.Phase != state.PhaseOn {
		t.Errorf("phase = %q, want %q", st.Phase, state.PhaseOn)
	}
	if !st.TorActive || !st.Protected {
		t.Errorf("status = %+v, want tor active and protected", st)
	}
}

func TestOffJSONFakeDaemon(t *testing.T) {
	d := startFakeDaemon(t, state.PhaseOn)

	code, out := captureStdout(t, func() int {
		return cmdOff([]string{"--socket", d.path, "--dbus=none", "--json"})
	})
	if code != 0 {
		t.Fatalf("cmdOff = %d, output:\n%s", code, out)
	}

	var st engine.Status
	if err := json.Unmarshal([]byte(out), &st); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, out)
	}
	if st.Phase != state.PhaseOff {
		t.Errorf("phase = %q, want %q", st.Phase, state.PhaseOff)
	}
}
