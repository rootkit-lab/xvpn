package store

import (
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testTagDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&ServiceAccount{}, &ResourceTag{}, &OverlayNetwork{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestResourceTag_CRUD(t *testing.T) {
	db := testTagDB(t)
	sa, err := CreateServiceAccount(db, "bot", 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	tags, err := UpsertResourceTags(db, "sa", sa.PublicID, map[string]string{"env": "prod", "team": "ops"})
	if err != nil {
		t.Fatal(err)
	}
	if tags["env"] != "prod" || tags["team"] != "ops" {
		t.Fatalf("%v", tags)
	}
	got, err := ListResourceTags(db, PrefixServiceAccount, sa.PublicID)
	if err != nil || got["env"] != "prod" {
		t.Fatalf("%v %v", got, err)
	}
	if err := DeleteResourceTag(db, "sa", sa.PublicID, "env"); err != nil {
		t.Fatal(err)
	}
	got, _ = ListResourceTags(db, "sa", sa.PublicID)
	if _, ok := got["env"]; ok {
		t.Fatal("env should be gone")
	}
	if err := ResourceExists(db, "sa", "sa-missing"); err != ErrResourceNotFound {
		t.Fatalf("expected not found, got %v", err)
	}
	if _, err := UpsertResourceTags(db, "xc", "xc-abc", map[string]string{"a": "b"}); err != ErrUnsupportedResourceType {
		t.Fatalf("expected unsupported, got %v", err)
	}
	tags, err = UpsertResourceTags(db, "net", "net-missing", map[string]string{"a": "b"})
	if err != ErrResourceNotFound {
		t.Fatalf("expected not found for missing net, got %v %v", tags, err)
	}
}
