package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func setupXContainerApp(t *testing.T) (*App, http.Handler, string, *fakeUserProvisioner) {
	t.Helper()
	fp := &fakeUserProvisioner{}
	app, _ := withProvisioner(t, fp)
	createTestUserWithRole(t, app, "admin", "senha-admin-ok", store.RoleSuperAdmin)
	router := NewRouter(app)
	tok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")
	return app, router, tok, fp
}

func TestXContainerCreateListDelete(t *testing.T) {
	_, router, tok, fp := setupXContainerApp(t)

	rec := doJSON(t, router, http.MethodPost, "/api/xcontainers",
		createXContainerRequest{Name: "hello-app", Image: "ubuntu:24.04"}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d: %s", rec.Code, rec.Body.String())
	}
	var created xcontainerJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Name != "hello-app" || created.HostPort < store.XContainerPortMin {
		t.Fatalf("created: %+v", created)
	}
	if !strings.Contains(created.URL, "hello-app.container.ihuull.com") {
		t.Fatalf("url: %s", created.URL)
	}
	joined := strings.Join(fp.calls, "\n")
	if !strings.Contains(joined, "ApplyXContainer(") {
		t.Fatalf("ApplyXContainer não chamado: %v", fp.calls)
	}
	if !strings.Contains(joined, `"docker_network":"xvpn-cli-legacy"`) {
		t.Fatalf("esperava rede docker do legacy: %s", joined)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/xcontainers", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list %d", rec.Code)
	}
	var list struct {
		Items []xcontainerJSON `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Items) != 1 {
		t.Fatalf("items: %d", len(list.Items))
	}

	rec = doJSON(t, router, http.MethodDelete, "/api/xcontainers/hello-app", nil, tok)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete %d: %s", rec.Code, rec.Body.String())
	}
}

func TestXContainerRejectsBadName(t *testing.T) {
	_, router, tok, _ := setupXContainerApp(t)
	rec := doJSON(t, router, http.MethodPost, "/api/xcontainers",
		createXContainerRequest{Name: "Bad_Name"}, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

func TestXContainerQuotaByPlan(t *testing.T) {
	fp := &fakeUserProvisioner{}
	app, _ := withProvisioner(t, fp)
	createTestUserWithRole(t, app, "admin", "senha-admin-ok", store.RoleSuperAdmin)
	alice := createTestUserWithRole(t, app, "alice", "senha-alice-ok", store.RoleMember)
	router := NewRouter(app)

	plan := store.Plan{
		Slug: "xc-tiny", Name: "Tiny", Active: true,
		Entitlements: []store.Entitlement{{Product: store.EntitlementXContainers, Limit: 2}},
	}
	if err := app.Store.DB.Create(&plan).Error; err != nil {
		t.Fatal(err)
	}
	client := store.Client{Slug: "acme-xc", DisplayName: "Acme", Status: store.ClientStatusActive}
	if err := app.Store.DB.Create(&client).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.Store.DB.Create(&store.Subscription{
		ClientID: client.ID, PlanID: plan.ID, Status: store.SubscriptionActive,
		StartedAt: alice.CreatedAt,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.Store.DB.Create(&store.ClientMember{
		ClientID: client.ID, UserID: alice.ID, Role: store.ClientMemberOwner,
	}).Error; err != nil {
		t.Fatal(err)
	}

	memberTok := loginAndGetToken(t, app, router, "alice", "senha-alice-ok")
	for i := 1; i <= 2; i++ {
		name := fmt.Sprintf("m-app-%d", i)
		rec := doJSON(t, router, http.MethodPost, "/api/xcontainers",
			createXContainerRequest{Name: name, Image: "ubuntu:24.04"}, memberTok)
		if rec.Code != http.StatusCreated {
			t.Fatalf("member create #%d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	rec := doJSON(t, router, http.MethodPost, "/api/xcontainers",
		createXContainerRequest{Name: "m-app-overflow", Image: "ubuntu:24.04"}, memberTok)
	if rec.Code != http.StatusConflict {
		t.Fatalf("member overflow: got %d %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["error"] != "teto do plano atingido" {
		t.Fatalf("error field: %v", body["error"])
	}
	if int(body["limit"].(float64)) != 2 {
		t.Fatalf("limit: %v", body["limit"])
	}

	superTok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")
	for i := 1; i <= 3; i++ {
		name := fmt.Sprintf("s-app-%d", i)
		rec := doJSON(t, router, http.MethodPost, "/api/xcontainers",
			createXContainerRequest{Name: name, Image: "ubuntu:24.04"}, superTok)
		if rec.Code != http.StatusCreated {
			t.Fatalf("super create #%d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
}

func TestXContainerCrossClientHidden(t *testing.T) {
	fp := &fakeUserProvisioner{}
	app, _ := withProvisioner(t, fp)
	alice := createTestUserWithRole(t, app, "alice", "senha-alice-ok", store.RoleMember)
	bob := createTestUserWithRole(t, app, "bob", "senha-bob-ok-ok", store.RoleMember)
	router := NewRouter(app)

	plan := store.Plan{
		Slug: "xc-iso", Name: "Iso", Active: true,
		Entitlements: []store.Entitlement{{Product: store.EntitlementXContainers, Limit: 10}},
	}
	if err := app.Store.DB.Create(&plan).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		slug string
		uid  uint
	}{
		{"cli-a", alice.ID},
		{"cli-b", bob.ID},
	} {
		c := store.Client{Slug: tc.slug, DisplayName: tc.slug, Status: store.ClientStatusActive}
		if err := app.Store.DB.Create(&c).Error; err != nil {
			t.Fatal(err)
		}
		if err := app.Store.DB.Create(&store.Subscription{
			ClientID: c.ID, PlanID: plan.ID, Status: store.SubscriptionActive,
			StartedAt: alice.CreatedAt,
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

	rec := doJSON(t, router, http.MethodPost, "/api/xcontainers",
		createXContainerRequest{Name: "alice-box", Image: "ubuntu:24.04"}, aliceTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("alice create: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, "/api/xcontainers/alice-box", nil, bobTok)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("bob get alice: want 404, got %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodDelete, "/api/xcontainers/alice-box", nil, bobTok)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("bob delete alice: want 404, got %d %s", rec.Code, rec.Body.String())
	}
	joined := strings.Join(fp.calls, "\n")
	if !strings.Contains(joined, `"docker_network":"xvpn-cli-cli-a"`) {
		t.Fatalf("esperava rede docker do cliente A: %s", joined)
	}
	rec = doJSON(t, router, http.MethodGet, "/api/xcontainers", nil, bobTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("bob list: %d", rec.Code)
	}
	var list struct {
		Items []xcontainerJSON `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Items) != 0 {
		t.Fatalf("bob must not see alice containers: %+v", list.Items)
	}
}

