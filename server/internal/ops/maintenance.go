// Package ops holds operational helpers (deploy maintenance flag, etc.).
package ops

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// DefaultMaintenanceMessage is shown on all frontends during deploy.
const DefaultMaintenanceMessage = "Sistema em manutenção — atualização em andamento"

// DefaultMaintenanceFile is served by Nginx even when xvpn-server is down
// (www-readable path outside /opt/xvpn).
const DefaultMaintenanceFile = "/var/www/xvpn-maintenance/maintenance.json"

// MaintenanceFlag is the JSON written by deploy and read by API / Nginx.
type MaintenanceFlag struct {
	Active    bool   `json:"active"`
	Message   string `json:"message,omitempty"`
	StartedAt string `json:"started_at,omitempty"`
}

// ReadMaintenance returns the flag. Missing file → inactive (no error).
func ReadMaintenance(path string) (MaintenanceFlag, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return MaintenanceFlag{}, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return MaintenanceFlag{}, nil
		}
		return MaintenanceFlag{}, err
	}
	var f MaintenanceFlag
	if err := json.Unmarshal(raw, &f); err != nil {
		return MaintenanceFlag{}, err
	}
	if f.Active && strings.TrimSpace(f.Message) == "" {
		f.Message = DefaultMaintenanceMessage
	}
	return f, nil
}

// WriteMaintenanceActive creates the flag file (and parent dir).
func WriteMaintenanceActive(path, message string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	if strings.TrimSpace(message) == "" {
		message = DefaultMaintenanceMessage
	}
	f := MaintenanceFlag{
		Active:    true,
		Message:   message,
		StartedAt: time.Now().UTC().Format(time.RFC3339),
	}
	return writeFlag(path, f)
}

// ClearMaintenance writes active:false (idempotent). Prefer leave a file so
// Nginx keeps serving JSON instead of 404 during races.
func ClearMaintenance(path string) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil
	}
	return writeFlag(path, MaintenanceFlag{Active: false})
}

func writeFlag(path string, f MaintenanceFlag) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
