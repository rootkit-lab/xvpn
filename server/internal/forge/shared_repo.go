package forge

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// SharedRepoGitConfig flags passed to git subprocesses so loose objects and
// ref updates stay group-writable (git user + xvpn-server share group xvpn).
const SharedRepoGitConfig = "core.sharedRepository=group"

// ConfigureSharedRepo sets group-shared mode on a bare repo and fixes
// permissions on existing paths. Safe to call repeatedly (InitBare, ops).
func ConfigureSharedRepo(dir string) error {
	dir = filepath.Clean(dir)
	bin, err := LookGit()
	if err != nil {
		return err
	}
	cfg := exec.Command(bin, "--git-dir="+dir, "config", "core.sharedRepository", "group")
	if out, err := cfg.CombinedOutput(); err != nil {
		return fmt.Errorf("config core.sharedRepository: %s: %w", strings.TrimSpace(string(out)), err)
	}
	for _, rel := range []string{".", "objects", "refs", "info", "hooks"} {
		target := dir
		if rel != "." {
			target = filepath.Join(dir, rel)
		}
		if _, err := os.Stat(target); err != nil {
			continue
		}
		ch := exec.Command("chmod", "-R", "g+rwX", target)
		if out, err := ch.CombinedOutput(); err != nil {
			return fmt.Errorf("chmod %s: %s: %w", rel, strings.TrimSpace(string(out)), err)
		}
	}
	setgid := exec.Command("find", dir, "-type", "d", "-exec", "chmod", "g+s", "{}", "+")
	if out, err := setgid.CombinedOutput(); err != nil {
		return fmt.Errorf("setgid dirs: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}
