package gui

import "testing"

func TestGNOMEWithoutTray(t *testing.T) {
	tests := []struct {
		name    string
		desktop string
		want    bool
	}{
		{"ubuntu gnome", "ubuntu:GNOME", true},
		{"vanilla gnome", "GNOME", true},
		{"gnome classic", "GNOME-Classic:GNOME", true},
		{"lowercase", "gnome", true},
		{"pop os", "pop:GNOME", true},
		{"kde", "KDE", false},
		{"plasma", "plasma", false},
		{"xfce", "XFCE", false},
		{"budgie", "Budgie:GNOME", false},
		{"unity", "Unity:Unity7:ubuntu", false},
		{"cinnamon", "X-Cinnamon", false},
		{"mate", "MATE", false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := GNOMEWithoutTray(tt.desktop); got != tt.want {
				t.Errorf("GNOMEWithoutTray(%q) = %v, want %v", tt.desktop, got, tt.want)
			}
		})
	}
}

func TestTrayUnsupportedByDesktopFallsBackToSession(t *testing.T) {
	t.Setenv("XDG_CURRENT_DESKTOP", "")
	t.Setenv("DESKTOP_SESSION", "ubuntu")
	if !TrayUnsupportedByDesktop() {
		t.Error("ubuntu session should run window-only")
	}

	t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
	t.Setenv("DESKTOP_SESSION", "plasma")
	if TrayUnsupportedByDesktop() {
		t.Error("KDE session should keep the tray")
	}
}
