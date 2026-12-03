// Package firewall renders and validates the nftables ruleset.
//
// There is exactly one table, "inet torall". Enabling means loading this file;
// disabling means deleting that table. Nothing else in the system is touched,
// and no ruleset is ever flushed globally.
package firewall

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// Table is the only nftables table TorAll owns.
const Table = "torall"

// lanRanges are the destinations that may bypass Tor when AllowLAN is on.
// CGNAT (100.64.0.0/10) is included because some ISPs and container setups
// use it for local services.
const lanRanges = "10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 169.254.0.0/16, 100.64.0.0/10"

// Options describes the ruleset to render.
type Options struct {
	// TorUID is the numeric uid of the Tor instance account. Never 0: the
	// daemon itself must stay subject to the rules.
	TorUID    uint32
	TransPort int
	DNSPort   int
	AllowLAN  bool
}

// Render returns the complete ruleset. The result is deterministic so it can
// be golden-tested.
func Render(o Options) ([]byte, error) {
	if o.TorUID == 0 {
		return nil, errors.New("refusing to exempt uid 0 from the firewall")
	}
	if o.TransPort < 1 || o.TransPort > 65535 {
		return nil, fmt.Errorf("trans port %d out of range 1..65535", o.TransPort)
	}
	if o.DNSPort < 1 || o.DNSPort > 65535 {
		return nil, fmt.Errorf("dns port %d out of range 1..65535", o.DNSPort)
	}
	if o.TransPort == o.DNSPort {
		return nil, fmt.Errorf("trans port and dns port must differ (both %d)", o.TransPort)
	}

	var b bytes.Buffer
	b.WriteString("# Atomic, idempotent replacement: delete the old table if present.\n")
	fmt.Fprintf(&b, "destroy table inet %s\n", Table)
	fmt.Fprintf(&b, "table inet %s {\n", Table)

	b.WriteString("\tchain out_nat {\n")
	b.WriteString("\t\ttype nat hook output priority -100; policy accept;\n\n")
	b.WriteString("\t\t# Never redirect Tor's own traffic.\n")
	fmt.Fprintf(&b, "\t\tmeta skuid %d return\n", o.TorUID)
	b.WriteString("\t\t# Keep loopback local: resolver stub, Tor ports.\n")
	b.WriteString("\t\tip daddr 127.0.0.0/8 return\n")
	b.WriteString("\t\tip6 daddr ::1 return\n\n")
	b.WriteString("\t\t# DNS goes to Tor before any LAN bypass.\n")
	fmt.Fprintf(&b, "\t\tmeta nfproto ipv4 meta l4proto udp udp dport 53 redirect to :%d\n\n", o.DNSPort)
	if o.AllowLAN {
		b.WriteString("\t\t# Optional LAN bypass: printers, NAS, own SSH.\n")
		fmt.Fprintf(&b, "\t\tip daddr { %s } return\n", lanRanges)
		b.WriteString("\t\tip daddr 224.0.0.0/4 return\n\n")
	}
	b.WriteString("\t\t# All remaining IPv4 TCP goes through Tor.\n")
	fmt.Fprintf(&b, "\t\tmeta nfproto ipv4 meta l4proto tcp redirect to :%d\n", o.TransPort)
	b.WriteString("\t}\n\n")

	b.WriteString("\tchain out_filter {\n")
	b.WriteString("\t\ttype filter hook output priority 0; policy accept;\n\n")
	b.WriteString("\t\t# Same exemptions as the NAT chain.\n")
	fmt.Fprintf(&b, "\t\tmeta skuid %d return\n", o.TorUID)
	b.WriteString("\t\tip daddr 127.0.0.0/8 return\n")
	b.WriteString("\t\tip6 daddr ::1 return\n\n")
	if o.AllowLAN {
		b.WriteString("\t\t# Optional LAN bypass.\n")
		fmt.Fprintf(&b, "\t\tip daddr { %s } return\n", lanRanges)
		b.WriteString("\t\tip daddr 224.0.0.0/4 return\n\n")
	}
	b.WriteString("\t\t# DHCP must keep working.\n")
	b.WriteString("\t\tmeta l4proto udp udp sport 68 udp dport 67 accept\n\n")
	b.WriteString("\t\t# No direct UDP: QUIC, WireGuard, NTP, games.\n")
	b.WriteString("\t\tmeta l4proto udp drop\n\n")
	b.WriteString("\t\t# TCP that escaped the redirect must not leak.\n")
	b.WriteString("\t\tmeta l4proto tcp drop\n\n")
	b.WriteString("\t\t# Anything that is not TCP/UDP is not carried by Tor.\n")
	b.WriteString("\t\tmeta l4proto != udp meta l4proto != tcp drop\n\n")
	b.WriteString("\t\t# IPv6 is closed except loopback (returned above).\n")
	b.WriteString("\t\tmeta nfproto ipv6 drop\n")
	b.WriteString("\t}\n")
	b.WriteString("}\n")

	return b.Bytes(), nil
}

// Check runs `nft -c -f -`, which parses and validates without applying.
// It needs CAP_NET_ADMIN; the daemon runs as root. Tests use a private network
// namespace instead.
func Check(ctx context.Context, nftPath string, rules []byte) error {
	if nftPath == "" {
		nftPath = "nft"
	}
	cmd := exec.CommandContext(ctx, nftPath, "-c", "-f", "-")
	cmd.Stdin = bytes.NewReader(rules)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("nft check failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Nft applies, removes and inspects the TorAll table. It needs root; the
// daemon is the only caller.
type Nft struct {
	Path string
}

func (n Nft) binary() string {
	if n.Path == "" {
		return "nft"
	}
	return n.Path
}

// Apply loads a complete ruleset and verifies that the table exists.
func (n Nft) Apply(ctx context.Context, rules []byte) error {
	f, err := os.CreateTemp("", "torall-*.nft")
	if err != nil {
		return fmt.Errorf("create temp ruleset: %w", err)
	}
	path := f.Name()
	defer os.Remove(path)

	if _, err := f.Write(rules); err != nil {
		f.Close()
		return fmt.Errorf("write temp ruleset: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close temp ruleset: %w", err)
	}

	cmd := exec.CommandContext(ctx, n.binary(), "-f", path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("nft apply failed: %w: %s", err, strings.TrimSpace(string(out)))
	}

	present, err := n.Present(ctx)
	if err != nil {
		return err
	}
	if !present {
		return errors.New("nft apply reported success, but table inet torall is missing")
	}
	return nil
}

// Remove deletes only TorAll's table. A missing table is not an error, so the
// command is idempotent.
func (n Nft) Remove(ctx context.Context) error {
	cmd := exec.CommandContext(ctx, n.binary(), "delete", "table", "inet", Table)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	s := string(out)
	if strings.Contains(s, "No such file") || strings.Contains(s, "does not exist") {
		return nil
	}
	return fmt.Errorf("nft delete failed: %w: %s", err, strings.TrimSpace(s))
}

// Present reports whether table inet torall is currently loaded.
func (n Nft) Present(ctx context.Context) (bool, error) {
	cmd := exec.CommandContext(ctx, n.binary(), "list", "table", "inet", Table)
	out, err := cmd.CombinedOutput()
	if err == nil {
		return true, nil
	}
	s := string(out)
	if strings.Contains(s, "No such file") || strings.Contains(s, "does not exist") {
		return false, nil
	}
	return false, fmt.Errorf("nft list failed: %w: %s", err, strings.TrimSpace(s))
}
