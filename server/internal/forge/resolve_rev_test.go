package forge

import (
	"testing"
)

func TestResolveRevFullSHA(t *testing.T) {
	if _, err := LookGit(); err != nil {
		t.Skip("git não está no PATH")
	}
	root := t.TempDir()
	if err := InitBare(root, "xcorp/lab"); err != nil {
		t.Fatal(err)
	}
	res, err := CommitFiles(root, "xcorp/lab", CommitFilesOpts{
		Files:   []FileContent{{Path: "README.md", Content: "hi\n"}},
		Message: "init",
	})
	if err != nil {
		t.Fatal(err)
	}
	head := res.SHA
	got, err := resolveRev(root, "xcorp/lab", head)
	if err != nil {
		t.Fatalf("full sha: %v", err)
	}
	if got != head {
		t.Fatalf("got %s want %s", got, head)
	}
	short := head[:12]
	got, err = resolveRev(root, "xcorp/lab", short)
	if err != nil {
		t.Fatalf("short sha: %v", err)
	}
	if got != head {
		t.Fatalf("short got %s want %s", got, head)
	}
}
