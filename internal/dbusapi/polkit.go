package dbusapi

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// Polkit authorizes a caller through pkcheck. This keeps the daemon free of a
// second D-Bus dependency and lets polkit use the user's authentication agent.
type Polkit struct {
	Path     string
	Action   string
	CacheTTL time.Duration
	mu       sync.Mutex
	cache    map[string]time.Time
}

// NewPolkit returns a polkit authorizer with sane defaults.
func NewPolkit() *Polkit {
	return &Polkit{
		Path:     "pkcheck",
		Action:   ActionID,
		CacheTTL: 30 * time.Second,
		cache:    make(map[string]time.Time),
	}
}

// Authorize checks the org.torall.control action for the given bus name.
func (p *Polkit) Authorize(ctx context.Context, sender string, interactive bool) error {
	if sender == "" {
		return errors.New("empty D-Bus sender")
	}
	if p.cached(sender) {
		return nil
	}

	path := p.Path
	if path == "" {
		path = "pkcheck"
	}
	action := p.Action
	if action == "" {
		action = ActionID
	}

	args := []string{"--action-id", action, "--system-bus-name", sender}
	if interactive {
		args = append(args, "--allow-user-interaction")
	}

	cmd := exec.CommandContext(ctx, path, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		var exit *exec.ExitError
		code := -1
		if errors.As(err, &exit) {
			code = exit.ExitCode()
		}
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("polkit denied (pkcheck exit %d): %s", code, msg)
	}

	p.store(sender)
	return nil
}

func (p *Polkit) cached(sender string) bool {
	ttl := p.ttl()
	if ttl <= 0 {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	exp, ok := p.cache[sender]
	if !ok {
		return false
	}
	if time.Now().After(exp) {
		delete(p.cache, sender)
		return false
	}
	return true
}

func (p *Polkit) store(sender string) {
	ttl := p.ttl()
	if ttl <= 0 {
		return
	}
	p.mu.Lock()
	if p.cache == nil {
		p.cache = make(map[string]time.Time)
	}
	p.cache[sender] = time.Now().Add(ttl)
	p.mu.Unlock()
}

func (p *Polkit) ttl() time.Duration {
	if p.CacheTTL == 0 {
		return 30 * time.Second
	}
	return p.CacheTTL
}
