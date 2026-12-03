// Package config loads and validates TorAll settings.
//
// The on-disk config is intentionally small: v1 protects the whole system with
// a single Tor instance. Per-profile routing is a later milestone.
package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
)

const (
	// DefaultPath is where the packaged daemon and CLI look for config.
	DefaultPath = "/etc/torall/config.json"

	DefaultInstance       = "torall"
	DefaultTransPort      = 9040
	DefaultDNSPort        = 9053
	DefaultControlPort    = 9051
	DefaultVirtualNetwork = "10.192.0.0/10"

	// TorUser already exists when the tor package is installed. v1 does not
	// create a dedicated user: the shipped AppArmor profile only covers
	// /var/lib/tor/**, and using debian-tor keeps us inside it.
	TorUser = "debian-tor"
)

// Instance names end up in file paths, so keep them boring: lowercase letters,
// digits and dashes only.
var instancePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// Config is the on-disk configuration. Zero values are not valid; use Default.
type Config struct {
	Instance       string `json:"instance"`
	TransPort      int    `json:"trans_port"`
	DNSPort        int    `json:"dns_port"`
	ControlPort    int    `json:"control_port"`
	VirtualNetwork string `json:"virtual_network"`
	AllowLAN       bool   `json:"allow_lan"`
}

// Default returns the safe v1 defaults: no LAN bypass, whole-system shield.
func Default() Config {
	return Config{
		Instance:       DefaultInstance,
		TransPort:      DefaultTransPort,
		DNSPort:        DefaultDNSPort,
		ControlPort:    DefaultControlPort,
		VirtualNetwork: DefaultVirtualNetwork,
		AllowLAN:       false,
	}
}

// Validate rejects anything that could escape into a path, unit name or
// firewall rule in an unexpected shape.
func (c Config) Validate() error {
	if !instancePattern.MatchString(c.Instance) {
		return fmt.Errorf("instance %q must match %s", c.Instance, instancePattern)
	}
	// v1 has a single hardcoded systemd unit and fixed AppArmor paths.
	if c.Instance != DefaultInstance {
		return fmt.Errorf("v1 supports only instance %q (got %q)", DefaultInstance, c.Instance)
	}
	if err := validPort("trans_port", c.TransPort); err != nil {
		return err
	}
	if err := validPort("dns_port", c.DNSPort); err != nil {
		return err
	}
	if err := validPort("control_port", c.ControlPort); err != nil {
		return err
	}
	if c.TransPort == c.DNSPort || c.TransPort == c.ControlPort || c.DNSPort == c.ControlPort {
		return fmt.Errorf("trans_port, dns_port and control_port must differ")
	}

	ip, network, err := net.ParseCIDR(c.VirtualNetwork)
	if err != nil {
		return fmt.Errorf("virtual_network: %w", err)
	}
	if ip.To4() == nil {
		return fmt.Errorf("virtual_network %q must be IPv4", c.VirtualNetwork)
	}
	if ones, _ := network.Mask.Size(); ones < 8 {
		return fmt.Errorf("virtual_network %q is too large; use at least /8", c.VirtualNetwork)
	}
	return nil
}

// Load reads the config file. A missing file is not an error: the safe
// defaults are returned, which lets `torall plan` work before installation.
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}

	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()

	var c Config
	if err := dec.Decode(&c); err != nil {
		return Config{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if err := c.Validate(); err != nil {
		return Config{}, fmt.Errorf("invalid %s: %w", path, err)
	}
	return c, nil
}

// TorUser returns the account that runs the instance.
func (c Config) TorUser() string { return TorUser }

// TorrcPath is the config file read by torall-tor.service.
func (c Config) TorrcPath() string { return "/etc/tor/" + c.Instance + "/torrc" }

// TorrcDir is the directory that holds the instance config.
func (c Config) TorrcDir() string { return "/etc/tor/" + c.Instance }

// DataDir is Tor's DataDirectory.
func (c Config) DataDir() string { return "/var/lib/tor/" + c.Instance }

// CookiePath is the control-port authentication cookie.
func (c Config) CookiePath() string { return c.DataDir() + "/control.authcookie" }

// ControlAddr is the loopback control-port address.
func (c Config) ControlAddr() string {
	return net.JoinHostPort("127.0.0.1", strconv.Itoa(c.ControlPort))
}

// TorUnit is the systemd unit that runs Tor.
func (c Config) TorUnit() string { return "torall-tor" }

// DaemonUnit is the systemd unit that runs toralld.
func (c Config) DaemonUnit() string { return "torall" }

func validPort(name string, port int) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("%s %d out of range 1..65535", name, port)
	}
	return nil
}
