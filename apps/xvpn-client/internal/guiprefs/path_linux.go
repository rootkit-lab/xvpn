//go:build linux

package guiprefs

import (
	"os"
	"path/filepath"
)

func defaultPath() string {
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "xvpn", "gui.json")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join("/tmp", "xvpn-gui.json")
	}
	return filepath.Join(home, ".config", "xvpn", "gui.json")
}
