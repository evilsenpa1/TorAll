// Package engine implements the TorAll state machine.
//
// Invariants:
//   - traffic is blocked before Tor starts (fail-closed);
//   - ON is reported only after bootstrap and leak checks;
//   - OFF always stops the unit and removes the table, even if Tor died;
//   - persistent state is written before and after every transition.
package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"torall/internal/config"
	"torall/internal/firewall"
	"torall/internal/state"
	"torall/internal/torrc"
)

// Tor is the subset of the Tor controller the engine needs.
type Tor interface {
	EnsureInstance(context.Context) error
	WriteTorrc(context.Context, []byte) error
	Verify(context.Context) error
	Start(context.Context) error
	Stop(context.Context) error
	Active(context.Context) (bool, error)
	WaitBootstrap(context.Context, time.Duration) error
	TorUID() uint32
	NewNym(context.Context) error
}

// Firewall is the subset of nftables management the engine needs.
type Firewall interface {
	Apply(context.Context, []byte) error
	Remove(context.Context) error
	Present(context.Context) (bool, error)
}

// Checker runs post-enable leak checks.
type Checker interface {
	Run(context.Context) error
}

var (
	ErrBusy           = errors.New("another operation is in progress")
	ErrRemote         = errors.New("refusing to enable over a remote session without --allow-remote")
	ErrNotPending     = errors.New("no confirmation is pending")
	ErrNewNymCooldown = errors.New("new circuit requested too recently")
)

// NewNymCooldown mirrors Tor's own rate limit for SIGNAL NEWNYM.
const NewNymCooldown = 10 * time.Second

// Status is returned to clients.
type Status struct {
	Phase              state.Phase `json:"phase"`
	Since              time.Time   `json:"since"`
	ConfirmDeadline    time.Time   `json:"confirm_deadline,omitempty"`
	ConfirmSecondsLeft int         `json:"confirm_seconds_left,omitempty"`
	LastError          string      `json:"last_error,omitempty"`
	TorActive          bool        `json:"tor_active"`
	FirewallPresent    bool        `json:"firewall_present"`
	Protected          bool        `json:"protected"`
	Instance           string      `json:"instance"`
	TransPort          int         `json:"trans_port"`
	DNSPort            int         `json:"dns_port"`
}

// Engine owns the shield state.
type Engine struct {
	cfg    config.Config
	tor    Tor
	fw     Firewall
	checks Checker
	store  state.Store
	log    *slog.Logger
	clock  func() time.Time
	// BootID is read from /proc; tests override it.
	BootID string

	ConfirmTimeout   time.Duration
	ReconcileEvery   time.Duration
	BootstrapTimeout time.Duration

	mu         sync.Mutex
	snap       state.Snapshot
	timer      *time.Timer
	stopping   bool
	lastNewNym time.Time
	opCancel   context.CancelFunc
	opDone     chan struct{}
	baseCtx    context.Context
	cancelRun  context.CancelFunc
}

// New builds an engine. It does not read or write state until Start.
func New(cfg config.Config, tor Tor, fw Firewall, checks Checker, store state.Store, log *slog.Logger) *Engine {
	if log == nil {
		log = slog.Default()
	}
	return &Engine{
		cfg:              cfg,
		tor:              tor,
		fw:               fw,
		checks:           checks,
		store:            store,
		log:              log,
		clock:            time.Now,
		BootID:           readBootID(),
		ConfirmTimeout:   60 * time.Second,
		ReconcileEvery:   5 * time.Second,
		BootstrapTimeout: 120 * time.Second,
	}
}

// Start loads persisted state, reconciles it, and starts the loop.
func (e *Engine) Start(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)

	e.mu.Lock()
	e.baseCtx = runCtx
	e.cancelRun = cancel
	e.mu.Unlock()

	if err := e.recover(runCtx); err != nil {
		e.log.Error("state recovery failed", "err", err)
	}
	go e.loop(runCtx)
	return nil
}

// Close stops the reconcile loop and the active operation. It never changes
// firewall state: a crashing or stopping daemon must not silently open traffic.
func (e *Engine) Close() {
	e.mu.Lock()
	if e.timer != nil {
		e.timer.Stop()
		e.timer = nil
	}
	if e.opCancel != nil {
		e.opCancel()
	}
	if e.cancelRun != nil {
		e.cancelRun()
	}
	e.mu.Unlock()
}

