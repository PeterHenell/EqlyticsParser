package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/godbus/dbus/v5"

	"github.com/PeterHenell/EqlyticsParser/internal/update"
)

// hasTray reports whether this desktop shows tray icons. GNOME does not
// without an extension; a hidden window could not be found again there.
func hasTray() bool {
	conn, err := dbus.SessionBus()
	if err != nil {
		return false
	}
	var has bool
	err = conn.BusObject().Call("org.freedesktop.DBus.NameHasOwner", 0, "org.kde.StatusNotifierWatcher").Store(&has)
	return err == nil && has
}

// addToMenu writes the .desktop file and icon for this copy of the program.
func addToMenu() error {
	exe, err := update.Executable()
	if err != nil {
		return err
	}
	data := os.Getenv("XDG_DATA_HOME")
	if data == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		data = filepath.Join(home, ".local", "share")
	}
	iconPath := filepath.Join(data, "icons", "hicolor", "256x256", "apps", appID+".png")
	entryPath := filepath.Join(data, "applications", appID+".desktop")
	for path, content := range map[string][]byte{iconPath: icon, entryPath: []byte(desktopEntry(exe))} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			return err
		}
	}
	fmt.Println("Eqlytics is in your application menu. Run this again if you move the program.")
	return nil
}

func desktopEntry(exe string) string {
	// Quoted as the Desktop Entry specification asks: first for Exec, then
	// for a string value.
	exe = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", `$`, `\$`).Replace(exe)
	exe = strings.ReplaceAll(strings.ReplaceAll(exe, `\`, `\\`), "%", "%%")
	return `[Desktop Entry]
Type=Application
Name=Eqlytics
Comment=EverQuest combat log parser
Exec="` + exe + `"
Icon=` + appID + `
Terminal=false
Categories=Game;Utility;
StartupWMClass=` + appID + `
`
}
