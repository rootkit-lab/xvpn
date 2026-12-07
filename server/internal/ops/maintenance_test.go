package ops

import (
	"path/filepath"
	"testing"
)

func TestMaintenanceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "maintenance.json")

	f, err := ReadMaintenance(path)
	if err != nil || f.Active {
		t.Fatalf("missing file: %+v %v", f, err)
	}

	if err := WriteMaintenanceActive(path, ""); err != nil {
		t.Fatal(err)
	}
	f, err = ReadMaintenance(path)
	if err != nil || !f.Active || f.Message != DefaultMaintenanceMessage {
		t.Fatalf("active: %+v %v", f, err)
	}
	if f.StartedAt == "" {
		t.Fatal("started_at vazio")
	}

	if err := ClearMaintenance(path); err != nil {
		t.Fatal(err)
	}
	f, err = ReadMaintenance(path)
	if err != nil || f.Active {
		t.Fatalf("cleared: %+v %v", f, err)
	}
}

func TestReadMaintenanceEmptyPath(t *testing.T) {
	f, err := ReadMaintenance("")
	if err != nil || f.Active {
		t.Fatalf("%+v %v", f, err)
	}
}