// Status returns the persisted state plus live Tor/firewall facts.
func (e *Engine) Status(ctx context.Context) Status {
	e.mu.Lock()
	s := e.statusLocked()
	e.mu.Unlock()

	checkCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	if active, err := e.tor.Active(checkCtx); err == nil {
		s.TorActive = active
	}
	if present, err := e.fw.Present(checkCtx); err == nil {
		s.FirewallPresent = present
		// "Protected" means no direct leaks: the firewall table is loaded.
		// It does not mean that Tor is reachable; check TorActive for that.
		s.Protected = present
	}
	return s
}

// TurnOn starts the enable operation and returns immediately with ARMING.
// Clients poll Status and then either Confirm or TurnOff.
func (e *Engine) TurnOn(ctx context.Context, remote, allowRemote bool) (Status, error) {
	if remote && !allowRemote {
		return e.Status(ctx), ErrRemote
	}

	e.mu.Lock()
	if e.stopping || e.opCancel != nil {
		s := e.statusLocked()
		e.mu.Unlock()
		return s, ErrBusy
	}
	switch e.snap.Phase {
	case state.PhaseOn, state.PhasePending, state.PhaseArming:
		s := e.statusLocked()
		e.mu.Unlock()
		return s, ErrBusy
	}

	e.setPhaseLocked(state.PhaseArming, "")
	e.saveLocked()

	base := e.baseCtx
	if base == nil {
		base = context.Background()
	}
	opCtx, cancel := context.WithCancel(base)
	done := make(chan struct{})
	e.opCancel = cancel
	e.opDone = done
	s := e.statusLocked()
	e.mu.Unlock()

	go e.bringUp(opCtx, done)
	return s, nil
}

// Confirm moves PENDING_CONFIRM to ON.
func (e *Engine) Confirm(ctx context.Context) (Status, error) {
	e.mu.Lock()
	if e.snap.Phase != state.PhasePending {
		s := e.statusLocked()
		e.mu.Unlock()
		return s, ErrNotPending
	}
	if !e.now().Before(e.snap.ConfirmDeadline) {
		e.mu.Unlock()
		e.expireConfirm()
		return e.Status(ctx), ErrNotPending
	}
	if e.timer != nil {
		e.timer.Stop()
		e.timer = nil
	}
	e.snap.Phase = state.PhaseOn
	e.snap.Since = e.now()
	e.snap.ConfirmDeadline = time.Time{}
	e.snap.LastError = ""
	e.saveLocked()
	s := e.statusLocked()
	e.mu.Unlock()
	return s, nil
}

// NewCircuit asks Tor for fresh circuits. Existing connections keep their
// current circuits; only new streams use the new ones. This never changes the
// shield state.
func (e *Engine) NewCircuit(ctx context.Context) (Status, error) {
	e.mu.Lock()
	phase := e.snap.Phase
	last := e.lastNewNym
	if phase != state.PhaseOn && phase != state.PhasePending && phase != state.PhaseDegraded {
		s := e.statusLocked()
		e.mu.Unlock()
		return s, errors.New("shield is off; turn it on first")
	}
	if !last.IsZero() {
		if left := NewNymCooldown - e.now().Sub(last); left > 0 {
			s := e.statusLocked()
			e.mu.Unlock()
			secs := int(left.Round(time.Second) / time.Second)
			if secs < 1 {
				secs = 1
			}
			return s, fmt.Errorf("%w: wait %ds", ErrNewNymCooldown, secs)
		}
	}
	e.mu.Unlock()

	active, err := e.tor.Active(ctx)
	if err != nil {
		return e.Status(ctx), fmt.Errorf("check tor: %w", err)
	}
	if !active {
		return e.Status(ctx), errors.New("tor is not active; turn the shield on first")
	}
	if err := e.tor.NewNym(ctx); err != nil {
		return e.Status(ctx), err
	}

	e.mu.Lock()
	e.lastNewNym = e.now()
	e.mu.Unlock()
	e.log.Info("requested new Tor circuits")
	return e.Status(ctx), nil
}

