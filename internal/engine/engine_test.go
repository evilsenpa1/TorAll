package engine

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"torall/internal/config"
	"torall/internal/state"
)

type fakeTor struct {
	mu             sync.Mutex
	calls          []string
	active         bool
	blockBootstrap bool
	failEnsure     error
	failWrite      error
	failVerify     error
	failStart      error
	failBootstrap  error
	failStop       error
	failNewNym     error
	newNymCalls    int
}

func (f *fakeTor) append(call string) {
	f.mu.Lock()
	f.calls = append(f.calls, call)
	f.mu.Unlock()
}

func (f *fakeTor) EnsureInstance(context.Context) error {
	f.append("ensure")
	return f.failEnsure
}
func (f *fakeTor) WriteTorrc(context.Context, []byte) error {
	f.append("write")
	return f.failWrite
}
func (f *fakeTor) Verify(context.Context) error {
	f.append("verify")
	return f.failVerify
}
func (f *fakeTor) Start(context.Context) error {
	f.append("start")
	if f.failStart != nil {
		return f.failStart
	}
	f.mu.Lock()
	f.active = true
	f.mu.Unlock()
	return nil
}
func (f *fakeTor) Stop(context.Context) error {
	f.append("stop")
	f.mu.Lock()
	f.active = false
	f.mu.Unlock()
	return f.failStop
}
func (f *fakeTor) Active(context.Context) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.active, nil
}
func (f *fakeTor) WaitBootstrap(ctx context.Context, d time.Duration) error {
	f.append("bootstrap")
	if f.blockBootstrap {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(d):
		}
	}
	return f.failBootstrap
}
func (f *fakeTor) TorUID() uint32 { return 112 }

func (f *fakeTor) NewNym(context.Context) error {
	f.mu.Lock()
	f.newNymCalls++
	f.mu.Unlock()
	return f.failNewNym
}

func (f *fakeTor) newNymCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.newNymCalls
}

func (f *fakeTor) setActive(v bool) {
	f.mu.Lock()
	f.active = v
	f.mu.Unlock()
}

func (f *fakeTor) isActive() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.active
}

func (f *fakeTor) callList() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

type fakeFW struct {
	mu        sync.Mutex
	calls     []string
	present   bool
	failApply error
}

func (f *fakeFW) Apply(context.Context, []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "apply")
	if f.failApply != nil {
		return f.failApply
	}
	f.present = true
	return nil
}
func (f *fakeFW) Remove(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "remove")
	f.present = false
	return nil
}
func (f *fakeFW) Present(context.Context) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.present, nil
}
func (f *fakeFW) isPresent() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.present
}

func (f *fakeFW) callList() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

type fakeChecker struct {
	calls int
	err   error
}

func (c *fakeChecker) Run(context.Context) error {
	c.calls++
	return c.err
}

func testConfig() config.Config {
	c := config.Default()
	c.Instance = "test"
	return c
}

func startEngine(t *testing.T, tor *fakeTor, fw *fakeFW, chk *fakeChecker, dir string) *Engine {
	t.Helper()
	e := New(testConfig(), tor, fw, chk, state.Store{Dir: dir}, nil)
	e.ConfirmTimeout = 2 * time.Second
	e.ReconcileEvery = 20 * time.Millisecond
	e.BootstrapTimeout = time.Second
	return e
}

