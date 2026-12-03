// Package checks verifies that traffic really leaves through Tor.
package checks

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// Checker runs the post-enable leak checks.
type Checker struct {
	URL      string
	DNSName  string
	IPv6Dest string
	Client   *http.Client
}

// New returns the default checker.
func New() *Checker {
	return &Checker{
		URL:      "https://check.torproject.org/api/ip",
		DNSName:  "example.com",
		IPv6Dest: "[2606:4700:4700::1111]:443",
		Client: &http.Client{
			Timeout: 20 * time.Second,
			Transport: &http.Transport{
				// IPv6 is blocked by the ruleset; do not let Happy Eyeballs
				// turn a working IPv4 check into a flaky failure.
				DialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
					return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp4", addr)
				},
			},
		},
	}
}

// Run checks exit identity, DNS and IPv6. It returns an error if any check
// indicates a leak or cannot be verified.
func (c *Checker) Run(ctx context.Context) error {
	var failures []string

	if err := c.checkTor(ctx); err != nil {
		failures = append(failures, err.Error())
	}
	if err := c.checkDNS(ctx); err != nil {
		failures = append(failures, err.Error())
	}
	if err := c.checkIPv6(ctx); err != nil {
		failures = append(failures, err.Error())
	}
	if len(failures) > 0 {
		return fmt.Errorf("leak checks failed: %s", strings.Join(failures, "; "))
	}
	return nil
}

func (c *Checker) checkTor(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		return fmt.Errorf("tor check request: %w", err)
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return fmt.Errorf("tor check request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("tor check returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("read tor check: %w", err)
	}

	var result struct {
		IsTor bool   `json:"IsTor"`
		IP    string `json:"IP"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return fmt.Errorf("parse tor check: %w", err)
	}
	if !result.IsTor {
		return fmt.Errorf("exit is not Tor (reported IP %q)", result.IP)
	}
	return nil
}

func (c *Checker) checkDNS(ctx context.Context) error {
	if _, err := net.DefaultResolver.LookupHost(ctx, c.DNSName); err != nil {
		return fmt.Errorf("DNS lookup %q failed: %w", c.DNSName, err)
	}
	return nil
}

// checkIPv6 succeeds when IPv6 is unreachable. A successful connection means
// IPv6 escaped the ruleset.
func (c *Checker) checkIPv6(ctx context.Context) error {
	dialCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	conn, err := (&net.Dialer{}).DialContext(dialCtx, "tcp6", c.IPv6Dest)
	if err != nil {
		return nil
	}
	_ = conn.Close()
	return fmt.Errorf("IPv6 connection to %s succeeded; IPv6 is leaking", c.IPv6Dest)
}