// TurnOff cancels any running operation, stops Tor and removes the firewall.
func (e *Engine) TurnOff(ctx context.Context) (Status, error) {
	e.mu.Lock()
	if e.timer != nil {
		e.timer.Stop()
		e.timer = nil
	}
	e.stopping = true
	cancel := e.opCancel
	done := e.opDone
	e.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			e.log.Warn("enable operation did not stop in time; cleaning up anyway")
		}
	}

	err := e.rollback(ctx)

	e.mu.Lock()
	e.stopping = false
	e.snap.Since = e.now()
	e.snap.Updated = e.now()
	e.snap.ConfirmDeadline = time.Time{}
	e.snap.FirewallApplied = false
	e.snap.TorStarted = false
	if err != nil {
		e.snap.Phase = state.PhaseError
		e.snap.LastError = err.Error()
	} else {
		e.snap.Phase = state.PhaseOff
		e.snap.LastError = ""
	}
	e.saveLocked()
	s := e.statusLocked()
	e.mu.Unlock()

	if err != nil {
		return s, fmt.Errorf("turn off: %w", err)
	}
	return s, nil
}

func (e *Engine) bringUp(ctx context.Context, done chan struct{}) {
	defer close(done)
	defer func() {
		e.mu.Lock()
		e.opCancel = nil
		e.opDone = nil
		e.mu.Unlock()
	}()

	err := e.doBringUp(ctx)
	if err != nil {
		if ctx.Err() != nil {
			e.log.Info("enable canceled", "err", err)
		} else {
			e.log.Error("enable failed", "err", err)
		}

		_ = e.rollback(context.Background())

		e.mu.Lock()
		if !e.stopping && e.snap.Phase == state.PhaseArming {
			e.snap.FirewallApplied = false
			e.snap.TorStarted = false
			e.setPhaseLocked(state.PhaseError, err.Error())
			e.saveLocked()
		}
		e.mu.Unlock()
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	if e.stopping || e.snap.Phase != state.PhaseArming {
		return
	}

	e.snap.Phase = state.PhasePending
	e.snap.Since = e.now()
	e.snap.ConfirmDeadline = e.now().Add(e.ConfirmTimeout)
	e.snap.LastError = ""
	e.saveLocked()
	e.armTimerLocked(e.ConfirmTimeout)
}

func (e *Engine) doBringUp(ctx context.Context) error {
	if err := e.tor.EnsureInstance(ctx); err != nil {
		return fmt.Errorf("prepare instance: %w", err)
	}

	content, err := torrc.Render(torrc.Options{
		Instance:       e.cfg.Instance,
		DataDir:        e.cfg.DataDir(),
		CookiePath:     e.cfg.CookiePath(),
		TransPort:      e.cfg.TransPort,
		DNSPort:        e.cfg.DNSPort,
		ControlPort:    e.cfg.ControlPort,
		VirtualNetwork: e.cfg.VirtualNetwork,
	})
	if err != nil {
		return fmt.Errorf("render torrc: %w", err)
	}
	if err := e.tor.WriteTorrc(ctx, content); err != nil {
		return fmt.Errorf("write torrc: %w", err)
	}
	if err := e.tor.Verify(ctx); err != nil {
		return fmt.Errorf("verify torrc: %w", err)
	}

	// Block first, then start Tor. From this point traffic cannot leak.
	if err := e.applyRules(ctx); err != nil {
		return fmt.Errorf("apply firewall: %w", err)
	}
	e.markApplied(true, false)

	if err := e.tor.Start(ctx); err != nil {
		return fmt.Errorf("start tor: %w", err)
	}
	e.markApplied(true, true)

	if err := e.tor.WaitBootstrap(ctx, e.BootstrapTimeout); err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}
	if err := e.checks.Run(ctx); err != nil {
		return fmt.Errorf("leak checks: %w", err)
	}
	return nil
}

func (e *Engine) applyRules(ctx context.Context) error {
	rules, err := firewall.Render(firewall.Options{
		TorUID:    e.tor.TorUID(),
		TransPort: e.cfg.TransPort,
		DNSPort:   e.cfg.DNSPort,
		AllowLAN:  e.cfg.AllowLAN,
	})
	if err != nil {
		return err
	}
	return e.fw.Apply(ctx, rules)
}

