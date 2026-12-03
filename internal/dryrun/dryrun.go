// Package dryrun provides in-memory implementations for `toralld --dry-run`.
//
// The dry-run daemon exercises the full state machine and CLI over a real Unix
// socket, but touches neither nftables, systemd nor /etc. It is safe to run
// without root.
package dryrun

import (
	"context"
	"sync"
	"time"
)

// UID is a harmless preview uid (nobody), never root.
const UID uint32 = 65534

// Tor is a fake Tor controller.
type Tor struct {
	mu     sync.Mutex
	active bool
}

func (t *Tor) EnsureInstance(context.Context) error               { return nil }
func (t *Tor) WriteTorrc(context.Context, []byte) error           { return nil }
func (t *Tor) Verify(context.Context) error                       { return nil }
func (t *Tor) WaitBootstrap(context.Context, time.Duration) error { return nil }
func (t *Tor) TorUID() uint32                                     { return UID }
func (t *Tor) NewNym(context.Context) error                       { return nil }

func (t *Tor) Start(context.Context) error {
	t.mu.Lock()
	t.active = true
	t.mu.Unlock()
	return nil
}

func (t *Tor) Stop(context.Context) error {
	t.mu.Lock()
	t.active = false
	t.mu.Unlock()
	return nil
}

func (t *Tor) Active(context.Context) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.active, nil
}

// Firewall is a fake nftables manager.
type Firewall struct {
	mu      sync.Mutex
	present bool
}

func (f *Firewall) Apply(context.Context, []byte) error {
	f.mu.Lock()
	f.present = true
	f.mu.Unlock()
	return nil
}

func (f *Firewall) Remove(context.Context) error {
	f.mu.Lock()
	f.present = false
	f.mu.Unlock()
	return nil
}

func (f *Firewall) Present(context.Context) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.present, nil
}

// Checker always passes.
type Checker struct{}

func (Checker) Run(context.Context) error { return nil }
