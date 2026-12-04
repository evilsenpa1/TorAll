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
	"time"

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

const appVersion = "0.2.0-dev"

// GuiService is the Wails-facing wrapper around gui.Service. Keeping the
// wrappers in package main makes the generated binding names stable
// (main.GuiService.*).
type GuiService struct {
	*gui.Service
}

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

func (s *GuiService) Version(context.Context) string { return appVersion }

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	core := gui.New(nil, nil, config.DefaultPath, gui.DefaultSettingsPath(), log)
	svc := &GuiService{Service: core}
	defer core.Close()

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
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		window.Hide()
		e.Cancel()
	})

	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon())
	tray.SetTooltip("TorAll")
	tray.OnClick(func() { toggleWindow(window) })

	menu := app.NewMenu()
	statusItem := menu.Add("TorAll: запуск...").SetEnabled(false)
	toggleItem := menu.Add("Включить")
	toggleItem.OnClick(func(*application.Context) {
		go runToggle(svc, log)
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

	window.Show()
	go monitor(app, svc, statusItem, toggleItem, menu)

	if err := app.Run(); err != nil {
		log.Error("gui exited", "err", err)
		os.Exit(1)
	}
}

func runToggle(svc *GuiService, log *slog.Logger) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := svc.Toggle(ctx); err != nil {
		log.Warn("tray toggle failed", "err", err)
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
			statusItem.SetLabel("TorAll: нет связи")
			toggleItem.SetEnabled(false)
			menu.Update()
			app.Event.Emit("torall:status-error", err.Error())
			continue
		}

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
		app.Event.Emit("torall:status", st)
		if last != "" && last != st.Phase {
			app.Event.Emit("torall:phase", string(st.Phase))
		}
		last = st.Phase
	}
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
