//go:build gui

// Command torall-gui is the unprivileged TorAll desktop UI.
//
// Build it with -tags gui and CGO enabled. The normal build (without the tag)
// uses stub.go and does not need GTK/WebKit development packages.
package main

import (
	"bytes"
	"context"
	"embed"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"torall/internal/checks"
	"torall/internal/config"
	"torall/internal/engine"
	"torall/internal/gui"
	"torall/internal/state"
)

//go:embed all:assets
var assets embed.FS

const appVersion = "0.2.0"

// GuiService is the Wails-facing wrapper around gui.Service. Keeping the
// wrappers in package main makes the generated binding names stable
// (main.GuiService.*).
type GuiService struct {
	*gui.Service
	trayAvailable bool
}

// SetTrayAvailable is called once before the app starts.
func (s *GuiService) SetTrayAvailable(ok bool) { s.trayAvailable = ok }

// TrayAvailable tells the frontend whether closing the window can hide to a
// tray icon. Without StatusNotifierItem, closing quits instead of leaving an
// invisible process behind.
func (s *GuiService) TrayAvailable(context.Context) bool { return s.trayAvailable }

func (s *GuiService) Status(ctx context.Context) (engine.Status, error) {
	return s.Service.Status(ctx)
}

func (s *GuiService) Toggle(ctx context.Context) (engine.Status, error) {
	return s.Service.Toggle(ctx)
}

func (s *GuiService) TurnOn(ctx context.Context) (engine.Status, error) {
	return s.Service.TurnOn(ctx)
}

func (s *GuiService) TurnOff(ctx context.Context) (engine.Status, error) {
	return s.Service.TurnOff(ctx)
}

func (s *GuiService) Confirm(ctx context.Context) (engine.Status, error) {
	return s.Service.Confirm(ctx)
}

func (s *GuiService) NewNym(ctx context.Context) (engine.Status, error) {
	return s.Service.NewNym(ctx)
}

func (s *GuiService) Check(ctx context.Context) checks.Report {
	return s.Service.Check(ctx)
}

func (s *GuiService) ConfigSummary(ctx context.Context) (gui.ConfigSummary, error) {
	return s.Service.ConfigSummary(ctx)
}

func (s *GuiService) GetSettings(ctx context.Context) gui.Settings {
	return s.Service.GetSettings(ctx)
}

func (s *GuiService) SetNotifications(ctx context.Context, enabled bool) (gui.Settings, error) {
	return s.Service.SetNotifications(ctx, enabled)
}

func (s *GuiService) GetAutostart(ctx context.Context) (bool, error) {
	return s.Service.GetAutostart(ctx)
}

func (s *GuiService) SetAutostart(ctx context.Context, enabled bool) (bool, error) {
	return s.Service.SetAutostart(ctx, enabled)
}

func (s *GuiService) Version(context.Context) string { return appVersion }

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	core := gui.New(nil, nil, config.DefaultPath, gui.DefaultSettingsPath(), log)
	svc := &GuiService{Service: core}
	defer core.Close()

	trayOK := trayUsable(log)
	svc.SetTrayAvailable(trayOK)

	var windowPtr atomic.Pointer[application.WebviewWindow]
	app := application.New(application.Options{
		Name:        "TorAll",
		Description: "One-switch transparent Tor shield",
		Services: []application.Service{
			application.NewService(svc),
		},
		Assets: application.AssetOptions{
			Handler: application.BundledAssetFileServer(assets),
		},
		Mac: application.MacOptions{
			ActivationPolicy: application.ActivationPolicyAccessory,
		},
		// A second launch (for example from GNOME Activities after the window
		// was hidden) must bring the existing window back instead of leaving
		// the user with an orphaned process.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "org.torall.TorAll",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if w := windowPtr.Load(); w != nil {
					showWindow(w)
				}
			},
		},
	})

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "TorAll",
		Width:            460,
		Height:           700,
		MinWidth:         420,
		MinHeight:        600,
		BackgroundColour: application.NewRGB(15, 18, 24),
		URL:              "/",
	})
	windowPtr.Store(window)
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if trayOK {
			window.Hide()
			e.Cancel()
			return
		}
		// Without a tray, hiding would leave an invisible process. Quit.
		app.Quit()
	})

	var statusItem, toggleItem *application.MenuItem
	var menu *application.Menu
	if trayOK {
		tray := app.SystemTray.New()
		tray.SetIcon(trayIcon())
		// SetLabel becomes the StatusNotifierItem Id/Title. Without it Wails
		// falls back to "Wails", which confuses AppIndicator hosts that map
		// the item back to a desktop entry.
		tray.SetLabel("TorAll")
		tray.SetTooltip("TorAll")
		tray.OnClick(func() { toggleWindow(window) })

		menu = app.NewMenu()
		statusItem = menu.Add("TorAll: запуск...").SetEnabled(false)
		toggleItem = menu.Add("Включить")
		toggleItem.OnClick(func(*application.Context) {
			// Never arm from a single tray click. Show the window and let the
			// user confirm in the explicit modal.
			showWindow(window)
			app.Event.Emit("torall:request-toggle")
		})
		menu.Add("Открыть").OnClick(func(*application.Context) {
			showWindow(window)
		})
		menu.Add("Проверить защиту").OnClick(func(*application.Context) {
			showWindow(window)
			app.Event.Emit("torall:check-requested")
		})
		menu.AddSeparator()
		menu.Add("Выход").OnClick(func(*application.Context) {
			app.Quit()
		})
		tray.SetMenu(menu)
	}

	window.Show()
	go monitor(app, svc, statusItem, toggleItem, menu)

	if err := app.Run(); err != nil {
		log.Error("gui exited", "err", err)
		os.Exit(1)
	}
}

