package torrc

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func validOptions() Options {
	return Options{
		Instance:       "torall",
		DataDir:        "/var/lib/tor/torall",
		CookiePath:     "/var/lib/tor/torall/control.authcookie",
		TransPort:      9040,
		DNSPort:        9053,
		ControlPort:    9051,
		VirtualNetwork: "10.192.0.0/10",
	}
}

func TestRender(t *testing.T) {
	got, err := Render(validOptions())
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	for _, want := range []string{
		"DataDirectory /var/lib/tor/torall",
		"SocksPort 0",
		"ControlPort 127.0.0.1:9051",
		"CookieAuthentication 1",
		"CookieAuthFile /var/lib/tor/torall/control.authcookie",
		"TransPort 127.0.0.1:9040",
		"DNSPort 127.0.0.1:9053",
		"AutomapHostsOnResolve 1",
		"VirtualAddrNetworkIPv4 10.192.0.0/10",
		"SyslogIdentityTag torall",
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("rendered torrc missing %q:\n%s", want, got)
		}
	}

	again, err := Render(validOptions())
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(again) {
		t.Fatal("Render() is not deterministic")
	}
}

func TestRenderRejectsSamePorts(t *testing.T) {
	o := validOptions()
	o.DNSPort = o.TransPort
	if _, err := Render(o); err == nil {
		t.Fatal("Render() = nil, want error")
	}
}

func TestRenderRejectsEmptyNetwork(t *testing.T) {
	o := validOptions()
	o.VirtualNetwork = ""
	if _, err := Render(o); err == nil {
		t.Fatal("Render() = nil, want error")
	}
}

// TestVerifyWithTor checks the generated file against the installed Tor.
// It uses a private DataDirectory so the test never touches /var/lib/tor.
func TestVerifyWithTor(t *testing.T) {
	if _, err := exec.LookPath("tor"); err != nil {
		t.Skip("tor not installed")
	}

	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}

	o := validOptions()
	o.DataDir = dataDir
	o.CookiePath = filepath.Join(dataDir, "control.authcookie")
	o.TransPort = 19040
	o.DNSPort = 19053
	o.ControlPort = 19051

	rendered, err := Render(o)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(dir, "torrc")
	if err := os.WriteFile(path, rendered, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := (Verifier{TorPath: "tor"}).Verify(context.Background(), path); err != nil {
		t.Fatalf("generated torrc rejected by tor: %v", err)
	}
}