func TestXContainerAddExtraPort(t *testing.T) {
	_, router, tok, fp := setupXContainerApp(t)

	rec := doJSON(t, router, http.MethodPost, "/api/xcontainers",
		createXContainerRequest{Name: "webapp", Image: "ubuntu:24.04"}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d: %s", rec.Code, rec.Body.String())
	}
	var created xcontainerJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.ConsoleURL == "" || created.TtydPort < store.XContainerTtydPortMin {
		t.Fatalf("esperava console/ttyd: %+v", created)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/xcontainers/webapp/ports",
		addXContainerPortRequest{ContainerPort: 3000}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("add port %d: %s", rec.Code, rec.Body.String())
	}
	var updated xcontainerJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &updated)
	if len(updated.ExtraPorts) != 1 || updated.ExtraPorts[0].ContainerPort != 3000 {
		t.Fatalf("extras: %+v", updated.ExtraPorts)
	}
	if !strings.Contains(updated.ExtraPorts[0].URL, "webapp-3000.container.ihuull.com") {
		t.Fatalf("url: %s", updated.ExtraPorts[0].URL)
	}
	joined := strings.Join(fp.calls, "\n")
	if !strings.Contains(joined, `"container_port":3000`) {
		t.Fatalf("ApplyXContainer sem extra: %s", joined)
	}

	rec = doJSON(t, router, http.MethodDelete, "/api/xcontainers/webapp/ports/3000", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete port %d: %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &updated)
	if len(updated.ExtraPorts) != 0 {
		t.Fatalf("extras após delete: %+v", updated.ExtraPorts)
	}
}
