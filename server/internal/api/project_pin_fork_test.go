package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestProjectPinAndOverview(t *testing.T) {
	app, _ := newTestApp(t)
	app.Config.GitDir = t.TempDir()
	createTestUserWithRole(t, app, "admin", "senha-admin-ok", store.RoleSuperAdmin)
	alice := createTestUserWithRole(t, app, "alice", "senha-alice-ok", store.RoleMember)
	router := NewRouter(app)
	adminTok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")
	aliceTok := loginAndGetToken(t, app, router, "alice", "senha-alice-ok")

	for _, slug := range []string{"alpha", "beta", "gamma"} {
		rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: slug, Name: slug}, adminTok)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %s: %d %s", slug, rec.Code, rec.Body.String())
		}
		var created projectResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &created)
		rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/"+slug+"/members", setProjectMembersRequest{
			Members: []projectMemberIn{
				{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
				{UserID: alice.ID, Role: store.ProjectRoleDeveloper},
			},
		}, adminTok)
		if rec.Code != http.StatusOK {
			t.Fatalf("members %s: %d", slug, rec.Code)
		}
	}

	rec := doJSON(t, router, http.MethodPost, "/api/projects/xcorp/beta/pin", nil, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("pin: %d %s", rec.Code, rec.Body.String())
	}
	var pinned projectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &pinned); err != nil {
		t.Fatal(err)
	}
	if !pinned.Pinned {
		t.Fatalf("expected pinned: %+v", pinned)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/xgit/overview", nil, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("overview: %d %s", rec.Code, rec.Body.String())
	}
	var ov xgitOverviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &ov); err != nil {
		t.Fatal(err)
	}
	if len(ov.Popular) == 0 || ov.Popular[0].Slug != "beta" || !ov.Popular[0].Pinned {
		t.Fatalf("popular should prefer pin: %+v", ov.Popular)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/beta/pin", nil, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("unpin: %d %s", rec.Code, rec.Body.String())
	}
}

func TestProjectFork(t *testing.T) {
	app, _ := newTestApp(t)
	app.Config.GitDir = t.TempDir()
	createTestUserWithRole(t, app, "admin", "senha-admin-ok", store.RoleSuperAdmin)
	alice := createTestUserWithRole(t, app, "alice", "senha-alice-ok", store.RoleMember)
	router := NewRouter(app)
	adminTok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")
	aliceTok := loginAndGetToken(t, app, router, "alice", "senha-alice-ok")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "upstream", Name: "Upstream", Description: "src"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created projectResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/upstream/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: alice.ID, Role: store.ProjectRoleDeveloper},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d", rec.Code)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/orgs", map[string]string{"slug": "acme", "name": "Acme"}, adminTok)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK && rec.Code != http.StatusConflict {
		// create org may return 201
		if rec.Code < 200 || rec.Code >= 300 {
			t.Fatalf("create org: %d %s", rec.Code, rec.Body.String())
		}
	}
	_ = app.Store.DB.Create(&store.OrgMember{OrganizationID: mustOrgID(t, app, "acme"), UserID: alice.ID, Role: store.OrgRoleMember}).Error

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/upstream/fork", forkProjectRequest{Org: "acme", Slug: "upstream"}, aliceTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("fork: %d %s", rec.Code, rec.Body.String())
	}
	var fork projectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &fork); err != nil {
		t.Fatal(err)
	}
	if fork.Org != "acme" || fork.Slug != "upstream" || !fork.IsFork || fork.Parent != "xcorp/upstream" {
		t.Fatalf("fork resp: %+v", fork)
	}
	if !forge.Exists(app.Config.GitDir, "acme/upstream") {
		t.Fatal("bare fork missing")
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/upstream", nil, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get parent: %d", rec.Code)
	}
	var parent projectResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &parent)
	if parent.ForkCount != 1 {
		t.Fatalf("fork_count=%d", parent.ForkCount)
	}
}

func mustOrgID(t *testing.T, app *App, slug string) uint {
	t.Helper()
	var org store.ForgeOrganization
	if err := app.Store.DB.Where("slug = ?", slug).First(&org).Error; err != nil {
		t.Fatal(err)
	}
	return org.ID
}
