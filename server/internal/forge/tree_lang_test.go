package forge

import "testing"

func TestLanguageStatsCAndCpp(t *testing.T) {
	if _, err := LookGit(); err != nil {
		t.Skip("git não está no PATH")
	}
	root := t.TempDir()
	if err := InitBare(root, "xcorp/lab"); err != nil {
		t.Fatal(err)
	}
	// Conteúdo com tamanhos distintos: C deve ficar à frente de C++ e Go.
	cSrc := "int main(void) { return 0; }\n" // ~28 bytes
	hSrc := "/* header */\n#ifndef X_H\n#define X_H\nvoid f(void);\n#endif\n"
	cppSrc := "int x(){return 1;}\n"
	goSrc := "package main\n"
	_, err := CommitFiles(root, "xcorp/lab", CommitFilesOpts{
		Files: []FileContent{
			{Path: "main.c", Content: cSrc + cSrc + cSrc + cSrc},
			{Path: "util.h", Content: hSrc},
			{Path: "lib.cpp", Content: cppSrc},
			{Path: "tiny.go", Content: goSrc},
		},
		Message: "chore: seed C/C++",
	})
	if err != nil {
		t.Fatal(err)
	}
	stats, err := LanguageStats(root, "xcorp/lab", "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) == 0 {
		t.Fatal("esperava LanguageStats não vazio")
	}
	byName := map[string]LangStat{}
	for _, s := range stats {
		byName[s.Name] = s
	}
	c, ok := byName["C"]
	if !ok || c.Bytes <= 0 || c.Pct <= 0 {
		t.Fatalf("esperava LangStat C: %+v", stats)
	}
	if _, ok := byName["C++"]; !ok {
		t.Fatalf("esperava C++: %+v", stats)
	}
	if PrimaryLanguage(root, "xcorp/lab") != "C" {
		t.Fatalf("PrimaryLanguage=%q want C (stats=%+v)", PrimaryLanguage(root, "xcorp/lab"), stats)
	}
}
