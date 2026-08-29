package store

import (
	"errors"
	"testing"
	"time"
)

func TestAssertQuota(t *testing.T) {
	if err := AssertQuota(5, true, 4); err != nil {
		t.Fatal(err)
	}
	if err := AssertQuota(5, true, 5); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("got %v", err)
	}
	if err := AssertQuota(0, true, 999); err != nil {
		t.Fatal("limit 0 = unlimited numeric")
	}
	if err := AssertQuota(UnlimitedEntitlement, true, 999); err != nil {
		t.Fatal("unlimited")
	}
	if err := AssertQuota(5, false, 0); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatal("not entitled")
	}
}

func TestAssertServiceAccountQuota(t *testing.T) {
	db := openClientTestDB(t)
	if err := db.AutoMigrate(&ServiceAccount{}); err != nil {
		t.Fatal(err)
	}
	if err := SeedPlans(db); err != nil {
		t.Fatal(err)
	}
	var plan Plan
	if err := db.Where("slug = ?", InternalPlanSlug).First(&plan).Error; err != nil {
		t.Fatal(err)
	}
	// Tighten service_accounts to 1
	ents := plan.Entitlements
	for i := range ents {
		if ents[i].Product == EntitlementServiceAccounts {
			ents[i].Limit = 1
		}
	}
	plan.Entitlements = ents
	if err := db.Save(&plan).Error; err != nil {
		t.Fatal(err)
	}

	client := Client{Slug: "acme", DisplayName: "Acme", Status: ClientStatusActive}
	if err := db.Create(&client).Error; err != nil {
		t.Fatal(err)
	}
	sub := Subscription{
		ClientID:  client.ID,
		PlanID:    plan.ID,
		Status:    SubscriptionActive,
		StartedAt: time.Now(),
	}
	if err := db.Create(&sub).Error; err != nil {
		t.Fatal(err)
	}

	cid := client.ID
	if err := AssertServiceAccountQuota(db, RoleMember, &cid); err != nil {
		t.Fatalf("first slot: %v", err)
	}
	if _, err := CreateServiceAccount(db, "a", 1, &cid); err != nil {
		t.Fatal(err)
	}
	if err := AssertServiceAccountQuota(db, RoleMember, &cid); !errors.Is(err, ErrQuotaExceeded) {
		t.Fatalf("expected exceed, got %v", err)
	}
	if err := AssertServiceAccountQuota(db, RoleSuperAdmin, &cid); err != nil {
		t.Fatalf("super_admin: %v", err)
	}
}
