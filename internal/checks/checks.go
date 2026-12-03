// Package checks verifies that traffic really leaves through Tor.
package checks

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"strings"
	"time"
)

// Report is the result of a manual or automatic diagnosis.
type Report struct {
	ExitIP      string `json:"exit_ip"`
	IsTor       bool   `json:"is_tor"`
	TorCheckMS  int64  `json:"tor_check_ms"`
	TorError    string `json:"tor_error,omitempty"`
	DNSName     string `json:"dns_name"`
	DNSOK       bool   `json:"dns_ok"`
	DNSMS       int64  `json:"dns_ms"`
	DNSError    string `json:"dns_error,omitempty"`
	IPv6Blocked bool   `json:"ipv6_blocked"`
	IPv6MS      int64  `json:"ipv6_ms"`
	IPv6Error   string `json:"ipv6_error,omitempty"`
	HTTPURL     string `json:"http_url"`
	HTTPStatus  int    `json:"http_status"`
	HTTPTTFBMS  int64  `json:"http_ttfb_ms"`
	HTTPTotalMS int64  `json:"http_total_ms"`
	HTTPError   string `json:"http_error,omitempty"`
}

// Checker runs the post-enable and manual checks.
type Checker struct {
	URL      string
	DNSName  string
	IPv6Dest string
	HTTPURL  string
	Client   *http.Client
}

// New returns the default checker.
func New() *Checker {
	return &Checker{
		URL:      "https://check.torproject.org/api/ip",
		DNSName:  "example.com",
		IPv6Dest: "[2606:4700:4700::1111]:443",
		HTTPURL:  "https://example.com",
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

// Run checks exit identity, DNS and IPv6. It is used by the enable sequence,
// so it deliberately skips the slower HTTP timing diagnostic.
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

// Diagnose collects exit, DNS, IPv6 and simple HTTP timings. It never returns
// an error: failures are described in the report.
func (c *Checker) Diagnose(ctx context.Context) Report {
	r := Report{
		DNSName: c.DNSName,
		HTTPURL: c.HTTPURL,
	}

	torResult, torErr := c.fetchExit(ctx)
	r.IsTor = torResult.IsTor
	r.ExitIP = torResult.IP
	r.TorCheckMS = torResult.ElapsedMS
	if torErr != nil {
		r.TorError = torErr.Error()
	}

	start := time.Now()
	dnsCtx, dnsCancel := context.WithTimeout(ctx, 5*time.Second)
	_, dnsErr := net.DefaultResolver.LookupHost(dnsCtx, c.DNSName)
	dnsCancel()
	if dnsErr != nil {
		r.DNSError = dnsErr.Error()
	} else {
		r.DNSOK = true
	}
	r.DNSMS = time.Since(start).Milliseconds()

	start = time.Now()
	ipv6Ctx, ipv6Cancel := context.WithTimeout(ctx, 3*time.Second)
	conn, ipv6Err := (&net.Dialer{}).DialContext(ipv6Ctx, "tcp6", c.IPv6Dest)
	ipv6Cancel()
	if ipv6Err != nil {
		r.IPv6Blocked = true
		r.IPv6Error = ipv6Err.Error()
	} else {
		_ = conn.Close()
	}
	r.IPv6MS = time.Since(start).Milliseconds()

	c.checkHTTP(ctx, &r)
	return r
}

type exitResult struct {
	IsTor     bool
	IP        string
	ElapsedMS int64
}

func (c *Checker) fetchExit(ctx context.Context) (exitResult, error) {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		return exitResult{}, fmt.Errorf("tor check request: %w", err)
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return exitResult{ElapsedMS: time.Since(start).Milliseconds()}, fmt.Errorf("tor check request failed: %w", err)
	}
	defer resp.Body.Close()

	elapsed := time.Since(start).Milliseconds()
	if resp.StatusCode != http.StatusOK {
		return exitResult{ElapsedMS: elapsed}, fmt.Errorf("tor check returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return exitResult{ElapsedMS: elapsed}, fmt.Errorf("read tor check: %w", err)
	}

	var result struct {
		IsTor bool   `json:"IsTor"`
		IP    string `json:"IP"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return exitResult{ElapsedMS: elapsed}, fmt.Errorf("parse tor check: %w", err)
	}
	return exitResult{IsTor: result.IsTor, IP: result.IP, ElapsedMS: elapsed}, nil
}

func (c *Checker) checkTor(ctx context.Context) error {
	r, err := c.fetchExit(ctx)
	if err != nil {
		return err
	}
	if !r.IsTor {
		return fmt.Errorf("exit is not Tor (reported IP %q)", r.IP)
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

func (c *Checker) checkHTTP(ctx context.Context, r *Report) {
	if c.HTTPURL == "" {
		return
	}
	var ttfb time.Time
	start := time.Now()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.HTTPURL, nil)
	if err != nil {
		r.HTTPError = err.Error()
		return
	}
	trace := &httptrace.ClientTrace{
		GotFirstResponseByte: func() { ttfb = time.Now() },
	}
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))

	resp, err := c.Client.Do(req)
	r.HTTPTotalMS = time.Since(start).Milliseconds()
	if !ttfb.IsZero() {
		r.HTTPTTFBMS = ttfb.Sub(start).Milliseconds()
	}
	if err != nil {
		r.HTTPError = err.Error()
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	r.HTTPStatus = resp.StatusCode
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return "unknown"
}
