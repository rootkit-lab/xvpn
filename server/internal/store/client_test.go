package store

import (
	"path/filepath"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func openClientTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "client.db")
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.AutoMigrate(
		&User{}, &Client{}, &ClientMember{}, &Plan{}, &Subscription{},
		&Device{}, &MeshServer{}, &OverlayNetwork{}, &NetworkMember{}, &NetworkRule{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := SeedOverlayNetworks(db); err != nil {
		t.Fatalf("overlay: %v", err)
	}
	return db
}

func TestOperatorProductsDistinctFromEntitlements(t *testing.T) {
	if !OperatorProductsDistinctFromEntitlements() {
		t.Fatal("User.Products (scopes) e entitlements de plano não podem partilhar ids")
	}
}

func TestHasEntitlementAndEffectiveLimit(t *testing.T) {
	plan := &Plan{
		Slug: "pro",
		Name: "Pro",
		Entitlements: []Entitlement{
			{Product: EntitlementXVPN, Limit: 10},
			{Product: EntitlementXGIT, Limit: 20},
		},
	}
	if lim, ok := HasEntitlement(plan, EntitlementXVPN); !ok || lim != 10 {
		t.Fatalf("xvpn: got %d %v", lim, ok)
	}
	if _, ok := HasEntitlement(plan, EntitlementXRedis); ok {
		t.Fatal("xredis não deve estar no plano")
	}
	if lim, ok := EffectiveLimit(RoleMember, plan, EntitlementXVPN); !ok || lim != 10 {
		t.Fatalf("member limit: %d %v", lim, ok)
	}
	if lim, ok := EffectiveLimit(RoleSuperAdmin, plan, EntitlementXRedis); !ok || lim != UnlimitedEntitlement {
		t.Fatalf("super_admin deve ser ilimitado mesmo sem entitlement: %d %v", lim, ok)
	}
	if lim, ok := EffectiveLimit(RoleSuperAdmin, nil, EntitlementXVPN); !ok || lim != UnlimitedEntitlement {
		t.Fatalf("super_admin com plan nil: %d %v", lim, ok)
	}
}

func TestSeedPlansAndLegacyClientIdempotent(t *testing.T) {
	db := openClientTestDB(t)
	u := User{Username: "mem1", PasswordHash: "x", Role: RoleMember}
	if err := db.Create(&u).Error; err != nil {
		t.Fatalf("user: %v", err)
	}
	if err := SeedPlans(db); err != nil {
		t.Fatal(err)
	}
	if err := SeedLegacyClient(db); err != nil {
		t.Fatal(err)
	}
	if err := SeedPlans(db); err != nil {
		t.Fatal(err)
	}
	if err := SeedLegacyClient(db); err != nil {
		t.Fatal(err)
	}

	var plans int64
	_ = db.Model(&Plan{}).Where("slug = ?", InternalPlanSlug).Count(&plans)
	if plans != 1 {
		t.Fatalf("plan count=%d", plans)
	}
	var clients int64
	_ = db.Model(&Client{}).Where("slug = ?", LegacyClientSlug).Count(&clients)
	if clients != 1 {
		t.Fatalf("client count=%d", clients)
	}
	var subs int64
	_ = db.Model(&Subscription{}).Count(&subs)
	if subs != 1 {
		t.Fatalf("sub count=%d", subs)
	}
	var mems int64
	_ = db.Model(&ClientMember{}).Where("user_id = ?", u.ID).Count(&mems)
	if mems != 1 {
		t.Fatalf("membership count=%d", mems)
	}

	c, m, err := ClientForUser(db, u.ID)
	if err != nil || c.Slug != LegacyClientSlug || m.Role != ClientMemberMember {
		t.Fatalf("ClientForUser: c=%v m=%v err=%v", c, m, err)
	}
	sub, err := ActiveSubscription(db, c.ID)
	if err != nil || sub.Plan.Slug != InternalPlanSlug {
		t.Fatalf("ActiveSubscription: %v %v", sub, err)
	}
}

func TestClientForUserNoMembership(t *testing.T) {
	db := openClientTestDB(t)
	u := User{Username: "admin1", PasswordHash: "x", Role: RoleAdmin}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	_, _, err := ClientForUser(db, u.ID)
	if err != ErrNoClientMembership {
		t.Fatalf("want ErrNoClientMembership, got %v", err)
	}
}

func TestEnsureLegacyMembershipEnrollsAdmin(t *testing.T) {
	db := openClientTestDB(t)
	if err := SeedPlans(db); err != nil {
		t.Fatal(err)
	}
	u := User{Username: "boss", PasswordHash: "x", Role: RoleSuperAdmin}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	c, m, err := EnsureLegacyMembership(db, u.ID)
	if err != nil || c.Slug != LegacyClientSlug || m.UserID != u.ID {
		t.Fatalf("EnsureLegacyMembership: c=%v m=%v err=%v", c, m, err)
	}
	// Idempotent.
	c2, _, err := EnsureLegacyMembership(db, u.ID)
	if err != nil || c2.ID != c.ID {
		t.Fatalf("second call: %v %v", c2, err)
	}
}

func TestSeedLegacyClientEnrollsSuperAdmin(t *testing.T) {
	db := openClientTestDB(t)
	u := User{Username: "rootkit", PasswordHash: "x", Role: RoleSuperAdmin}
	if err := db.Create(&u).Error; err != nil {
		t.Fatal(err)
	}
	bot := User{Username: "xbot", PasswordHash: "x", Role: RoleBot}
	if err := db.Create(&bot).Error; err != nil {
		t.Fatal(err)
	}
	if err := SeedLegacyClient(db); err != nil {
		t.Fatal(err)
	}
	var n, bots int64
	_ = db.Model(&ClientMember{}).Where("user_id = ?", u.ID).Count(&n)
	_ = db.Model(&ClientMember{}).Where("user_id = ?", bot.ID).Count(&bots)
	if n != 1 || bots != 0 {
		t.Fatalf("super_admin mem=%d bot mem=%d", n, bots)
	}
}

func TestActiveSubscriptionMissing(t *testing.T) {
	db := openClientTestDB(t)
	c := Client{Slug: "acme", DisplayName: "Acme", Status: ClientStatusActive}
	if err := db.Create(&c).Error; err != nil {
		t.Fatal(err)
	}
	_, err := ActiveSubscription(db, c.ID)
	if err != ErrNoActiveSubscription {
		t.Fatalf("want ErrNoActiveSubscription, got %v", err)
	}
}
