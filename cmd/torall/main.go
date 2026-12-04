// Command torall is the TorAll CLI.
//
// `plan` and `doctor` work without the daemon. `on/off/status/confirm` talk to
// toralld over its root-only Unix socket. `restore` is the emergency path and
// deliberately does not need the daemon.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"torall/internal/checks"
	"torall/internal/config"
	"torall/internal/dbusapi"
	"torall/internal/doctor"
	"torall/internal/engine"
	"torall/internal/firewall"
	"torall/internal/ipc"
	"torall/internal/torrc"
)

const (
	version       = "0.2.0-dev"
	defaultSocket = "/run/torall/control.sock"
	// previewUID is used only when rendering a plan before the tor package
	// exists. It is "nobody", never root, and never applied.
	previewUID uint32 = 65534
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	var code int
	switch os.Args[1] {
	case "plan":
		code = cmdPlan(os.Args[2:])
	case "doctor":
		code = cmdDoctor(os.Args[2:])
	case "restore":
		code = cmdRestore(os.Args[2:])
	case "on":
		code = cmdOn(os.Args[2:])
	case "off":
		code = cmdOff(os.Args[2:])
	case "status":
		code = cmdStatus(os.Args[2:])
	case "confirm":
		code = cmdConfirm(os.Args[2:])
	case "newnym":
		code = cmdNewNym(os.Args[2:])
	case "check":
		code = cmdCheck(os.Args[2:])
	case "logs":
		code = cmdLogs(os.Args[2:])
	case "version", "-v", "--version":
		fmt.Printf("torall %s (%s/%s)\n", version, runtime.GOOS, runtime.GOARCH)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", os.Args[1])
		usage()
		code = 2
	}
	os.Exit(code)
}

func usage() {
	fmt.Fprint(os.Stderr, `TorAll — one-switch transparent Tor shield for Ubuntu/Kubuntu.

Usage:
  torall <command> [flags]

Commands:
  on        enable the shield (then confirm within 60s)
  off       disable it and restore networking
  status    show the current state
  confirm   keep the shield after it was enabled
  newnym    request fresh Tor circuits for new connections
  check     show exit IP, DNS, IPv6 and HTTP timings
  logs      show recent daemon and Tor journal lines
  plan      render torrc and nftables rules; applies nothing
  doctor    check the environment and explain what is missing
  restore   emergency: stop the daemon, remove the firewall, stop Tor
  version   print version

Safety:
  `+"`on`"+` blocks traffic first, then starts Tor. If anything fails, it rolls back.
  `+"`restore`"+` works without the daemon and is safe to run at any time.
  If networking breaks: sudo torall restore

`)
}

