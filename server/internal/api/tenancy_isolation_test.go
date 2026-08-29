package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// TestTenancyIsolationMatrix covers #56: portal member A cannot touch B's
// resources; super_admin can list console-scoped data.
func TestTenancyIsolationMatrix(t *testing.T) {
	fp := &fakeUserProvisioner{}
	app, _ := withProvisioner(t, fp)
	app.Config.WireGuardAllowedSubnet = "10.66.66.0/24"
	createTestUserWithRole(t, app, "admin", "senha-admin-ok", store.RoleSuperAdmin)
	alice := createTestUserWithRole(t, app, "alice", "senha-alice-ok", store.RoleMember)
	bob := createTestUserWithRole(t, app, "bob", "senha-bob-ok-ok", store.RoleMember)
	router := NewRouter(app)

	plan := store.Plan{
		Slug: "iso-matrix", Name: "Iso", Active: true,
		Entitlements: []store.Entitlement{
			{Product: store.EntitlementXRedis, Limit: 5},
			{Product: store.EntitlementXContainers, Limit: 5},
		},
	}
	if err := app.Store.DB.Create(&plan).Error; err != nil {
		t.Fatal(err)
	}
	var aliceClient, bobClient store.Client
	for _, tc := range []struct {
		slug string
		uid  uint
		dst  *store.Client
	}{
		{"iso-a", alice.ID, &aliceClient},
		{"iso-b", bob.ID, &bobClient},
	} {
		c := store.Client{Slug: tc.slug, DisplayName: tc.slug, Status: store.ClientStatusActive}
		if err := app.Store.DB.Create(&c).Error; err != nil {
			t.Fatal(err)
		}
		if _, err := store.EnsureClientOverlayNetwork(app.Store.DB, &c); err != nil {
			t.Fatal(err)
		}
		if err := app.Store.DB.First(&c, c.ID).Error; err != nil {
			t.Fatal(err)
		}
		*tc.dst = c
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
	adminTok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")

	rec := doJSON(t, router, http.MethodPost, "/api/me/services",
		createServiceRequest{Slug: "iso-redis", Kind: "redis"}, aliceTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("alice svc: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/me/xcontainers",
		createXContainerRequest{Name: "iso-box", Image: "ubuntu:24.04"}, aliceTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("alice xc: %d %s", rec.Code, rec.Body.String())
	}

	cases := []struct {
		name   string
		method string
		path   string
		tok    string
		want   int
	}{
		{"bob-get-svc", http.MethodGet, "/api/me/services/iso-redis", bobTok, http.StatusNotFound},
		{"bob-del-svc", http.MethodDelete, "/api/me/services/iso-redis", bobTok, http.StatusNotFound},
		{"bob-get-xc", http.MethodGet, "/api/me/xcontainers/iso-box", bobTok, http.StatusNotFound},
		{"bob-del-xc", http.MethodDelete, "/api/me/xcontainers/iso-box", bobTok, http.StatusNotFound},
		{"alice-get-svc", http.MethodGet, "/api/me/services/iso-redis", aliceTok, http.StatusOK},
		{"admin-console-svc", http.MethodGet, "/api/services/iso-redis", adminTok, http.StatusOK},
		{"admin-console-xc", http.MethodGet, "/api/xcontainers/iso-box", adminTok, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := doJSON(t, router, tc.method, tc.path, nil, tc.tok)
			if rec.Code != tc.want {
				t.Fatalf("want %d got %d %s", tc.want, rec.Code, rec.Body.String())
			}
		})
	}

	rec = doJSON(t, router, http.MethodGet, "/api/me/services", nil, bobTok)
	var list struct {
		Items []serviceJSON `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Items) != 0 {
		t.Fatalf("bob list services: %+v", list.Items)
	}
	if aliceClient.NetworkID == nil || bobClient.NetworkID == nil {
		t.Fatal("clientes devem ter NetworkID")
	}
	if *aliceClient.NetworkID == *bobClient.NetworkID {
		t.Fatal("redes de cliente devem ser distintas")
	}
}
