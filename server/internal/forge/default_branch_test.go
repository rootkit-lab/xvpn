package forge

import (
	"testing"
)

func TestSetAndReadDefaultBranch(t *testing.T) {
	if _, err := LookGit(); err != nil {
		t.Skip("git não está no PATH")
	}
	root := t.TempDir()
	if err := InitBare(root, "xcorp/lab"); err != nil {
		t.Fatal(err)
	}
	seedTwoBranches(t, root, "xcorp/lab")
	if err := SetDefaultBranch(root, "xcorp/lab", "feat"); err != nil {
		t.Fatalf("set feat: %v", err)
	}
	got, err := ReadSymbolicHEAD(root, "xcorp/lab")
	if err != nil || got != "feat" {
		t.Fatalf("read: %q %v", got, err)
	}
	if err := SetDefaultBranch(root, "xcorp/lab", "main"); err != nil {
		t.Fatalf("set main: %v", err)
	}
	if err := SetDefaultBranch(root, "xcorp/lab", "ghost"); err != ErrBranchMissing {
		t.Fatalf("ghost: %v", err)
	}
}
