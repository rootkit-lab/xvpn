//go:build windows

package guiprefs

import (
	"os"
	"path/filepath"
)

func defaultPath() string {
	if dir := os.Getenv("APPDATA"); dir != "" {
		return filepath.Join(dir, "XVPN", "gui.json")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(os.TempDir(), "xvpn-gui.json")
	}
	return filepath.Join(home, "AppData", "Roaming", "XVPN", "gui.json")
}
