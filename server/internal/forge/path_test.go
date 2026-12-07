package forge

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepoPathRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	if _, err := RepoPath(root, "../etc"); err == nil {
		t.Fatal("traversal deveria falhar")
	}
	if _, err := RepoPath(root, "xchat"); err == nil {
		t.Fatal("path plano deveria falhar")
	}
	dir, err := RepoPath(root, "xcorp/xchat")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(dir, filepath.Clean(root)) || !strings.HasSuffix(dir, filepath.Join("xcorp", "xchat.git")) {
		t.Fatalf("path inesperado: %s", dir)
	}
}

func TestMoveAndRemoveBare(t *testing.T) {
	root := t.TempDir()
	if err := InitBare(root, "xcorp/lab"); err != nil {
		t.Fatal(err)
	}
	if err := MoveBare(root, "xcorp/lab", "acme/lab"); err != nil {
		t.Fatal(err)
	}
	if Exists(root, "xcorp/lab") || !Exists(root, "acme/lab") {
		t.Fatal("move falhou")
	}
	if err := RemoveBare(root, "acme/lab"); err != nil {
		t.Fatal(err)
	}
	if Exists(root, "acme/lab") {
		t.Fatal("remove falhou")
	}
}

func TestCloneBare(t *testing.T) {
	root := t.TempDir()
	if err := InitBare(root, "xcorp/lab"); err != nil {
		t.Fatal(err)
	}
	if err := CloneBare(root, "xcorp/lab", "acme/lab"); err != nil {
		t.Fatal(err)
	}
	if !Exists(root, "acme/lab") {
		t.Fatal("clone não criou destino")
	}
	if err := CloneBare(root, "xcorp/lab", "acme/lab"); !errors.Is(err, os.ErrExist) {
		t.Fatalf("segundo clone deveria ErrExist, veio %v", err)
	}
}
