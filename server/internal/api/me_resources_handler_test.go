package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestMeServicesCrossClientHidden(t *testing.T) {
	fp := &fakeUserProvisioner{}
	app, _ := withProvisioner(t, fp)
	app.Config.WireGuardAllowedSubnet = "10.66.66.0/24"
	alice := createTestUserWithRole(t, app, "alice", "senha-alice-ok", store.RoleMember)
	bob := createTestUserWithRole(t, app, "bob", "senha-bob-ok-ok", store.RoleMember)
	router := NewRouter(app)

	plan := store.Plan{
		Slug: "svc-iso", Name: "Iso", Active: true,
		Entitlements: []store.Entitlement{
			{Product: store.EntitlementXRedis, Limit: 5},
		},
	}
	if err := app.Store.DB.Create(&plan).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		slug string
		uid  uint
	}{
		{"cli-svc-a", alice.ID},
		{"cli-svc-b", bob.ID},
	} {
		c := store.Client{Slug: tc.slug, DisplayName: tc.slug, Status: store.ClientStatusActive}
		if err := app.Store.DB.Create(&c).Error; err != nil {
			t.Fatal(err)
		}
		if err := app.Store.DB.Create(&store.Subscription{
			ClientID: c.ID, PlanID: plan.ID, Status: store.SubscriptionActive,
			StartedAt: time.Now().UTC(),
		}).Error; err != nil {
			t.Fatal(err)
		}
		if err := app.Store.DB.Create(&store.ClientMember{
			ClientID: c.ID, UserID: tc.uid, Role: store.ClientMemberOwner,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}

	aliceTok := loginAndGetToken(t, app, router, "alice", "senha-alice-ok")
	bobTok := loginAndGetToken(t, app, router, "bob", "senha-bob-ok-ok")

	rec := doJSON(t, router, http.MethodPost, "/api/me/services",
		createServiceRequest{Slug: "alice-redis", Kind: "redis"}, aliceTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("alice create: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, "/api/me/services/alice-redis", nil, bobTok)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("bob get: want 404, got %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodDelete, "/api/me/services/alice-redis", nil, bobTok)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("bob delete: want 404, got %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodGet, "/api/me/services", nil, bobTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("bob list: %d", rec.Code)
	}
	var list struct {
		Items []serviceJSON `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Items) != 0 {
		t.Fatalf("bob must not see alice services: %+v", list.Items)
	}
}

func TestMeServiceForbiddenWithoutEntitlement(t *testing.T) {
	fp := &fakeUserProvisioner{}
	app, _ := withProvisioner(t, fp)
	alice := createTestUserWithRole(t, app, "alice", "senha-alice-ok", store.RoleMember)
	router := NewRouter(app)

	plan := store.Plan{
		Slug: "no-redis", Name: "NoRedis", Active: true,
		Entitlements: []store.Entitlement{
			{Product: store.EntitlementXVPN, Limit: 10},
		},
	}
	if err := app.Store.DB.Create(&plan).Error; err != nil {
		t.Fatal(err)
	}
	c := store.Client{Slug: "cli-noredis", DisplayName: "NoRedis", Status: store.ClientStatusActive}
	if err := app.Store.DB.Create(&c).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.Store.DB.Create(&store.Subscription{
		ClientID: c.ID, PlanID: plan.ID, Status: store.SubscriptionActive,
		StartedAt: time.Now().UTC(),
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.Store.DB.Create(&store.ClientMember{
		ClientID: c.ID, UserID: alice.ID, Role: store.ClientMemberOwner,
	}).Error; err != nil {
		t.Fatal(err)
	}

	tok := loginAndGetToken(t, app, router, "alice", "senha-alice-ok")
	rec := doJSON(t, router, http.MethodPost, "/api/me/services",
		createServiceRequest{Slug: "nope", Kind: "redis"}, tok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["upgrade"] != true {
		t.Fatalf("esperava upgrade=true: %v", body)
	}
}

func TestMePortalListsAllProducts(t *testing.T) {
	app, _ := newTestApp(t)
	router := NewRouter(app)
	_ = createTestUserWithRole(t, app, "portal-mem", "senha-mem-12345", store.RoleMember)
	if err := store.SeedLegacyClient(app.Store.DB); err != nil {
		t.Fatal(err)
	}
	tok := loginAndGetToken(t, app, router, "portal-mem", "senha-mem-12345")
	rec := doJSON(t, router, http.MethodGet, "/api/me/portal", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("portal: %d %s", rec.Code, rec.Body.String())
	}
	var got portalResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Usage) != len(store.AllEntitlementProducts) {
		t.Fatalf("usage len=%d want %d", len(got.Usage), len(store.AllEntitlementProducts))
	}
	for _, u := range got.Usage {
		if u.Product == "" {
			t.Fatal("product vazio")
		}
	}
}
