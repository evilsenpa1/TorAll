package firewall

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func validOptions() Options {
	return Options{TorUID: 4242, TransPort: 9040, DNSPort: 9053}
}

func TestRenderDefault(t *testing.T) {
	rules, err := Render(validOptions())
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	s := string(rules)

	for _, want := range []string{
		"destroy table inet torall",
		"table inet torall {",
		"meta skuid 4242 return",
		"meta nfproto ipv4 meta l4proto udp udp dport 53 redirect to :9053",
		"meta nfproto ipv4 meta l4proto tcp redirect to :9040",
		"meta l4proto udp drop",
		"meta l4proto tcp drop",
		"meta nfproto ipv6 drop",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("rules missing %q:\n%s", want, s)
		}
	}

	for _, unwanted := range []string{
		"flush ruleset",
		"10.0.0.0/8",
		"224.0.0.0/4",
	} {
		if strings.Contains(s, unwanted) {
			t.Errorf("default rules must not contain %q:\n%s", unwanted, s)
		}
	}
}

func TestRenderAllowLAN(t *testing.T) {
	o := validOptions()
	o.AllowLAN = true

	rules, err := Render(o)
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	s := string(rules)

	for _, want := range []string{
		"10.0.0.0/8",
		"192.168.0.0/16",
		"100.64.0.0/10",
		"224.0.0.0/4",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("LAN rules missing %q:\n%s", want, s)
		}
	}

	// DNS must still be redirected before the LAN bypass, otherwise a LAN
	// resolver would receive plaintext queries.
	dnsAt := strings.Index(s, "udp dport 53 redirect")
	lanAt := strings.Index(s, "ip daddr { 10.0.0.0/8")
	if dnsAt < 0 || lanAt < 0 || dnsAt > lanAt {
		t.Errorf("DNS redirect must appear before the LAN bypass (dns=%d lan=%d)", dnsAt, lanAt)
	}
}

func TestRenderRejectsRootUID(t *testing.T) {
	o := validOptions()
	o.TorUID = 0
	if _, err := Render(o); err == nil {
		t.Fatal("Render() = nil, want error for uid 0")
	}
}

func TestRenderRejectsSamePorts(t *testing.T) {
	o := validOptions()
	o.DNSPort = o.TransPort
	if _, err := Render(o); err == nil {
		t.Fatal("Render() = nil, want error")
	}
}

// TestRulesParse feeds the ruleset to nft's parser inside a private network
// namespace. This needs no root and cannot touch the host firewall.
func TestRulesParse(t *testing.T) {
	for _, allowLAN := range []bool{false, true} {
		o := validOptions()
		o.AllowLAN = allowLAN
		rules, err := Render(o)
		if err != nil {
			t.Fatal(err)
		}
		t.Run("allowLAN="+boolName(allowLAN), func(t *testing.T) {
			parseInNetNS(t, rules)
		})
	}
}

func TestRulesApplyTwice(t *testing.T) {
	if _, err := exec.LookPath("unshare"); err != nil {
		t.Skip("unshare not found")
	}
	if _, err := exec.LookPath("nft"); err != nil {
		t.Skip("nft not found")
	}

	rules, err := Render(validOptions())
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.CreateTemp(t.TempDir(), "*.nft")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(rules); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("unshare", "-rn", "sh", "-c",
		"nft -f "+f.Name()+" && nft -f "+f.Name())
	out, err := cmd.CombinedOutput()
	if err != nil {
		if bytes.Contains(out, []byte("Operation not permitted")) {
			t.Skipf("cannot create a private netns here: %s", out)
		}
		t.Fatalf("applying the ruleset twice failed: %v\n%s", err, out)
	}
}

func parseInNetNS(t *testing.T, rules []byte) {
	t.Helper()

	if _, err := exec.LookPath("unshare"); err != nil {
		t.Skip("unshare not found")
	}
	if _, err := exec.LookPath("nft"); err != nil {
		t.Skip("nft not found")
	}

	cmd := exec.Command("unshare", "-rn", "nft", "-c", "-f", "-")
	cmd.Stdin = bytes.NewReader(rules)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if bytes.Contains(out, []byte("Operation not permitted")) || bytes.Contains(out, []byte("unshare failed")) {
			t.Skipf("cannot create a private netns here: %s", out)
		}
		t.Fatalf("nft rejected generated rules: %v\n%s\n--- rules ---\n%s", err, out, rules)
	}
}

func boolName(v bool) string {
	if v {
		return "on"
	}
	return "off"
}
