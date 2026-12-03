package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultIsValid(t *testing.T) {
	if err := Default().Validate(); err != nil {
		t.Fatalf("default config is invalid: %v", err)
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Config)
		wantSub string
	}{
		{
			name:    "path traversal in instance",
			mutate:  func(c *Config) { c.Instance = "../../etc" },
			wantSub: "instance",
		},
		{
			name:    "uppercase instance",
			mutate:  func(c *Config) { c.Instance = "TorAll" },
			wantSub: "instance",
		},
		{
			name:    "other instance in v1",
			mutate:  func(c *Config) { c.Instance = "other" },
			wantSub: "only instance",
		},
		{
			name:    "zero trans port",
			mutate:  func(c *Config) { c.TransPort = 0 },
			wantSub: "trans_port",
		},
		{
			name:    "same ports",
			mutate:  func(c *Config) { c.DNSPort = c.TransPort },
			wantSub: "must differ",
		},
		{
			name:    "bad cidr",
			mutate:  func(c *Config) { c.VirtualNetwork = "not-a-cidr" },
			wantSub: "virtual_network",
		},
		{
			name:    "ipv6 cidr",
			mutate:  func(c *Config) { c.VirtualNetwork = "fd00::/8" },
			wantSub: "must be IPv4",
		},
		{
			name:    "too large network",
			mutate:  func(c *Config) { c.VirtualNetwork = "10.0.0.0/4" },
			wantSub: "too large",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := Default()
			tt.mutate(&c)
			err := c.Validate()
			if err == nil {
				t.Fatalf("Validate() = nil, want error containing %q", tt.wantSub)
			}
			if !strings.Contains(err.Error(), tt.wantSub) {
				t.Fatalf("Validate() = %q, want substring %q", err, tt.wantSub)
			}
		})
	}
}

func TestLoadMissingUsesDefaults(t *testing.T) {
	got, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got != Default() {
		t.Fatalf("Load() = %+v, want %+v", got, Default())
	}
}

func TestLoadValid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	body := `{
		"instance": "torall",
		"trans_port": 9040,
		"dns_port": 9053,
		"control_port": 9051,
		"virtual_network": "10.192.0.0/10",
		"allow_lan": true
	}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := Load(path)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !got.AllowLAN {
		t.Fatal("AllowLAN = false, want true")
	}
	if got.TorUser() != "debian-tor" {
		t.Fatalf("TorUser() = %q", got.TorUser())
	}
	if got.TorUnit() != "torall-tor" {
		t.Fatalf("TorUnit() = %q", got.TorUnit())
	}
}

func TestLoadRejectsUnknownField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	body := `{"instance":"torall","trans_port":9040,"dns_port":9053,"control_port":9051,"virtual_network":"10.192.0.0/10","typo":1}`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("Load() = nil, want error for unknown field")
	}
}