func waitPhase(t *testing.T, e *Engine, want state.Phase, timeout time.Duration) Status {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		st := e.Status(context.Background())
		if st.Phase == want {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("phase = %s, want %s (last error %q)", st.Phase, want, st.LastError)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestTurnOnConfirmOff(t *testing.T) {
	tor := &fakeTor{}
	fw := &fakeFW{}
	chk := &fakeChecker{}
	e := startEngine(t, tor, fw, chk, t.TempDir())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	st, err := e.TurnOn(ctx, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if st.Phase != state.PhaseArming {
		t.Fatalf("TurnOn phase = %s, want arming", st.Phase)
	}

	st = waitPhase(t, e, state.PhasePending, 2*time.Second)
	if st.ConfirmSecondsLeft <= 0 {
		t.Fatalf("ConfirmSecondsLeft = %d", st.ConfirmSecondsLeft)
	}
	if !fw.isPresent() {
		t.Fatal("firewall is not present")
	}
	if !tor.isActive() {
		t.Fatal("tor is not active")
	}
	if chk.calls != 1 {
		t.Fatalf("checker calls = %d, want 1", chk.calls)
	}

	wantTor := []string{"ensure", "write", "verify", "start", "bootstrap"}
	if !hasSubsequence(tor.callList(), wantTor) {
		t.Fatalf("tor calls = %v, want subsequence %v", tor.callList(), wantTor)
	}
	if !hasSubsequence(fw.callList(), []string{"apply"}) {
		t.Fatalf("firewall calls = %v, want apply", fw.callList())
	}

	if _, err := e.Confirm(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitPhase(t, e, state.PhaseOn, time.Second)
	if st.LastError != "" {
		t.Fatalf("unexpected error: %s", st.LastError)
	}

	if _, err := e.TurnOff(ctx); err != nil {
		t.Fatal(err)
	}
	st = waitPhase(t, e, state.PhaseOff, time.Second)
	if st.Phase != state.PhaseOff {
		t.Fatalf("phase = %s, want off", st.Phase)
	}
	if fw.isPresent() || tor.isActive() {
		t.Fatal("turn off left state behind")
	}
}

func TestTurnOnFailsAtBootstrap(t *testing.T) {
	tor := &fakeTor{failBootstrap: errors.New("no network")}
	fw := &fakeFW{}
	e := startEngine(t, tor, fw, &fakeChecker{}, t.TempDir())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	if _, err := e.TurnOn(ctx, false, false); err != nil {
		t.Fatal(err)
	}

	st := waitPhase(t, e, state.PhaseError, 2*time.Second)
	if st.LastError == "" {
		t.Fatal("expected an error message")
	}
	if fw.isPresent() || tor.isActive() {
		t.Fatal("failed enable did not roll back")
	}
}

func TestConfirmTimeoutRollsBack(t *testing.T) {
	tor := &fakeTor{}
	fw := &fakeFW{}
	e := startEngine(t, tor, fw, &fakeChecker{}, t.TempDir())
	e.ConfirmTimeout = 80 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	if _, err := e.TurnOn(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, e, state.PhasePending, time.Second)
	waitPhase(t, e, state.PhaseOff, 2*time.Second)

	if fw.isPresent() || tor.isActive() {
		t.Fatal("timeout did not roll back")
	}
}

func TestPendingTorDiesRollsBack(t *testing.T) {
	tor := &fakeTor{}
	fw := &fakeFW{}
	e := startEngine(t, tor, fw, &fakeChecker{}, t.TempDir())
	e.ConfirmTimeout = 5 * time.Second

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	if _, err := e.TurnOn(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, e, state.PhasePending, time.Second)

	tor.setActive(false)
	st := waitPhase(t, e, state.PhaseOff, 2*time.Second)
	if st.Phase != state.PhaseOff {
		t.Fatalf("phase = %s, want off", st.Phase)
	}
	if fw.isPresent() {
		t.Fatal("pending rollback left the firewall in place")
	}
}

func TestNewCircuit(t *testing.T) {
	tor := &fakeTor{}
	fw := &fakeFW{}
	e := startEngine(t, tor, fw, &fakeChecker{}, t.TempDir())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	if _, err := e.NewCircuit(ctx); err == nil {
		t.Fatal("NewCircuit() on OFF = nil, want error")
	}

	if _, err := e.TurnOn(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, e, state.PhasePending, time.Second)
	if _, err := e.Confirm(ctx); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, e, state.PhaseOn, time.Second)

	if _, err := e.NewCircuit(ctx); err != nil {
		t.Fatalf("NewCircuit() = %v", err)
	}
	if got := tor.newNymCount(); got != 1 {
		t.Fatalf("NewNym calls = %d, want 1", got)
	}

	if _, err := e.NewCircuit(ctx); !errors.Is(err, ErrNewNymCooldown) {
		t.Fatalf("second NewCircuit() = %v, want cooldown", err)
	}

	e.mu.Lock()
	e.lastNewNym = time.Now().Add(-NewNymCooldown - time.Second)
	e.mu.Unlock()
	if _, err := e.NewCircuit(ctx); err != nil {
		t.Fatalf("NewCircuit() after cooldown = %v", err)
	}
	if got := tor.newNymCount(); got != 2 {
		t.Fatalf("NewNym calls = %d, want 2", got)
	}

	if _, err := e.TurnOff(ctx); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, e, state.PhaseOff, time.Second)
	if _, err := e.NewCircuit(ctx); err == nil {
		t.Fatal("NewCircuit() after TurnOff = nil, want error")
	}
}

func TestRemoteRefused(t *testing.T) {
	e := startEngine(t, &fakeTor{}, &fakeFW{}, &fakeChecker{}, t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	if _, err := e.TurnOn(ctx, true, false); !errors.Is(err, ErrRemote) {
		t.Fatalf("TurnOn error = %v, want ErrRemote", err)
	}
	if e.Status(ctx).Phase != state.PhaseOff {
		t.Fatal("remote refusal changed the state")
	}
}

func TestTurnOffDuringArming(t *testing.T) {
	tor := &fakeTor{blockBootstrap: true}
	fw := &fakeFW{}
	e := startEngine(t, tor, fw, &fakeChecker{}, t.TempDir())
	e.BootstrapTimeout = time.Minute

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	if _, err := e.TurnOn(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	// Wait until the firewall is applied and Tor is starting.
	deadline := time.Now().Add(time.Second)
	for !fw.isPresent() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !fw.isPresent() {
		t.Fatal("firewall was not applied before arming")
	}

	if _, err := e.TurnOff(ctx); err != nil {
		t.Fatal(err)
	}
	st := waitPhase(t, e, state.PhaseOff, 2*time.Second)
	if st.Phase != state.PhaseOff {
		t.Fatalf("phase = %s, want off", st.Phase)
	}
	if fw.isPresent() || tor.isActive() {
		t.Fatal("cancel during arming left state behind")
	}
}

func TestReconcileTorDownAndBack(t *testing.T) {
	tor := &fakeTor{}
	fw := &fakeFW{}
	e := startEngine(t, tor, fw, &fakeChecker{}, t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	if _, err := e.TurnOn(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, e, state.PhasePending, time.Second)
	if _, err := e.Confirm(ctx); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, e, state.PhaseOn, time.Second)

	tor.setActive(false)
	waitPhase(t, e, state.PhaseDegraded, time.Second)
	if !fw.isPresent() {
		t.Fatal("degraded state must keep the firewall")
	}

	tor.setActive(true)
	waitPhase(t, e, state.PhaseOn, time.Second)
}

func TestReconcileReappliesFirewall(t *testing.T) {
	tor := &fakeTor{}
	fw := &fakeFW{}
	e := startEngine(t, tor, fw, &fakeChecker{}, t.TempDir())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	if _, err := e.TurnOn(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, e, state.PhasePending, time.Second)
	if _, err := e.Confirm(ctx); err != nil {
		t.Fatal(err)
	}
	waitPhase(t, e, state.PhaseOn, time.Second)

	fw.mu.Lock()
	fw.present = false
	fw.mu.Unlock()

	deadline := time.Now().Add(time.Second)
	for !fw.isPresent() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !fw.isPresent() {
		t.Fatal("reconcile did not reapply the firewall")
	}
}

func TestRecoveryKeepsOnState(t *testing.T) {
	dir := t.TempDir()
	store := state.Store{Dir: dir}
	if err := store.Save(state.Snapshot{
		Phase:           state.PhaseOn,
		Since:           time.Now().Add(-time.Minute),
		FirewallApplied: true,
		TorStarted:      true,
	}); err != nil {
		t.Fatal(err)
	}

	tor := &fakeTor{active: true}
	fw := &fakeFW{present: true}
	e := startEngine(t, tor, fw, &fakeChecker{}, dir)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	if st := e.Status(ctx); st.Phase != state.PhaseOn {
		t.Fatalf("phase = %s, want on", st.Phase)
	}
	if !fw.isPresent() {
		t.Fatal("recovery removed the firewall")
	}
}

func TestRecoveryNewBootClearsState(t *testing.T) {
	dir := t.TempDir()
	store := state.Store{Dir: dir}
	if err := store.Save(state.Snapshot{
		Phase:           state.PhaseOn,
		Since:           time.Now(),
		FirewallApplied: true,
		TorStarted:      true,
		BootID:          "old-boot",
	}); err != nil {
		t.Fatal(err)
	}

	fw := &fakeFW{present: true}
	tor := &fakeTor{active: true}
	e := startEngine(t, tor, fw, &fakeChecker{}, dir)
	e.BootID = "new-boot"

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	if st := e.Status(ctx); st.Phase != state.PhaseOff {
		t.Fatalf("phase = %s, want off after a new boot", st.Phase)
	}
	if fw.isPresent() || tor.isActive() {
		t.Fatal("new boot did not clean up runtime state")
	}
}

func TestRecoveryArmingWithTableStaysDegraded(t *testing.T) {
	dir := t.TempDir()
	store := state.Store{Dir: dir}
	if err := store.Save(state.Snapshot{
		Phase:           state.PhaseArming,
		Since:           time.Now(),
		FirewallApplied: true,
	}); err != nil {
		t.Fatal(err)
	}

	tor := &fakeTor{}
	fw := &fakeFW{present: true}
	e := startEngine(t, tor, fw, &fakeChecker{}, dir)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	if st := e.Status(ctx); st.Phase != state.PhaseDegraded {
		t.Fatalf("phase = %s, want degraded", st.Phase)
	}
	if !fw.isPresent() {
		t.Fatal("fail-closed recovery removed the firewall")
	}
}

func TestRecoveryErrorWithTableStaysDegraded(t *testing.T) {
	dir := t.TempDir()
	store := state.Store{Dir: dir}
	if err := store.Save(state.Snapshot{
		Phase:           state.PhaseError,
		Since:           time.Now(),
		LastError:       "previous failure",
		FirewallApplied: true,
	}); err != nil {
		t.Fatal(err)
	}

	fw := &fakeFW{present: true}
	e := startEngine(t, &fakeTor{}, fw, &fakeChecker{}, dir)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	if st := e.Status(ctx); st.Phase != state.PhaseDegraded {
		t.Fatalf("phase = %s, want degraded", st.Phase)
	}
	if !fw.isPresent() {
		t.Fatal("fail-closed recovery removed the firewall")
	}
}

func TestRecoveryOffCleansLeftovers(t *testing.T) {
	dir := t.TempDir()
	tor := &fakeTor{active: true}
	fw := &fakeFW{present: true}
	e := startEngine(t, tor, fw, &fakeChecker{}, dir)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	if st := e.Status(ctx); st.Phase != state.PhaseOff {
		t.Fatalf("phase = %s, want off", st.Phase)
	}
	if fw.isPresent() || tor.isActive() {
		t.Fatal("off recovery left state behind")
	}
}

func TestFirewallFailureRollsBack(t *testing.T) {
	tor := &fakeTor{}
	fw := &fakeFW{failApply: errors.New("nft failed")}
	e := startEngine(t, tor, fw, &fakeChecker{}, t.TempDir())

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer e.Close()

	if _, err := e.TurnOn(ctx, false, false); err != nil {
		t.Fatal(err)
	}
	st := waitPhase(t, e, state.PhaseError, 2*time.Second)
	if st.LastError == "" {
		t.Fatal("expected an error message")
	}
	if tor.isActive() {
		t.Fatal("tor must not be started when the firewall failed")
	}
}

func hasSubsequence(haystack, needle []string) bool {
	i := 0
	for _, v := range haystack {
		if i < len(needle) && v == needle[i] {
			i++
		}
	}
	return i == len(needle)
}
