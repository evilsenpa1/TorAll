package gui

import (
	"os"
	"strings"
)

// TrayUnsupportedByDesktop reports whether the current session should run
// window-only because its tray cannot be trusted.
//
// GNOME Shell has no native tray. Ubuntu provides an AppIndicator extension,
// but on Ubuntu 26.04 (GNOME Shell 50) it can register an item and then drop
// it, leaving a hidden window with no visible icon. Other GNOME-derived
// desktops with their own tray (Budgie, Unity, Cinnamon, MATE, Pantheon) are
// deliberately not included.
func TrayUnsupportedByDesktop() bool {
	return GNOMEWithoutTray(sessionDesktop())
}

// GNOMEWithoutTray reports whether desktop names a GNOME Shell session that
// should run window-only. The value is usually XDG_CURRENT_DESKTOP
// ("ubuntu:GNOME", "GNOME-Classic:GNOME", ...).
func GNOMEWithoutTray(desktop string) bool {
	desktop = strings.ToLower(strings.TrimSpace(desktop))
	if desktop == "" {
		return false
	}
	if desktop == "ubuntu" {
		// Ubuntu's default session is GNOME; DESKTOP_SESSION often carries
		// only this value.
		return true
	}
	for _, other := range []string{
		"budgie", "unity", "cinnamon", "mate", "pantheon",
		"kde", "plasma", "xfce", "lxde", "lxqt",
	} {
		if strings.Contains(desktop, other) {
			return false
		}
	}
	for _, part := range strings.FieldsFunc(desktop, func(r rune) bool {
		return r == ':' || r == ';' || r == ','
	}) {
		if strings.Contains(part, "gnome") {
			return true
		}
	}
	return false
}

func sessionDesktop() string {
	if desktop := os.Getenv("XDG_CURRENT_DESKTOP"); desktop != "" {
		return desktop
	}
	return os.Getenv("DESKTOP_SESSION")
}
