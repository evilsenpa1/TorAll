package dbusapi

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/godbus/dbus/v5"

	"torall/internal/engine"
)

// Client calls the daemon over the system or session bus.
type Client struct {
	conn *dbus.Conn
	obj  dbus.BusObject
}

// Dial connects to the requested bus.
func Dial(bus string) (*Client, error) {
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
		return nil, fmt.Errorf("connect to %s bus: %w", bus, err)
	}
	return &Client{conn: conn, obj: conn.Object(BusName, ObjectPath)}, nil
}

// Close releases the bus connection.
func (c *Client) Close() error { return c.conn.Close() }

func (c *Client) Status(ctx context.Context) (engine.Status, error) {
	return c.call(ctx, "GetStatus")
}

func (c *Client) TurnOn(ctx context.Context, _ bool, allowRemote bool) (engine.Status, error) {
	return c.call(ctx, "TurnOn", allowRemote)
}

func (c *Client) TurnOff(ctx context.Context) (engine.Status, error) {
	return c.call(ctx, "TurnOff")
}

func (c *Client) Confirm(ctx context.Context) (engine.Status, error) {
	return c.call(ctx, "Confirm")
}

func (c *Client) NewNym(ctx context.Context) (engine.Status, error) {
	return c.call(ctx, "NewCircuit")
}

func (c *Client) call(ctx context.Context, method string, args ...any) (engine.Status, error) {
	call := c.obj.CallWithContext(ctx, Interface+"."+method, 0, args...)
	if call.Err != nil {
		return engine.Status{}, fmt.Errorf("%s: %w", method, call.Err)
	}
	var raw string
	if err := call.Store(&raw); err != nil {
		return engine.Status{}, fmt.Errorf("%s: decode reply: %w", method, err)
	}
	var st engine.Status
	if err := json.Unmarshal([]byte(raw), &st); err != nil {
		return engine.Status{}, fmt.Errorf("%s: parse status: %w", method, err)
	}
	return st, nil
}
