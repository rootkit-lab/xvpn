package monitor

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCheckGitMount_missingDir(t *testing.T) {
	r := &Runner{GitDir: filepath.Join(t.TempDir(), "missing")}
	res := r.checkGitMount()
	if res.Status != StatusCritical {
		t.Fatalf("status = %q, want critical", res.Status)
	}
}

func TestCheckGitMount_okWithXcorp(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "xcorp"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := &Runner{GitDir: dir}
	res := r.checkGitMount()
	if res.Status != StatusOK {
		t.Fatalf("status = %q, want ok", res.Status)
	}
}

func TestCheckGitMount_warnWithoutXcorp(t *testing.T) {
	dir := t.TempDir()
	r := &Runner{GitDir: dir}
	res := r.checkGitMount()
	if res.Status != StatusWarn {
		t.Fatalf("status = %q, want warn", res.Status)
	}
}

func TestCheckMongoData_skippedWhenDown(t *testing.T) {
	r := &Runner{}
	res := r.checkMongoData()
	if res.Status != StatusSkipped {
		t.Fatalf("status = %q, want skipped", res.Status)
	}
}

func TestRegistryProbeURL_default(t *testing.T) {
	t.Setenv("XVPN_REGISTRY_INTERNAL_URL", "")
	if got := registryProbeURL(); got != defaultRegistryProbeURL {
		t.Fatalf("got %q want %q", got, defaultRegistryProbeURL)
	}
}

func TestRegistryProbeURL_env(t *testing.T) {
	t.Setenv("XVPN_REGISTRY_INTERNAL_URL", "http://127.0.0.1:5000")
	if got := registryProbeURL(); got != "http://127.0.0.1:5000/v2/" {
		t.Fatalf("got %q", got)
	}
}

func TestIsPagesCorpHost(t *testing.T) {
	if !isPagesCorpHost("pages.corp.ihuull.com") {
		t.Fatal("expected pages host")
	}
	if isPagesCorpHost("xgit.corp.ihuull.com") {
		t.Fatal("xgit is not pages")
	}
}

func TestCheckWireGuard_nilWG(t *testing.T) {
	r := &Runner{}
	res := r.checkWireGuard()
	if len(res) != 1 || res[0].Status != StatusSkipped {
		t.Fatalf("got %+v", res)
	}
}
