package forge

import (
	"strings"
	"testing"
)

func TestDiffDetailed_branches(t *testing.T) {
	if _, err := LookGit(); err != nil {
		t.Skip("git not found")
	}
	root := t.TempDir()
	if err := InitBare(root, "xcorp/lab"); err != nil {
		t.Fatal(err)
	}
	seedTwoBranches(t, root, "xcorp/lab")
	d, err := DiffDetailed(root, "xcorp/lab", "main", "feat")
	if err != nil {
		t.Fatalf("DiffDetailed: %v", err)
	}
	if d.Additions < 1 {
		t.Fatalf("expected additions, got %+v", d)
	}
	if len(d.Files) < 1 {
		t.Fatalf("expected files, got %+v", d.Files)
	}
	found := false
	for _, f := range d.Files {
		if f.Path == "feat.txt" && f.Status == "added" && f.Patch != "" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing feat.txt entry: %+v", d.Files)
	}
	if !strings.Contains(d.Diff, "feat.txt") {
		t.Fatalf("unified diff missing feat.txt")
	}
}

func TestSplitUnifiedDiff_andParseNumstat(t *testing.T) {
	raw := `diff --git a/foo.go b/foo.go
index abc..def 100644
--- a/foo.go
+++ b/foo.go
@@ -1 +1,2 @@
 package main
+line
diff --git a/bar.txt b/bar.txt
new file mode 100644
--- /dev/null
+++ b/bar.txt
@@ -0,0 +1 @@
+hello
`
	patches := splitUnifiedDiff(raw)
	if len(patches) != 2 {
		t.Fatalf("expected 2 patches, got %d", len(patches))
	}
	if _, ok := patches["foo.go"]; !ok {
		t.Fatalf("missing foo.go patch")
	}
	if _, ok := patches["bar.txt"]; !ok {
		t.Fatalf("missing bar.txt patch")
	}

	stats := parseNumstat("3\t1\tfoo.go\n-\t-\tbinary.bin\n")
	if stats["foo.go"].add != 3 || stats["foo.go"].del != 1 {
		t.Fatalf("unexpected stats for foo.go: %+v", stats["foo.go"])
	}
}
