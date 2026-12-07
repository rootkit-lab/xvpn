package api

import (
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestLabelColorPrefixes(t *testing.T) {
	if got := labelColor("area/suite"); got != "006b75" {
		t.Fatalf("area: %q", got)
	}
	if got := labelColor("phase/active"); got != "5319e7" {
		t.Fatalf("phase: %q", got)
	}
	if got := labelColor("custom"); got == "" {
		t.Fatal("expected hash color")
	}
}

func TestNormalizeColumnNames(t *testing.T) {
	cols, err := normalizeColumnNames([]string{"Up Next", "Shipped", " up next "})
	if err == nil {
		t.Fatal("expected duplicate error")
	}
	cols, err = normalizeColumnNames([]string{"Up Next", "Exploring", "Shipped", "Paused"})
	if err != nil {
		t.Fatal(err)
	}
	if len(cols) != 4 || cols[0] != "Up Next" {
		t.Fatalf("cols: %v", cols)
	}
}

func TestWorkTemplateRoadmap(t *testing.T) {
	layout, cols, ok := workTemplate("roadmap")
	if !ok || layout != "board" {
		t.Fatalf("layout: %q ok=%v", layout, ok)
	}
	if len(cols) != 4 || cols[0] != "Up Next" || cols[2] != "Shipped" {
		t.Fatalf("cols: %v", cols)
	}
}

func TestResolveCreateColumnsOverride(t *testing.T) {
	cols, err := resolveCreateColumns("roadmap", []string{"A", "B"})
	if err != nil {
		t.Fatal(err)
	}
	if len(cols) != 2 {
		t.Fatalf("cols: %v", cols)
	}
	cols, err = resolveCreateColumns("roadmap", nil)
	if err != nil || len(cols) != 4 {
		t.Fatalf("preset: %v err=%v", cols, err)
	}
}

func TestPatchWorkProjectColumnsRename(t *testing.T) {
	app, _, _ := setupGitApp(t)
	admin := createTestUserWithRole(t, app, "coladm", "senha-coladm-ok", store.RoleAdmin)
	wp := store.WorkProject{ProjectID: 1, Number: 1, Title: "t", Columns: []string{"Todo", "Done"}, AuthorID: admin.ID, OwnerUserID: admin.ID}
	if err := app.Store.DB.Create(&wp).Error; err != nil {
		t.Fatal(err)
	}
	item := store.WorkItem{WorkProjectID: wp.ID, Title: "x", Column: "Todo", AuthorID: admin.ID}
	if err := app.Store.DB.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	to := "Up Next"
	st, msg, err := app.patchWorkProjectColumns(app.Store.DB, &wp, patchWorkProjectRequest{
		RenameColumn: &renameColumnRequest{From: "Todo", To: to},
	})
	if err != nil || st != 0 {
		t.Fatalf("st=%d msg=%q err=%v", st, msg, err)
	}
	var saved store.WorkItem
	if err := app.Store.DB.First(&saved, item.ID).Error; err != nil {
		t.Fatal(err)
	}
	if saved.Column != to {
		t.Fatalf("column: %q", saved.Column)
	}
}