func cmdPlan(args []string) int {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", config.DefaultPath, "path to config file")
	outDir := fs.String("out", "", "write generated files to this directory")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(os.Stderr, "plan: unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
		return 2
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	if _, err := os.Stat(*configPath); errors.Is(err, os.ErrNotExist) && !*asJSON {
		fmt.Fprintf(os.Stderr, "note: %s not found; using safe defaults\n", *configPath)
	}

	uid, resolved := lookupTorUID(cfg.TorUser())

	torrcBytes, err := torrc.Render(torrc.Options{
		Instance:       cfg.Instance,
		DataDir:        cfg.DataDir(),
		CookiePath:     cfg.CookiePath(),
		TransPort:      cfg.TransPort,
		DNSPort:        cfg.DNSPort,
		ControlPort:    cfg.ControlPort,
		VirtualNetwork: cfg.VirtualNetwork,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	rules, err := firewall.Render(firewall.Options{
		TorUID:    uid,
		TransPort: cfg.TransPort,
		DNSPort:   cfg.DNSPort,
		AllowLAN:  cfg.AllowLAN,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	steps := stepsText(cfg)

	if *outDir != "" {
		if err := os.MkdirAll(*outDir, 0o700); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			return 1
		}
		files := map[string][]byte{
			"torrc":      torrcBytes,
			"torall.nft": rules,
			"steps.txt":  []byte(steps),
		}
		for name, data := range files {
			if err := os.WriteFile(filepath.Join(*outDir, name), data, 0o600); err != nil {
				fmt.Fprintln(os.Stderr, "error:", err)
				return 1
			}
		}
	}

	if *asJSON {
		return printJSON(planOutput{
			Applied:         false,
			Instance:        cfg.Instance,
			TorUser:         cfg.TorUser(),
			TorUID:          uid,
			TorUserResolved: resolved,
			TransPort:       cfg.TransPort,
			DNSPort:         cfg.DNSPort,
			ControlPort:     cfg.ControlPort,
			AllowLAN:        cfg.AllowLAN,
			ConfigPath:      *configPath,
			TorrcPath:       cfg.TorrcPath(),
			Torrc:           string(torrcBytes),
			NFTables:        string(rules),
			Steps:           steps,
			OutDir:          *outDir,
		})
	}

	fmt.Println("TorAll plan — nothing is applied")
	fmt.Println()
	fmt.Printf("  instance:     %s\n", cfg.Instance)
	if resolved {
		fmt.Printf("  tor user:     %s (uid %d)\n", cfg.TorUser(), uid)
	} else {
		fmt.Printf("  tor user:     %s (not found; preview uses uid %d)\n", cfg.TorUser(), uid)
		fmt.Printf("  WARNING:      this ruleset is a preview only and must NOT be applied manually:\n")
		fmt.Printf("                uid %d is a placeholder, not the Tor instance uid.\n", uid)
	}
	fmt.Printf("  trans port:   127.0.0.1:%d\n", cfg.TransPort)
	fmt.Printf("  dns port:     127.0.0.1:%d\n", cfg.DNSPort)
	fmt.Printf("  control port: 127.0.0.1:%d\n", cfg.ControlPort)
	fmt.Printf("  allow LAN:    %t\n", cfg.AllowLAN)
	fmt.Printf("  config:       %s\n\n", *configPath)

	fmt.Printf("== %s ==\n%s\n", cfg.TorrcPath(), torrcBytes)
	fmt.Printf("== nftables: table inet %s ==\n%s\n", firewall.Table, rules)
	fmt.Printf("== what `torall on` will do ==\n%s\n", steps)
	fmt.Println("Nothing was applied. Firewall, DNS and sysctl state are unchanged.")
	if *outDir != "" {
		fmt.Printf("Wrote torrc, torall.nft and steps.txt to %s\n", *outDir)
	}

	return 0
}

func cmdDoctor(args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", config.DefaultPath, "path to config file")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}

	report := doctor.Run(context.Background(), cfg)
	out := makeDoctorOutput(report)

	if *asJSON {
		if code := printJSON(out); code != 0 {
			return code
		}
		if out.Failed > 0 {
			return 1
		}
		return 0
	}

	fmt.Printf("TorAll doctor — %s\n\n", report.OS)
	var fails, warns int
	for _, c := range report.Checks {
		fmt.Printf("[%s] %-16s %s\n", c.Level, c.Name, c.Detail)
		switch c.Level {
		case doctor.Fail:
			fails++
		case doctor.Warn:
			warns++
		}
	}
	fmt.Printf("\n%d failed, %d warnings\n", fails, warns)
	if fails > 0 {
		return 1
	}
	return 0
}

func cmdRestore(args []string) int {
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	configPath := fs.String("config", config.DefaultPath, "path to config file")
	dryRun := fs.Bool("dry-run", false, "only print what would be done")
	emergency := fs.Bool("emergency", false, "non-interactive mode for systemd OnFailure")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		// The emergency path must not depend on a valid config file.
		fmt.Fprintf(os.Stderr, "warning: %v; using default instance %q\n", err, config.DefaultInstance)
		cfg = config.Default()
	}

	commands := [][]string{
		{"systemctl", "stop", cfg.DaemonUnit()},
		{"nft", "delete", "table", "inet", firewall.Table},
		{"systemctl", "stop", cfg.TorUnit()},
	}
	stateFiles := []string{
		"/var/lib/torall/state.json",
		"/var/lib/torall/prev.json",
	}

	if *dryRun {
		if *asJSON {
			quoted := make([]string, 0, len(commands))
			for _, c := range commands {
				quoted = append(quoted, strings.Join(c, " "))
			}
			return printJSON(restoreOutput{
				DryRun:     true,
				Applied:    false,
				Commands:   quoted,
				StateFiles: stateFiles,
			})
		}
		for _, c := range commands {
			fmt.Printf("$ %s\n", strings.Join(c, " "))
		}
		for _, f := range stateFiles {
			fmt.Printf("$ rm -f %s\n", f)
		}
		fmt.Println("\nDry run: nothing was changed.")
		return 0
	}

	if os.Geteuid() != 0 {
		fmt.Fprintln(os.Stderr, "torall restore needs root. Run:")
		fmt.Fprintln(os.Stderr, "  sudo torall restore")
		fmt.Fprintln(os.Stderr, "Or, without the binary:")
		for _, c := range commands {
			fmt.Fprintf(os.Stderr, "  sudo %s\n", strings.Join(c, " "))
		}
		return 1
	}

	out := restoreOutput{Applied: true}
	for _, c := range commands {
		step := restoreStep{Command: strings.Join(c, " ")}
		if !*asJSON {
			fmt.Printf("$ %s\n", step.Command)
		}
		cmd := exec.Command(c[0], c[1:]...)
		raw, err := cmd.CombinedOutput()
		step.Output = strings.TrimSpace(string(raw))
		if err != nil {
			// Idempotent by design: nothing to remove is not a failure.
			step.Error = err.Error()
			if !*asJSON {
				fmt.Printf("  skipped: %v\n", err)
				if step.Output != "" {
					fmt.Printf("  %s\n", step.Output)
				}
			}
		} else if !*asJSON && step.Output != "" {
			fmt.Printf("  %s\n", step.Output)
		}
		out.Steps = append(out.Steps, step)
	}
	// If the daemon refused to stop, kill it so it cannot reapply the rules.
	if exec.Command("systemctl", "is-active", "--quiet", cfg.DaemonUnit()).Run() == nil {
		out.DaemonKilled = true
		if !*asJSON {
			fmt.Println("daemon is still active; sending SIGKILL")
		}
		_ = exec.Command("systemctl", "kill", "--signal=KILL", cfg.DaemonUnit()).Run()
		time.Sleep(500 * time.Millisecond)
	}

	for _, f := range stateFiles {
		if err := os.Remove(f); err != nil && !errors.Is(err, os.ErrNotExist) {
			out.Warnings = append(out.Warnings, fmt.Sprintf("remove %s: %v", f, err))
			if !*asJSON {
				fmt.Printf("  warning: remove %s: %v\n", f, err)
			}
			continue
		}
		out.StateFilesRemoved = append(out.StateFilesRemoved, f)
	}

	if *asJSON {
		return printJSON(out)
	}

	if !*emergency {
		fmt.Println()
		fmt.Println("Daemon stopped, firewall table removed, Tor instance stopped, state cleared.")
		fmt.Println("This build never changes /etc/resolv.conf or IPv6 sysctls, so a reboot also restores networking.")
		fmt.Println("Verify with: curl -sS https://ifconfig.me; echo")
	}
	return 0
}

type ctl interface {
	Status(context.Context) (engine.Status, error)
	TurnOn(context.Context, bool, bool) (engine.Status, error)
	TurnOff(context.Context) (engine.Status, error)
	Confirm(context.Context) (engine.Status, error)
	NewNym(context.Context) (engine.Status, error)
}

type socketClient struct {
	path string
}

func (s socketClient) call(ctx context.Context, req ipc.Request) (engine.Status, error) {
	resp, err := ipc.Call(ctx, s.path, req)
	if err != nil {
		return engine.Status{}, fmt.Errorf("connect to %s: %w", s.path, err)
	}
	if !resp.OK {
		return engine.Status{}, errors.New(resp.Error)
	}
	if resp.Status == nil {
		return engine.Status{}, errors.New("daemon returned no status")
	}
	return *resp.Status, nil
}

func (s socketClient) Status(ctx context.Context) (engine.Status, error) {
	return s.call(ctx, ipc.Request{Command: "status"})
}

func (s socketClient) TurnOn(ctx context.Context, remote, allowRemote bool) (engine.Status, error) {
	return s.call(ctx, ipc.Request{Command: "on", Remote: remote, AllowRemote: allowRemote})
}

func (s socketClient) TurnOff(ctx context.Context) (engine.Status, error) {
	return s.call(ctx, ipc.Request{Command: "off"})
}

func (s socketClient) Confirm(ctx context.Context) (engine.Status, error) {
	return s.call(ctx, ipc.Request{Command: "confirm"})
}

func (s socketClient) NewNym(ctx context.Context) (engine.Status, error) {
	return s.call(ctx, ipc.Request{Command: "newnym"})
}

// newClient picks D-Bus for unprivileged users and the root-only socket for
// root or an explicitly supplied dry-run socket.
func newClient(socket, mode string) (ctl, error) {
	if mode == "" {
		mode = "auto"
	}
	if mode == "auto" {
		if os.Geteuid() != 0 && socket == defaultSocket {
			mode = "system"
		} else {
			mode = "none"
		}
	}

	switch mode {
	case "system", "session":
		c, err := dbusapi.Dial(mode)
		if err != nil {
			return nil, fmt.Errorf("cannot connect to the %s D-Bus: %w", mode, err)
		}
		return c, nil
	case "none":
		if os.Geteuid() != 0 && socket == defaultSocket {
			return nil, errors.New("the control socket is root-only; run with sudo or use --dbus=system")
		}
		return socketClient{path: socket}, nil
	default:
		return nil, fmt.Errorf("invalid --dbus value %q (auto|system|session|none)", mode)
	}
}

func cmdOn(args []string) int {
	fs := flag.NewFlagSet("on", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	socket := fs.String("socket", defaultSocket, "daemon control socket")
	dbusMode := fs.String("dbus", "auto", "auto, system, session or none")
	allowRemote := fs.Bool("allow-remote", false, "allow enabling over SSH")
	yes := fs.Bool("yes", false, "confirm immediately after the shield is applied")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	timeout := fs.Duration("timeout", 180*time.Second, "how long to wait for bootstrap")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	c, err := newClient(*socket, *dbusMode)
	if err != nil {
		return reportCallError(err)
	}

	remote := isRemoteSession()
	if remote && !*allowRemote {
		fmt.Fprintln(os.Stderr, "Refusing to enable over SSH: it can cut this session.")
		fmt.Fprintln(os.Stderr, "If you really want this, re-run with --allow-remote and be ready to use a local TTY.")
		return 1
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	if _, err := c.TurnOn(ctx, remote, *allowRemote); err != nil {
		return reportCallError(err)
	}

	if !*asJSON {
		fmt.Println("Arming: blocking traffic, starting Tor and waiting for bootstrap...")
	}
	st, err := waitForPhase(ctx, c, time.Second)
	if err != nil {
		return reportCallError(err)
	}

	switch st.Phase {
	case "on":
		if *asJSON {
			return printJSON(st)
		}
		fmt.Println("Shield is ON.")
		printStatus(st)
		return 0
	case "pending_confirm":
		if *yes {
			// Confirm with a fresh budget: bootstrap may have consumed most of
			// the --timeout window.
			confirmCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if !*asJSON {
				return doConfirm(confirmCtx, c, false)
			}
			st, err = c.Confirm(confirmCtx)
			if err != nil {
				return reportCallError(err)
			}
			return printJSON(st)
		}
		if *asJSON {
			return printJSON(st)
		}
		if !isTerminal() {
			fmt.Println("Shield is applied and waiting for confirmation.")
			fmt.Printf("Run `torall confirm` within %ds to keep it, or `torall off` to roll back.\n", st.ConfirmSecondsLeft)
			printStatus(st)
			return 0
		}
		fmt.Println("Shield is applied. Traffic is going through Tor.")
		fmt.Printf("Keep it? [y/N] ")
		var answer string
		_, _ = fmt.Fscanln(os.Stdin, &answer)
		answer = strings.ToLower(strings.TrimSpace(answer))
		if answer == "y" || answer == "yes" || answer == "д" || answer == "да" {
			return doConfirm(ctx, c, false)
		}
		return doOff(ctx, c, false)
	default:
		fmt.Fprintf(os.Stderr, "enable did not finish: phase=%s error=%s\n", st.Phase, st.LastError)
		if *asJSON {
			if code := printJSON(st); code != 0 {
				return code
			}
			return 1
		}
		printStatus(st)
		return 1
	}
}

func cmdOff(args []string) int {
	fs := flag.NewFlagSet("off", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	socket := fs.String("socket", defaultSocket, "daemon control socket")
	dbusMode := fs.String("dbus", "auto", "auto, system, session or none")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	c, err := newClient(*socket, *dbusMode)
	if err != nil {
		return reportCallError(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	return doOff(ctx, c, *asJSON)
}

func cmdStatus(args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	socket := fs.String("socket", defaultSocket, "daemon control socket")
	dbusMode := fs.String("dbus", "auto", "auto, system, session or none")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	c, err := newClient(*socket, *dbusMode)
	if err != nil {
		return reportCallError(err)
	}
	st, err := c.Status(context.Background())
	if err != nil {
		return reportCallError(err)
	}

	if *asJSON {
		return printJSON(st)
	}
	printStatus(st)
	return 0
}

func cmdConfirm(args []string) int {
	fs := flag.NewFlagSet("confirm", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	socket := fs.String("socket", defaultSocket, "daemon control socket")
	dbusMode := fs.String("dbus", "auto", "auto, system, session or none")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	c, err := newClient(*socket, *dbusMode)
	if err != nil {
		return reportCallError(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	st, err := c.Confirm(ctx)
	if err != nil {
		return reportCallError(err)
	}
	if *asJSON {
		return printJSON(st)
	}
	fmt.Println("Shield confirmed.")
	printStatus(st)
	return 0
}

func cmdNewNym(args []string) int {
	fs := flag.NewFlagSet("newnym", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	socket := fs.String("socket", defaultSocket, "daemon control socket")
	dbusMode := fs.String("dbus", "auto", "auto, system, session or none")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	c, err := newClient(*socket, *dbusMode)
	if err != nil {
		return reportCallError(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	st, err := c.NewNym(ctx)
	if err != nil {
		return reportCallError(err)
	}

	if *asJSON {
		return printJSON(st)
	}
	fmt.Println("Requested new Tor circuits.")
	fmt.Println("Existing tabs/connections keep their old circuits; reload the page or open a new tab.")
	fmt.Println("The exit may stay the same; repeat after 10 seconds if you need a different one.")
	printStatus(st)
	return 0
}

func cmdCheck(args []string) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	timeout := fs.Duration("timeout", 60*time.Second, "check timeout")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	r := checks.New().Diagnose(ctx)

	if *asJSON {
		if code := printJSON(r); code != 0 {
			return code
		}
	} else {
		printReport(r)
	}

	if !r.IsTor || !r.DNSOK || !r.IPv6Blocked {
		return 1
	}
	return 0
}

func cmdLogs(args []string) int {
	fs := flag.NewFlagSet("logs", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	var lines int
	fs.IntVar(&lines, "lines", 50, "number of journal lines")
	fs.IntVar(&lines, "n", 50, "alias for -lines")
	asJSON := fs.Bool("json", false, "print machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "journalctl", "-u", "torall", "-u", "torall-tor", "-n", strconv.Itoa(lines), "--no-pager")
	out, err := cmd.CombinedOutput()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		fmt.Fprintln(os.Stderr, "If journal access is denied, run with sudo or add your user to the adm group.")
		if len(out) > 0 {
			fmt.Fprint(os.Stderr, string(out))
		}
		return 1
	}

	if *asJSON {
		trimmed := strings.TrimRight(string(out), "\r\n")
		logLines := []string{}
		if trimmed != "" {
			logLines = strings.Split(trimmed, "\n")
		}
		return printJSON(logsOutput{Lines: logLines})
	}
	fmt.Print(string(out))
	return 0
}

func doConfirm(ctx context.Context, c ctl, asJSON bool) int {
	st, err := c.Confirm(ctx)
	if err != nil {
		return reportCallError(err)
	}
	if asJSON {
		return printJSON(st)
	}
	fmt.Println("Shield is ON.")
	printStatus(st)
	return 0
}

func doOff(ctx context.Context, c ctl, asJSON bool) int {
	st, err := c.TurnOff(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		if asJSON {
			if code := printJSON(st); code != 0 {
				return code
			}
			return 1
		}
		printStatus(st)
		return 1
	}
	if asJSON {
		return printJSON(st)
	}
	fmt.Println("Shield is OFF.")
	printStatus(st)
	return 0
}

// waitForPhase polls until the engine leaves ARMING.
func waitForPhase(ctx context.Context, c ctl, every time.Duration) (engine.Status, error) {
	for {
		st, err := c.Status(ctx)
		if err != nil {
			return engine.Status{}, err
		}
		if st.Phase != "arming" {
			return st, nil
		}
		select {
		case <-ctx.Done():
			return st, fmt.Errorf("timed out while arming: %w", ctx.Err())
		case <-time.After(every):
		}
	}
}

// planOutput is the machine-readable form of `torall plan`.
type planOutput struct {
	Applied         bool   `json:"applied"`
	Instance        string `json:"instance"`
	TorUser         string `json:"tor_user"`
	TorUID          uint32 `json:"tor_uid"`
	TorUserResolved bool   `json:"tor_user_resolved"`
	TransPort       int    `json:"trans_port"`
	DNSPort         int    `json:"dns_port"`
	ControlPort     int    `json:"control_port"`
	AllowLAN        bool   `json:"allow_lan"`
	ConfigPath      string `json:"config_path"`
	TorrcPath       string `json:"torrc_path"`
	Torrc           string `json:"torrc"`
	NFTables        string `json:"nftables"`
	Steps           string `json:"steps"`
	OutDir          string `json:"out_dir,omitempty"`
}

type doctorCheckOutput struct {
	Name   string `json:"name"`
	Level  string `json:"level"`
	Detail string `json:"detail"`
}

type doctorOutput struct {
	OS       string              `json:"os"`
	Checks   []doctorCheckOutput `json:"checks"`
	Failed   int                 `json:"failed"`
	Warnings int                 `json:"warnings"`
}

func makeDoctorOutput(r doctor.Report) doctorOutput {
	out := doctorOutput{OS: r.OS, Checks: make([]doctorCheckOutput, 0, len(r.Checks))}
	for _, c := range r.Checks {
		out.Checks = append(out.Checks, doctorCheckOutput{
			Name:   c.Name,
			Level:  c.Level.String(),
			Detail: c.Detail,
		})
		switch c.Level {
		case doctor.Fail:
			out.Failed++
		case doctor.Warn:
			out.Warnings++
		}
	}
	return out
}

type logsOutput struct {
	Lines []string `json:"lines"`
}

type restoreStep struct {
	Command string `json:"command"`
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	Output  string `json:"output,omitempty"`
}

type restoreOutput struct {
	DryRun            bool          `json:"dry_run"`
	Applied           bool          `json:"applied"`
	Commands          []string      `json:"commands,omitempty"`
	Steps             []restoreStep `json:"steps,omitempty"`
	StateFiles        []string      `json:"state_files,omitempty"`
	StateFilesRemoved []string      `json:"state_files_removed,omitempty"`
	DaemonKilled      bool          `json:"daemon_killed,omitempty"`
	Warnings          []string      `json:"warnings,omitempty"`
}

// printJSON writes one indented JSON document to stdout. In --json mode stdout
// must contain only this document; human progress goes to stderr or is
// suppressed.
func printJSON(v any) int {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return 1
	}
	return 0
}

func printStatus(st engine.Status) {
	fmt.Printf("phase:            %s\n", st.Phase)
	fmt.Printf("instance:         %s\n", st.Instance)
	fmt.Printf("tor active:       %t\n", st.TorActive)
	fmt.Printf("firewall present: %t\n", st.FirewallPresent)
	fmt.Printf("protected:        %t\n", st.Protected)
	if !st.Since.IsZero() {
		fmt.Printf("since:            %s\n", st.Since.Format(time.RFC3339))
	}
	if st.Phase == "pending_confirm" {
		fmt.Printf("confirm left:     %ds\n", st.ConfirmSecondsLeft)
	}
	if st.LastError != "" {
		fmt.Printf("last error:       %s\n", st.LastError)
	}
}

func printReport(r checks.Report) {
	fmt.Printf("exit IP:         %s\n", r.ExitIP)
	fmt.Printf("is tor:          %t\n", r.IsTor)
	fmt.Printf("tor check:       %d ms\n", r.TorCheckMS)
	if r.TorError != "" {
		fmt.Printf("tor error:       %s\n", r.TorError)
	}
	fmt.Printf("dns %-14s %s, %d ms\n", r.DNSName, okText(r.DNSOK), r.DNSMS)
	if r.DNSError != "" {
		fmt.Printf("dns error:       %s\n", r.DNSError)
	}
	fmt.Printf("ipv6:            %s, %d ms\n", blockedText(r.IPv6Blocked), r.IPv6MS)
	if r.HTTPURL != "" {
		if r.HTTPError != "" {
			fmt.Printf("http:            %s: %s\n", r.HTTPURL, r.HTTPError)
		} else {
			fmt.Printf("http:            %s: %d, ttfb %d ms, total %d ms\n", r.HTTPURL, r.HTTPStatus, r.HTTPTTFBMS, r.HTTPTotalMS)
		}
	}
	if !r.IsTor {
		fmt.Println("warning: traffic does not look like Tor (shield is off or traffic is leaking)")
	}
	if !r.IPv6Blocked {
		fmt.Println("warning: IPv6 is not blocked")
	}
}

func okText(v bool) string {
	if v {
		return "ok"
	}
	return "FAIL"
}

func blockedText(v bool) string {
	if v {
		return "blocked"
	}
	return "NOT BLOCKED"
}

func reportCallError(err error) int {
	fmt.Fprintln(os.Stderr, "error:", err)
	fmt.Fprintln(os.Stderr, "Is toralld running? Try: sudo systemctl start torall")
	return 1
}

func isRemoteSession() bool {
	return os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != ""
}

func isTerminal() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func lookupTorUID(name string) (uint32, bool) {
	u, err := user.Lookup(name)
	if err != nil {
		return previewUID, false
	}
	n, err := strconv.ParseUint(u.Uid, 10, 32)
	if err != nil {
		return previewUID, false
	}
	return uint32(n), true
}

func stepsText(cfg config.Config) string {
	return fmt.Sprintf(`1. prepare %s and %s (owner debian-tor)
2. render %s and run tor --verify-config as debian-tor
3. render nftables with the real debian-tor uid, apply it (traffic now blocked)
4. start %s and wait for a 100%% bootstrap
5. verify exit IP, DNS and IPv6
6. enter PENDING_CONFIRM; keep it only after an explicit confirmation
`, cfg.TorrcDir(), cfg.DataDir(), cfg.TorrcPath(), cfg.TorUnit())
}
