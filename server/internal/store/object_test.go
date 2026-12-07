package store

import (
	"errors"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestNormalizeObjectPrefix(t *testing.T) {
	p, err := NormalizeObjectPrefix("ES-CK")
	if err != nil || p != "es-ck" {
		t.Fatalf("got %q %v", p, err)
	}
	if _, err := NormalizeObjectPrefix("evil"); !errors.Is(err, ErrInvalidObjectPrefix) {
		t.Fatalf("want ErrInvalidObjectPrefix, got %v", err)
	}
	if _, err := NormalizeObjectPrefix("../x"); err == nil {
		t.Fatal("expected rejection")
	}
}

func TestAssertObjectPrefixQuota(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:objquota?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&ObjectMeta{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&ObjectMeta{
		SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		Prefix: "es-ck", Size: 100, RelPath: "blobs/aa/aa…",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := AssertObjectPrefixQuota(db, "es-ck", 50, 200); err != nil {
		t.Fatalf("within quota: %v", err)
	}
	if err := AssertObjectPrefixQuota(db, "es-ck", 101, 200); !errors.Is(err, ErrObjectQuotaExceeded) {
		t.Fatalf("want quota exceeded, got %v", err)
	}
}
