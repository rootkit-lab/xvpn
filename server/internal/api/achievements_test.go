package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestXgitAchievementsUnlock(t *testing.T) {
	app, _ := newTestApp(t)
	app.Config.GitDir = t.TempDir()
	createTestUserWithRole(t, app, "admin", "senha-admin-ok", store.RoleSuperAdmin)
	alice := createTestUserWithRole(t, app, "alice", "senha-alice-ok", store.RoleMember)
	router := NewRouter(app)
	adminTok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")
	aliceTok := loginAndGetToken(t, app, router, "alice", "senha-alice-ok")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "lab", Name: "Lab"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created projectResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/lab/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: alice.ID, Role: store.ProjectRoleDeveloper},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d", rec.Code)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/star", nil, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("star: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/pin", nil, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("pin: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, "/api/xgit/achievements", nil, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("achievements: %d %s", rec.Code, rec.Body.String())
	}
	var payload achievementsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.Version != achievementCatalogVersion || len(payload.Items) == 0 {
		t.Fatalf("payload: %+v", payload)
	}
	byID := map[string]achievementJSON{}
	for _, it := range payload.Items {
		byID[it.ID] = it
	}
	if !byID["first_star"].Unlocked || !byID["first_pin"].Unlocked {
		t.Fatalf("expected first_star/pin unlocked: %+v", byID)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/xgit/overview", nil, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("overview: %d", rec.Code)
	}
	var ov xgitOverviewResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &ov)
	if ov.Achievements.Unlocked < 2 {
		t.Fatalf("overview achievements: %+v", ov.Achievements)
	}
}
