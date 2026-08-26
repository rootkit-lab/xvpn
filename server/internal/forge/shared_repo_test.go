package forge

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestConfigureSharedRepo(t *testing.T) {
	if _, err := LookGit(); err != nil {
		t.Skip("git not found")
	}
	root := t.TempDir()
	if err := InitBare(root, "xcorp/lab"); err != nil {
		t.Fatal(err)
	}
	dir, err := RepoPath(root, "xcorp/lab")
	if err != nil {
		t.Fatal(err)
	}
	bin, _ := LookGit()
	out, err := exec.Command(bin, "--git-dir="+dir, "config", "core.sharedRepository").Output()
	if err != nil || string(out) != "group\n" {
		t.Fatalf("sharedRepository: %q err=%v", out, err)
	}
	fi, err := os.Stat(filepath.Join(dir, "objects"))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&0o0070 == 0 {
		t.Fatalf("objects not group-writable: %o", fi.Mode()&0o7777)
	}
}
