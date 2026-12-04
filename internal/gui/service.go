// Package gui contains the backend logic of the TorAll desktop UI.
//
// It has no Wails or GTK imports, so it can be tested on a headless machine.
// The Wails process in cmd/torall-gui is a thin shell around this service.
package gui

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"torall/internal/checks"
	"torall/internal/config"
	"torall/internal/dbusapi"
	"torall/internal/engine"
	"torall/internal/state"
)

// Controller is the subset of the D-Bus client the GUI needs.
type Controller interface {
	Status(context.Context) (engine.Status, error)
	TurnOn(context.Context, bool, bool) (engine.Status, error)
	TurnOff(context.Context) (engine.Status, error)
	Confirm(context.Context) (engine.Status, error)
	NewNym(context.Context) (engine.Status, error)
	GetAutostart(context.Context) (bool, error)
	SetAutostart(context.Context, bool) (bool, error)
}

// Checker runs the client-side leak checks.
type Checker interface {
	Diagnose(context.Context) checks.Report
}

// ConfigSummary is the read-only view of /etc/torall/config.json.
type ConfigSummary struct {
	Path        string `json:"path"`
	Instance    string `json:"instance"`
	AllowLAN    bool   `json:"allow_lan"`
	TransPort   int    `json:"trans_port"`
	DNSPort     int    `json:"dns_port"`
	ControlPort int    `json:"control_port"`
}

// Service is the GUI backend. It is safe for concurrent use.
type Service struct {
	mu sync.Mutex

	client  Controller
	factory func() (Controller, error)
	checker Checker

	configPath   string
	settingsPath string
	log          *slog.Logger

	settings Settings
}

// New builds the service. factory is called lazily on the first daemon call,
// so the window can open even if toralld is not running.
func New(factory func() (Controller, error), checker Checker, configPath, settingsPath string, log *slog.Logger) *Service {
	if factory == nil {
		factory = func() (Controller, error) { return dbusapi.Dial("system") }
	}
	if checker == nil {
		checker = checks.New()
	}
	if log == nil {
		log = slog.Default()
	}
	settings, err := loadSettings(settingsPath)
	if err != nil {
		log.Warn("load GUI settings", "path", settingsPath, "err", err)
	}
	return &Service{
		factory:      factory,
		checker:      checker,
		configPath:   configPath,
		settingsPath: settingsPath,
		log:          log,
		settings:     settings,
	}
}

// DefaultSettingsPath is ~/.config/torall/gui.json.
func DefaultSettingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return filepath.Join(os.TempDir(), "torall-gui.json")
	}
	return filepath.Join(dir, "torall", "gui.json")
}

func (s *Service) ensureClient() (Controller, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client != nil {
		return s.client, nil
	}
	c, err := s.factory()
	if err != nil {
		return nil, fmt.Errorf("connect to toralld: %w", err)
	}
	s.client = c
	return c, nil
}

// Close releases the D-Bus connection.
func (s *Service) Close() {
	s.mu.Lock()
	c := s.client
	s.client = nil
	s.mu.Unlock()
	if closer, ok := c.(interface{ Close() error }); ok {
		_ = closer.Close()
	}
}

// Status returns the daemon state.
func (s *Service) Status(ctx context.Context) (engine.Status, error) {
	c, err := s.ensureClient()
	if err != nil {
		return engine.Status{}, err
	}
	st, err := c.Status(ctx)
	if err != nil {
		s.resetClient()
		return engine.Status{}, err
	}
	return st, nil
}

// TurnOn starts the shield.
func (s *Service) TurnOn(ctx context.Context) (engine.Status, error) {
	c, err := s.ensureClient()
	if err != nil {
		return engine.Status{}, err
	}
	st, err := c.TurnOn(ctx, false, false)
	if err != nil {
		s.resetClient()
		return st, err
	}
	return st, nil
}

// TurnOff stops the shield.
func (s *Service) TurnOff(ctx context.Context) (engine.Status, error) {
	c, err := s.ensureClient()
	if err != nil {
		return engine.Status{}, err
	}
	st, err := c.TurnOff(ctx)
	if err != nil {
		s.resetClient()
		return st, err
	}
	return st, nil
}

// Confirm keeps the shield after PENDING_CONFIRM.
func (s *Service) Confirm(ctx context.Context) (engine.Status, error) {
	c, err := s.ensureClient()
	if err != nil {
		return engine.Status{}, err
	}
	st, err := c.Confirm(ctx)
	if err != nil {
		s.resetClient()
		return st, err
	}
	return st, nil
}

// Toggle performs the action a single switch should take for the current
// phase: confirm pending, turn off when on, turn on otherwise.
func (s *Service) Toggle(ctx context.Context) (engine.Status, error) {
	st, err := s.Status(ctx)
	if err != nil {
		return st, err
	}
	switch st.Phase {
	case state.PhaseOn:
		return s.TurnOff(ctx)
	case state.PhasePending:
		return s.Confirm(ctx)
	case state.PhaseArming:
		return st, nil
	default:
		return s.TurnOn(ctx)
	}
}

// NewNym asks for fresh circuits.
func (s *Service) NewNym(ctx context.Context) (engine.Status, error) {
	c, err := s.ensureClient()
	if err != nil {
		return engine.Status{}, err
	}
	st, err := c.NewNym(ctx)
	if err != nil {
		s.resetClient()
		return st, err
	}
	return st, nil
}

// GetAutostart reports whether the daemon starts the shield at boot.
func (s *Service) GetAutostart(ctx context.Context) (bool, error) {
	c, err := s.ensureClient()
	if err != nil {
		return false, err
	}
	return c.GetAutostart(ctx)
}

// SetAutostart enables or disables boot-time shield start. It changes the next
// boot only; the current shield state is untouched.
func (s *Service) SetAutostart(ctx context.Context, enabled bool) (bool, error) {
	c, err := s.ensureClient()
	if err != nil {
		return false, err
	}
	return c.SetAutostart(ctx, enabled)
}

// Check runs the same client-side checks as `torall check`.
func (s *Service) Check(ctx context.Context) checks.Report {
	ctx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	return s.checker.Diagnose(ctx)
}

// ConfigSummary reads the daemon config. The GUI cannot change it without
// root; allow_lan remains a read-only field for now.
func (s *Service) ConfigSummary(_ context.Context) (ConfigSummary, error) {
	cfg, err := config.Load(s.configPath)
	if err != nil {
		return ConfigSummary{}, err
	}
	return ConfigSummary{
		Path:        s.configPath,
		Instance:    cfg.Instance,
		AllowLAN:    cfg.AllowLAN,
		TransPort:   cfg.TransPort,
		DNSPort:     cfg.DNSPort,
		ControlPort: cfg.ControlPort,
	}, nil
}

// GetSettings returns GUI-local settings.
func (s *Service) GetSettings(_ context.Context) Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

// SetNotifications enables or disables in-app phase notifications.
func (s *Service) SetNotifications(_ context.Context, enabled bool) (Settings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.settings
	next.Notifications = enabled
	if err := saveSettings(s.settingsPath, next); err != nil {
		return s.settings, err
	}
	s.settings = next
	return s.settings, nil
}

func (s *Service) resetClient() {
	s.mu.Lock()
	c := s.client
	s.client = nil
	s.mu.Unlock()
	if closer, ok := c.(interface{ Close() error }); ok {
		_ = closer.Close()
	}
}
