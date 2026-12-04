// Package dbusapi exposes the daemon on the system bus and authorizes callers
// through polkit. The root-only Unix socket remains available as a fallback.
package dbusapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/godbus/dbus/v5"

	"torall/internal/engine"
)

const (
	BusName    = "org.torall.Control1"
	ObjectPath = dbus.ObjectPath("/org/torall/Control")
	Interface  = "org.torall.Control1"
	ActionID   = "org.torall.control"
)

// Controller is the subset of the engine exposed over D-Bus.
type Controller interface {
	Status(context.Context) engine.Status
	TurnOn(context.Context, bool, bool) (engine.Status, error)
	TurnOff(context.Context) (engine.Status, error)
	Confirm(context.Context) (engine.Status, error)
	NewCircuit(context.Context) (engine.Status, error)
	GetAutostart(context.Context) (bool, error)
	SetAutostart(context.Context, bool) (bool, error)
}

// Authorizer decides whether a caller may change the shield state.
type Authorizer interface {
	Authorize(ctx context.Context, sender string, interactive bool) error
}

// AllowAll is for dry-run and session-bus tests only.
type AllowAll struct{}

func (AllowAll) Authorize(context.Context, string, bool) error { return nil }

// Service exports Controller methods on the bus.
type Service struct {
	Ctrl Controller
	Auth Authorizer
	Log  *slog.Logger
	conn *dbus.Conn
}

// Start connects to the requested bus and owns BusName until ctx is canceled.
func (s *Service) Start(ctx context.Context, bus string) error {
	if s.Ctrl == nil {
		return fmt.Errorf("dbus: nil controller")
	}
	if s.Log == nil {
		s.Log = slog.Default()
	}

	var (
		conn *dbus.Conn
		err  error
	)
	switch bus {
	case "session":
		conn, err = dbus.SessionBus()
	default:
		conn, err = dbus.SystemBus()
	}
	if err != nil {
		return fmt.Errorf("dbus: connect to %s bus: %w", bus, err)
	}
	s.conn = conn

	if err := conn.Export(s, ObjectPath, Interface); err != nil {
		return fmt.Errorf("dbus: export %s: %w", ObjectPath, err)
	}
	reply, err := conn.RequestName(BusName, dbus.NameFlagDoNotQueue)
	if err != nil {
		return fmt.Errorf("dbus: request name %s: %w", BusName, err)
	}
	if reply != dbus.RequestNameReplyPrimaryOwner {
		return fmt.Errorf("dbus: name %s is already owned", BusName)
	}

	go func() {
		<-ctx.Done()
		conn.Close()
	}()

	s.Log.Info("dbus service ready", "bus", bus, "name", BusName, "path", string(ObjectPath))
	return nil
}

// GetStatus is read-only and does not require polkit.
func (s *Service) GetStatus(_ dbus.Sender) (string, *dbus.Error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return encode(s.Ctrl.Status(ctx))
}

// TurnOn starts the enable operation. Polkit gates the caller.
func (s *Service) TurnOn(sender dbus.Sender, allowRemote bool) (string, *dbus.Error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.authorize(ctx, sender, true); err != nil {
		return "", err
	}
	st, err := s.Ctrl.TurnOn(ctx, false, allowRemote)
	return encodeErr(st, err)
}

// TurnOff stops Tor and removes the firewall. It can take longer than TurnOn.
func (s *Service) TurnOff(sender dbus.Sender) (string, *dbus.Error) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := s.authorize(ctx, sender, true); err != nil {
		return "", err
	}
	st, err := s.Ctrl.TurnOff(ctx)
	return encodeErr(st, err)
}

// Confirm moves PENDING_CONFIRM to ON.
func (s *Service) Confirm(sender dbus.Sender) (string, *dbus.Error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.authorize(ctx, sender, true); err != nil {
		return "", err
	}
	st, err := s.Ctrl.Confirm(ctx)
	return encodeErr(st, err)
}

// NewCircuit asks Tor for fresh circuits.
func (s *Service) NewCircuit(sender dbus.Sender) (string, *dbus.Error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := s.authorize(ctx, sender, true); err != nil {
		return "", err
	}
	st, err := s.Ctrl.NewCircuit(ctx)
	return encodeErr(st, err)
}

// GetAutostart is read-only and does not require polkit.
func (s *Service) GetAutostart(_ dbus.Sender) (string, *dbus.Error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	enabled, err := s.Ctrl.GetAutostart(ctx)
	return encodeBool(enabled, err)
}

// SetAutostart enables or disables boot-time shield start. Polkit gates it.
func (s *Service) SetAutostart(sender dbus.Sender, enabled bool) (string, *dbus.Error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := s.authorize(ctx, sender, true); err != nil {
		return "", err
	}
	got, err := s.Ctrl.SetAutostart(ctx, enabled)
	return encodeBool(got, err)
}

func (s *Service) authorize(ctx context.Context, sender dbus.Sender, interactive bool) *dbus.Error {
	if s.Auth == nil {
		return nil
	}
	// Root is always allowed and must not depend on a polkit agent.
	if uid, err := s.uid(sender); err == nil && uid == 0 {
		return nil
	}
	if err := s.Auth.Authorize(ctx, string(sender), interactive); err != nil {
		return dbus.NewError("org.torall.NotAuthorized", []interface{}{err.Error()})
	}
	return nil
}

func (s *Service) uid(sender dbus.Sender) (uint32, error) {
	var uid uint32
	err := s.conn.BusObject().Call(
		"org.freedesktop.DBus.GetConnectionUnixUser", 0, string(sender),
	).Store(&uid)
	return uid, err
}

func encode(st engine.Status) (string, *dbus.Error) {
	b, err := json.Marshal(st)
	if err != nil {
		return "", dbus.NewError("org.torall.Error", []interface{}{err.Error()})
	}
	return string(b), nil
}

func encodeBool(value bool, err error) (string, *dbus.Error) {
	if err != nil {
		return "", dbus.NewError("org.torall.Error", []interface{}{err.Error()})
	}
	b, merr := json.Marshal(value)
	if merr != nil {
		return "", dbus.NewError("org.torall.Error", []interface{}{merr.Error()})
	}
	return string(b), nil
}

func encodeErr(st engine.Status, err error) (string, *dbus.Error) {
	if err != nil {
		return encodeWithStatus(buildError(err), st)
	}
	return encode(st)
}

func encodeWithStatus(e *dbus.Error, st engine.Status) (string, *dbus.Error) {
	b, _ := json.Marshal(st)
	return string(b), e
}

func buildError(err error) *dbus.Error {
	return dbus.NewError("org.torall.Error", []interface{}{err.Error()})
}