func (e *Engine) rollback(ctx context.Context) error {
	cleanupCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var errs []string
	if err := e.tor.Stop(cleanupCtx); err != nil {
		errs = append(errs, err.Error())
	}
	if err := e.fw.Remove(cleanupCtx); err != nil {
		errs = append(errs, err.Error())
	}
	_ = ctx
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

func (e *Engine) recover(ctx context.Context) error {
	snap, err := e.store.Load()
	if err != nil {
		e.log.Warn("cannot load state; starting from OFF", "err", err)
	}
	if snap.Since.IsZero() {
		snap.Since = e.now()
	}

	if snap.BootID != "" && e.BootID != "" && snap.BootID != e.BootID {
		e.log.Info("new boot detected; clearing the previous shield state")
		_ = e.rollback(ctx)
		e.mu.Lock()
		e.snap = state.Snapshot{Phase: state.PhaseOff, Since: e.now(), BootID: e.BootID}
		e.saveLocked()
		e.mu.Unlock()
		return nil
	}

	e.mu.Lock()
	e.snap = snap
	e.mu.Unlock()

	switch snap.Phase {
	case state.PhaseOn, state.PhaseDegraded:
		e.log.Info("recovering shield state", "phase", snap.Phase)
		e.reconcileOnce(ctx)
	case state.PhasePending:
		if snap.ConfirmDeadline.IsZero() || !e.now().Before(snap.ConfirmDeadline) {
			e.log.Warn("pending confirmation expired during restart; rolling back")
			_ = e.rollback(ctx)
			e.setPhase(state.PhaseOff, "")
			return nil
		}
		e.mu.Lock()
		e.armTimerLocked(snap.ConfirmDeadline.Sub(e.now()))
		e.mu.Unlock()
		e.reconcileOnce(ctx)
	case state.PhaseArming:
		present, perr := e.fw.Present(ctx)
		if perr == nil && present {
			// Fail-closed: keep the table, report a degraded state.
			e.setPhase(state.PhaseDegraded, "daemon restarted while arming; traffic stays blocked")
		} else {
			_ = e.rollback(ctx)
			e.setPhase(state.PhaseOff, "")
		}
	case state.PhaseError:
		if snap.LastError != "" {
			e.log.Warn("previous error state", "err", snap.LastError)
		}
		// Fail-closed: if a firewall survived a crash, keep it and let the
		// user turn it off explicitly.
		if present, err := e.fw.Present(ctx); err == nil && present {
			e.setPhase(state.PhaseDegraded, "recovered from error with firewall still present: "+snap.LastError)
		} else {
			_ = e.rollback(ctx)
			e.setPhase(state.PhaseOff, "")
		}

	default: // off
		_ = e.rollback(ctx)
		e.setPhase(state.PhaseOff, "")
	}
	return nil
}

func (e *Engine) loop(ctx context.Context) {
	ticker := time.NewTicker(e.ReconcileEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.reconcileOnce(ctx)
		}
	}
}

func (e *Engine) reconcileOnce(ctx context.Context) {
	e.mu.Lock()
	phase := e.snap.Phase
	deadline := e.snap.ConfirmDeadline
	stopping := e.stopping
	e.mu.Unlock()

	if stopping {
		return
	}

	switch phase {
	case state.PhasePending:
		if !e.now().Before(deadline) {
			e.expireConfirm()
			return
		}
		// The user has not confirmed yet, so the shield must still be intact.
		present, err := e.fw.Present(ctx)
		if err != nil {
			e.log.Error("inspect firewall during confirmation", "err", err)
			return
		}
		if !present {
			if err := e.applyRules(ctx); err != nil {
				e.log.Error("reapply firewall during confirmation", "err", err)
				_ = e.rollback(ctx)
				e.setPhase(state.PhaseError, "lost firewall before confirmation: "+err.Error())
				return
			}
			e.log.Warn("firewall table disappeared; reapplied during confirmation")
		}
		if active, err := e.tor.Active(ctx); err == nil && !active {
			e.log.Warn("tor died before confirmation; rolling back")
			_ = e.rollback(ctx)
			e.setPhase(state.PhaseOff, "tor died before confirmation")
		}

	case state.PhaseOn, state.PhaseDegraded:
		present, perr := e.fw.Present(ctx)
		if perr != nil {
			e.log.Error("inspect firewall", "err", perr)
			e.setPhase(state.PhaseDegraded, "cannot inspect firewall: "+perr.Error())
			return
		}
		if !present {
			if err := e.applyRules(ctx); err != nil {
				e.log.Error("firewall table disappeared and could not be reapplied", "err", err)
				e.setPhase(state.PhaseDegraded, "firewall table missing: "+err.Error())
				return
			}
			e.log.Warn("firewall table disappeared; reapplied")
			present = true
		}

		active, aerr := e.tor.Active(ctx)
		if aerr != nil {
			e.log.Error("inspect tor unit", "err", aerr)
			e.setPhase(state.PhaseDegraded, "cannot inspect tor unit: "+aerr.Error())
			return
		}
		if !active {
			e.setPhase(state.PhaseDegraded, "tor unit is not active; traffic is blocked")
			return
		}
		if present && active {
			e.setPhase(state.PhaseOn, "")
		}

	case state.PhaseOff, state.PhaseError:
		// Cleanup leftovers from a crash, but never while an operation runs.
		e.mu.Lock()
		busy := e.opCancel != nil
		e.mu.Unlock()
		if busy {
			return
		}
		if present, err := e.fw.Present(ctx); err == nil && present {
			if err := e.fw.Remove(ctx); err != nil {
				e.log.Error("remove leftover firewall", "err", err)
			}
		}
		if active, err := e.tor.Active(ctx); err == nil && active {
			if err := e.tor.Stop(ctx); err != nil {
				e.log.Error("stop leftover tor unit", "err", err)
			}
		}
	}
}

