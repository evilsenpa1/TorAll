// Command toralld is the privileged TorAll daemon.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"torall/internal/boot"
	"torall/internal/checks"
	"torall/internal/config"
	"torall/internal/dbusapi"
	"torall/internal/dryrun"
	"torall/internal/engine"
	"torall/internal/firewall"
	"torall/internal/ipc"
	"torall/internal/state"
	"torall/internal/torctl"
)

const version = "0.2.0-dev"

// daemonControl is the engine plus the boot-autostart preference exposed over
// D-Bus.
type daemonControl struct {
	*engine.Engine
	boot boot.Manager
}

func (d *daemonControl) GetAutostart(ctx context.Context) (bool, error) {
	return d.boot.Enabled(ctx)
}

func (d *daemonControl) SetAutostart(ctx context.Context, enabled bool) (bool, error) {
	return d.boot.SetEnabled(ctx, enabled)
}

func main() {
	configPath := flag.String("config", config.DefaultPath, "path to config file")
	socketPath := flag.String("socket", "/run/torall/control.sock", "Unix socket for the control API")
	stateDir := flag.String("state-dir", "/var/lib/torall", "directory for persisted state")
	dryRun := flag.Bool("dry-run", false, "use fake Tor and firewall backends; changes nothing")
	logLevel := flag.String("log-level", "info", "debug, info, warn or error")
	dbusMode := flag.String("dbus", "auto", "system, session or none")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("toralld %s\n", version)
		return
	}

	log := newLogger(*logLevel)
	if !*dryRun && os.Geteuid() != 0 {
		log.Error("toralld must run as root; start it through systemd (torall.service)")
		os.Exit(1)
	}
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Error("load config", "err", err)
		os.Exit(1)
	}

	if *dryRun {
		uid := os.Geteuid()
		if *socketPath == "/run/torall/control.sock" {
			*socketPath = filepath.Join(os.TempDir(), fmt.Sprintf("torall-dryrun-%d.sock", uid))
		}
		if *stateDir == "/var/lib/torall" {
			*stateDir = filepath.Join(os.TempDir(), fmt.Sprintf("torall-dryrun-%d-state", uid))
		}
	}

	eng, err := buildEngine(cfg, *dryRun, *stateDir, log)
	if err != nil {
		log.Error("build engine", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := eng.Start(ctx); err != nil {
		log.Error("start engine", "err", err)
		os.Exit(1)
	}
	defer eng.Close()

	control := &daemonControl{
		Engine: eng,
		boot: boot.Manager{
			Path:      boot.DefaultPath,
			Unit:      cfg.DaemonUnit(),
			Systemctl: "systemctl",
		},
	}

	// Boot autostart is opt-in. Apply the firewall before the control socket
	// becomes ready so network-online.target does not release network clients
	// before the shield is in place. Tor itself gets the normal UID exemption
	// and can bootstrap while other traffic is blocked.
	if !*dryRun && control.boot.AutoOn() {
		log.Info("boot autostart enabled")
		if _, err := eng.TurnOn(ctx, false, true); err != nil {
			log.Error("boot autostart", "err", err)
		} else {
			waitForFirewall(ctx, eng, log)
			go autoConfirm(ctx, eng, log)
		}
	}

	mode := *dbusMode
	if mode == "auto" {
		if *dryRun {
			mode = "none"
		} else {
			mode = "system"
		}
	}
	if mode != "none" && mode != "system" && mode != "session" {
		log.Error("invalid --dbus value", "value", mode)
		os.Exit(2)
	}
	if mode != "none" {
		var auth dbusapi.Authorizer = dbusapi.NewPolkit()
		if *dryRun || mode == "session" {
			auth = dbusapi.AllowAll{}
		}
		svc := &dbusapi.Service{Ctrl: control, Auth: auth, Log: log}
		if err := svc.Start(ctx, mode); err != nil {
			// Keep the root-only socket usable even if D-Bus is unavailable.
			log.Error("dbus service failed", "err", err)
		}
	}

	handler := func(reqCtx context.Context, req ipc.Request) ipc.Response {
		switch req.Command {
		case "on":
			_, err := control.TurnOn(reqCtx, req.Remote, req.AllowRemote)
			return reply(control.Status(reqCtx), err)
		case "off":
			_, err := control.TurnOff(reqCtx)
			return reply(control.Status(reqCtx), err)
		case "confirm":
			_, err := control.Confirm(reqCtx)
			return reply(control.Status(reqCtx), err)
		case "newnym":
			st, err := control.NewCircuit(reqCtx)
			return reply(st, err)
		case "status":
			return ipc.Response{OK: true, Status: statusPtr(control.Status(reqCtx))}
		default:
			return ipc.Response{Error: fmt.Sprintf("unknown command %q", req.Command)}
		}
	}

	ready := make(chan struct{})
	server := &ipc.Server{
		Path:        *socketPath,
		Handler:     handler,
		AllowedUIDs: []uint32{0},
		Log:         log,
		Ready:       ready,
	}
	if *dryRun {
		// The socket is still 0600; allow the current user for local testing.
		server.AllowedUIDs = nil
	}

	log.Info("toralld starting",
		"version", version,
		"dry_run", *dryRun,
		"socket", *socketPath,
		"state_dir", *stateDir,
		"instance", cfg.Instance,
		"dbus", mode,
	)

	errCh := make(chan error, 1)
	go func() { errCh <- server.ListenAndServe(ctx) }()

	select {
	case <-ready:
		notifyReady()
		if err := <-errCh; err != nil && !errors.Is(err, context.Canceled) {
			log.Error("control server stopped", "err", err)
			os.Exit(1)
		}
	case err := <-errCh:
		if err != nil && !errors.Is(err, context.Canceled) {
			log.Error("control server stopped before ready", "err", err)
			os.Exit(1)
		}
	}
	log.Info("toralld stopped")
}

// waitForFirewall blocks boot readiness until the fail-closed table exists (or
// the enable attempt already failed). It is best-effort: systemd still gets
// READY after the timeout so a broken firewall cannot hang the boot forever.
func waitForFirewall(ctx context.Context, eng *engine.Engine, log *slog.Logger) {
	deadline := time.Now().Add(10 * time.Second)
	for {
		st := eng.Status(ctx)
		if st.FirewallPresent {
			return
		}
		if st.Phase == state.PhaseError || st.Phase == state.PhaseOff {
			return
		}
		if time.Now().After(deadline) {
			log.Warn("boot autostart: firewall did not appear in time")
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// autoConfirm finishes a boot-time enable without a human at the keyboard.
// It only touches PENDING_CONFIRM; failures keep the normal rollback path.
func autoConfirm(ctx context.Context, eng *engine.Engine, log *slog.Logger) {
	ctx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	for {
		st := eng.Status(ctx)
		switch st.Phase {
		case state.PhasePending:
			if _, err := eng.Confirm(ctx); err != nil {
				log.Error("boot autostart: confirm failed", "err", err)
			}
			return
		case state.PhaseArming:
		default:
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// notifyReady tells systemd that the control socket is usable.
func notifyReady() {
	sock := os.Getenv("NOTIFY_SOCKET")
	if sock == "" {
		return
	}
	// Go understands the leading "@" for Linux abstract sockets; systemd
	// uses either that form or a regular /run path.
	conn, err := net.Dial("unixgram", sock)
	if err != nil {
		return
	}
	defer conn.Close()
	_, _ = conn.Write([]byte("READY=1"))
}

func buildEngine(cfg config.Config, dry bool, stateDir string, log *slog.Logger) (*engine.Engine, error) {
	store := state.Store{Dir: stateDir}

	if dry {
		log.Warn("dry-run: fake Tor and firewall, nothing will be changed")
		return engine.New(cfg, &dryrun.Tor{}, &dryrun.Firewall{}, dryrun.Checker{}, store, log), nil
	}

	tor, err := torctl.New(cfg)
	if err != nil {
		return nil, err
	}
	tor.Log = log
	return engine.New(cfg, tor, firewall.Nft{}, checks.New(), store, log), nil
}

func reply(st engine.Status, err error) ipc.Response {
	resp := ipc.Response{Status: statusPtr(st)}
	if err != nil {
		resp.Error = err.Error()
		return resp
	}
	resp.OK = true
	return resp
}

func statusPtr(st engine.Status) *engine.Status { return &st }

func newLogger(level string) *slog.Logger {
	var l slog.Level
	switch level {
	case "debug":
		l = slog.LevelDebug
	case "warn":
		l = slog.LevelWarn
	case "error":
		l = slog.LevelError
	default:
		l = slog.LevelInfo
	}
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: l}))
}
