package guiprefs_test

import (
	"path/filepath"
	"testing"

	"github.com/rootkit-lab/xvpn/client/internal/guiprefs"
)

func TestSaveLoadCloseBehavior(t *testing.T) {
	dir := t.TempDir()
	guiprefs.SetPathForTest(filepath.Join(dir, "gui.json"))
	t.Cleanup(func() { guiprefs.SetPathForTest("") })

	saved, err := guiprefs.Save(guiprefs.Prefs{CloseBehavior: guiprefs.CloseTray})
	if err != nil {
		t.Fatal(err)
	}
	if saved.CloseBehavior != guiprefs.CloseTray {
		t.Fatalf("got %q", saved.CloseBehavior)
	}
	got := guiprefs.Load()
	if got.CloseBehavior != guiprefs.CloseTray {
		t.Fatalf("load got %q", got.CloseBehavior)
	}
}

func TestNormalizeUnknown(t *testing.T) {
	dir := t.TempDir()
	guiprefs.SetPathForTest(filepath.Join(dir, "gui.json"))
	t.Cleanup(func() { guiprefs.SetPathForTest("") })

	saved, err := guiprefs.Save(guiprefs.Prefs{CloseBehavior: "nope"})
	if err != nil {
		t.Fatal(err)
	}
	if saved.CloseBehavior != guiprefs.CloseAsk {
		t.Fatalf("want ask, got %q", saved.CloseBehavior)
	}
}