func monitor(app *application.App, svc *GuiService, statusItem, toggleItem *application.MenuItem, menu *application.Menu) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	var last state.Phase
	for range ticker.C {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		st, err := svc.Status(ctx)
		cancel()
		if err != nil {
			if statusItem != nil {
				statusItem.SetLabel("TorAll: нет связи")
				toggleItem.SetEnabled(false)
				menu.Update()
			}
			app.Event.Emit("torall:status-error", err.Error())
			continue
		}

		if statusItem != nil {
			statusItem.SetLabel("TorAll: " + phaseLabel(st.Phase))
			toggleItem.SetEnabled(st.Phase != state.PhaseArming)
			switch st.Phase {
			case state.PhaseOn:
				toggleItem.SetLabel("Выключить")
			case state.PhasePending:
				toggleItem.SetLabel("Подтвердить")
			case state.PhaseArming:
				toggleItem.SetLabel("Включение...")
			default:
				toggleItem.SetLabel("Включить")
			}
			menu.Update()
		}
		app.Event.Emit("torall:status", st)
		if last != "" && last != st.Phase {
			app.Event.Emit("torall:phase", string(st.Phase))
		}
		last = st.Phase
	}
}

// trayOverrideEnv forces the tray decision: 1/true/on or 0/false/off.
const trayOverrideEnv = "TORALL_GUI_TRAY"

// trayUsable decides whether the window may hide to a tray icon. A live
// StatusNotifierWatcher is necessary but not sufficient: GNOME has no native
// tray, and the Ubuntu AppIndicator extension shipped with Ubuntu 26.04
// (GNOME Shell 50) is known to register items and then drop them. Hiding the
// window there leaves an invisible process, so GNOME runs window-only unless
// the user explicitly opts in.
func trayUsable(log *slog.Logger) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(trayOverrideEnv))) {
	case "1", "true", "yes", "on":
		log.Info("tray forced by " + trayOverrideEnv)
		return statusNotifierAvailable()
	case "0", "false", "no", "off":
		log.Info("tray disabled by " + trayOverrideEnv)
		return false
	}

	if gui.TrayUnsupportedByDesktop() {
		log.Warn("GNOME session detected; running window-only",
			"reason", "GNOME has no native tray and the Ubuntu 26.04 AppIndicator extension can drop items",
			"override", trayOverrideEnv+"=1")
		return false
	}
	if !statusNotifierAvailable() {
		log.Warn("no StatusNotifierItem host; window close will quit instead of hiding")
		return false
	}
	return true
}

func statusNotifierAvailable() bool {
	conn, err := dbus.SessionBus()
	if err != nil {
		return false
	}
	defer conn.Close()

	var has bool
	err = conn.BusObject().
		Call("org.freedesktop.DBus.NameHasOwner", 0, "org.kde.StatusNotifierWatcher").
		Store(&has)
	return err == nil && has
}

func phaseLabel(p state.Phase) string {
	switch p {
	case state.PhaseOn:
		return "включено"
	case state.PhasePending:
		return "подтвердите"
	case state.PhaseArming:
		return "включение..."
	case state.PhaseDegraded:
		return "трафик заблокирован"
	case state.PhaseError:
		return "ошибка"
	default:
		return "выключено"
	}
}

func showWindow(w application.Window) {
	w.Show()
	w.Focus()
}

func toggleWindow(w application.Window) {
	if w.IsVisible() {
		w.Hide()
		return
	}
	w.Show()
	w.Focus()
}

// trayIcon draws a simple green circle with a white check mark. It avoids
// shipping a binary asset and stays readable in light and dark trays.
func trayIcon() []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	green := color.NRGBA{R: 46, G: 204, B: 113, A: 255}
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx := float64(x-size/2) + 0.5
			dy := float64(y-size/2) + 0.5
			if dx*dx+dy*dy <= 13*13 {
				img.SetNRGBA(x, y, green)
			}
		}
	}

	// Check mark: short down-right stroke, then a longer up-right stroke.
	line := func(x0, y0, x1, y1 int) {
		steps := 16
		for i := 0; i <= steps; i++ {
			t := float64(i) / float64(steps)
			x := x0 + int(float64(x1-x0)*t)
			y := y0 + int(float64(y1-y0)*t)
			for oy := -1; oy <= 1; oy++ {
				for ox := -1; ox <= 1; ox++ {
					if x+ox >= 0 && x+ox < size && y+oy >= 0 && y+oy < size {
						img.SetNRGBA(x+ox, y+oy, white)
					}
				}
			}
		}
	}
	line(9, 16, 14, 21)
	line(14, 21, 23, 10)

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}
