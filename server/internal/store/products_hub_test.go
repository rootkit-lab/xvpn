package store

import (
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestEnsureHubProductForCoreAdmins(t *testing.T) {
	dsn := "file:" + t.Name() + "?mode=memory&cache=shared"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&User{}); err != nil {
		t.Fatal(err)
	}
	rows := []User{
		{Username: "core-ops", PasswordHash: "x", Role: RoleAdmin, Products: []Product{ProductCore}},
		{Username: "both", PasswordHash: "x", Role: RoleAdmin, Products: []Product{ProductCore, ProductHub}},
		{Username: "all", PasswordHash: "x", Role: RoleAdmin, Products: nil},
		{Username: "shop", PasswordHash: "x", Role: RoleAdmin, Products: []Product{ProductMarketplace}},
	}
	for i := range rows {
		if err := db.Create(&rows[i]).Error; err != nil {
			t.Fatalf("create %s: %v", rows[i].Username, err)
		}
	}
	if err := EnsureHubProductForCoreAdmins(db); err != nil {
		t.Fatal(err)
	}

	load := func(name string) User {
		t.Helper()
		var u User
		if err := db.Where("username = ?", name).First(&u).Error; err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return u
	}

	coreOps := load("core-ops")
	if !HasProduct(RoleAdmin, coreOps.Products, ProductHub) {
		t.Fatalf("core-ops deveria ganhar hub, products=%v", coreOps.Products)
	}
	shop := load("shop")
	if HasProduct(RoleAdmin, shop.Products, ProductHub) {
		t.Fatalf("shop (só marketplace) não deveria ganhar hub, products=%v", shop.Products)
	}
	all := load("all")
	if len(all.Products) != 0 {
		t.Fatalf("admin irrestrito deve permanecer lista vazia, products=%v", all.Products)
	}
}
