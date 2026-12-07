package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestMeClientAutoEnrollsLegacy(t *testing.T) {
	app, _ := newTestApp(t)
	router := NewRouter(app)
	_ = createTestUserWithRole(t, app, "solo-admin", "senha-solo-12345", store.RoleAdmin)
	tok := loginAndGetToken(t, app, router, "solo-admin", "senha-solo-12345")

	rec := doJSON(t, router, http.MethodGet, "/api/me/client", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin sem client prévio: want 200 via EnsureLegacyMembership, got %d %s", rec.Code, rec.Body.String())
	}
	var got clientResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Slug != store.LegacyClientSlug {
		t.Fatalf("slug=%q want %q", got.Slug, store.LegacyClientSlug)
	}
}

func TestMeClientOwnOnly(t *testing.T) {
	app, _ := newTestApp(t)
	router := NewRouter(app)

	_ = createTestUserWithRole(t, app, "cli-mem", "senha-mem-12345", store.RoleMember)
	if err := store.SeedLegacyClient(app.Store.DB); err != nil {
		t.Fatal(err)
	}
	tok := loginAndGetToken(t, app, router, "cli-mem", "senha-mem-12345")

	rec := doJSON(t, router, http.MethodGet, "/api/me/client", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("member me/client: want 200, got %d %s", rec.Code, rec.Body.String())
	}
	var got clientResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Slug != store.LegacyClientSlug {
		t.Fatalf("slug=%q", got.Slug)
	}
	if got.Subscription == nil || got.Subscription.Plan == nil || got.Subscription.Plan.Slug != store.InternalPlanSlug {
		t.Fatalf("subscription=%+v", got.Subscription)
	}
}

func TestMePortalOwnOnly(t *testing.T) {
	app, _ := newTestApp(t)
	router := NewRouter(app)

	_ = createTestUserWithRole(t, app, "portal-mem", "senha-mem-12345", store.RoleMember)
	if err := store.SeedLegacyClient(app.Store.DB); err != nil {
		t.Fatal(err)
	}
	tok := loginAndGetToken(t, app, router, "portal-mem", "senha-mem-12345")

	rec := doJSON(t, router, http.MethodGet, "/api/me/portal", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("me/portal: want 200, got %d %s", rec.Code, rec.Body.String())
	}
	var got portalResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Client.Slug != store.LegacyClientSlug {
		t.Fatalf("client slug: %s", got.Client.Slug)
	}
	if len(got.Usage) == 0 {
		t.Fatal("esperava usage counters")
	}
}

func TestAdminClientsForbiddenForMember(t *testing.T) {
	app, _ := newTestApp(t)
	router := NewRouter(app)
	_ = createTestUserWithRole(t, app, "mem2", "senha-mem2-12345", store.RoleMember)
	tok := loginAndGetToken(t, app, router, "mem2", "senha-mem2-12345")

	rec := doJSON(t, router, http.MethodGet, "/api/admin/clients", nil, tok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("member list clients: want 403, got %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/admin/clients", createClientRequest{
		Slug: "acme", DisplayName: "Acme",
	}, tok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("member create client: want 403, got %d", rec.Code)
	}
}

func TestAdminClientsAndPlansCRUD(t *testing.T) {
	app, _ := withProvisioner(t, &fakeUserProvisioner{})
	router := NewRouter(app)
	_ = createTestUserWithRole(t, app, "ops", "senha-ops-123456", store.RoleAdmin)
	tok := loginAndGetToken(t, app, router, "ops", "senha-ops-123456")

	rec := doJSON(t, router, http.MethodGet, "/api/admin/plans", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list plans: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/admin/plans", createPlanRequest{
		Slug: "pro", Name: "Pro",
		Entitlements: []store.Entitlement{{Product: store.EntitlementXVPN, Limit: 5}},
	}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create plan: %d %s", rec.Code, rec.Body.String())
	}
	var plan planResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &plan)
	if plan.ID == 0 || plan.Slug != "pro" {
		t.Fatalf("plan=%+v", plan)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/admin/clients", createClientRequest{
		Slug: "acme", DisplayName: "Acme Corp", Status: store.ClientStatusActive, PlanID: &plan.ID,
	}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create client: %d %s", rec.Code, rec.Body.String())
	}
	var client clientResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &client)
	if client.Subscription == nil || client.Subscription.PlanID != plan.ID {
		t.Fatalf("client sub=%+v", client.Subscription)
	}
	if client.NetworkID == nil || *client.NetworkID == 0 {
		t.Fatal("cliente deve ter NetworkID /26")
	}

	rec = doJSON(t, router, http.MethodGet, "/api/admin/clients", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list clients: %d", rec.Code)
	}

	member := createTestUserWithRole(t, app, "acme-u", "senha-acme-12345", store.RoleMember)
	rec = doJSON(t, router, http.MethodPost, "/api/admin/clients/"+strconv.FormatUint(uint64(client.ID), 10)+"/members", addClientMemberRequest{
		UserID: member.ID, Role: store.ClientMemberOwner,
	}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("add member: %d %s", rec.Code, rec.Body.String())
	}

	memTok := loginAndGetToken(t, app, router, "acme-u", "senha-acme-12345")
	rec = doJSON(t, router, http.MethodGet, "/api/me/client", nil, memTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("acme member me/client: %d %s", rec.Code, rec.Body.String())
	}
	var me clientResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me.Slug != "acme" {
		t.Fatalf("want acme, got %q", me.Slug)
	}
	if me.MemberRole != store.ClientMemberOwner {
		t.Fatalf("role=%q", me.MemberRole)
	}

	rec = doJSON(t, router, http.MethodPatch, "/api/admin/plans/"+strconv.FormatUint(uint64(plan.ID), 10), patchPlanRequest{
		Name: strPtr("Pro Plus"),
	}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch plan: %d %s", rec.Code, rec.Body.String())
	}
}