func (e *Engine) expireConfirm() {
	e.mu.Lock()
	if e.snap.Phase != state.PhasePending || e.now().Before(e.snap.ConfirmDeadline) {
		e.mu.Unlock()
		return
	}
	e.mu.Unlock()

	e.log.Warn("confirmation expired; rolling back")
	if err := e.rollback(context.Background()); err != nil {
		e.log.Error("rollback after expired confirmation", "err", err)
		e.setPhase(state.PhaseError, "confirmation expired; rollback failed: "+err.Error())
		return
	}
	e.setPhase(state.PhaseOff, "confirmation expired; shield was turned off")
}

func (e *Engine) armTimerLocked(d time.Duration) {
	if e.timer != nil {
		e.timer.Stop()
	}
	if d < 0 {
		d = 0
	}
	e.timer = time.AfterFunc(d, e.expireConfirm)
}

func (e *Engine) markApplied(fwApplied, torStarted bool) {
	e.mu.Lock()
	e.snap.FirewallApplied = fwApplied
	e.snap.TorStarted = torStarted
	e.snap.Updated = e.now()
	e.saveLocked()
	e.mu.Unlock()
}

func (e *Engine) setLastError(msg string) {
	e.mu.Lock()
	e.snap.LastError = msg
	e.snap.Updated = e.now()
	e.saveLocked()
	e.mu.Unlock()
}

func (e *Engine) setPhase(phase state.Phase, errText string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.setPhaseLocked(phase, errText)
	e.saveLocked()
}

func (e *Engine) setPhaseLocked(phase state.Phase, errText string) {
	if e.snap.Phase == phase && e.snap.LastError == errText {
		return
	}
	e.snap.Phase = phase
	e.snap.Since = e.now()
	e.snap.Updated = e.now()
	e.snap.LastError = errText
	switch phase {
	case state.PhaseOff, state.PhaseError:
		e.snap.ConfirmDeadline = time.Time{}
	}
	if phase == state.PhaseOff {
		e.snap.FirewallApplied = false
		e.snap.TorStarted = false
	}
}

func (e *Engine) saveLocked() {
	if e.BootID != "" {
		e.snap.BootID = e.BootID
	}
	if err := e.store.Save(e.snap); err != nil {
		e.log.Error("save state", "err", err)
	}
}

func (e *Engine) statusLocked() Status {
	s := Status{
		Phase:           e.snap.Phase,
		Since:           e.snap.Since,
		ConfirmDeadline: e.snap.ConfirmDeadline,
		LastError:       e.snap.LastError,
		Instance:        e.cfg.Instance,
		TransPort:       e.cfg.TransPort,
		DNSPort:         e.cfg.DNSPort,
	}
	if e.snap.Phase == state.PhasePending {
		left := e.snap.ConfirmDeadline.Sub(e.now())
		if left > 0 {
			s.ConfirmSecondsLeft = int(left.Seconds())
		}
	}
	return s
}

func (e *Engine) now() time.Time {
	if e.clock != nil {
		return e.clock()
	}
	return time.Now()
}

func readBootID() string {
	b, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
