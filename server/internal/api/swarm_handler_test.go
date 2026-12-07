package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/provision"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestSwarmCRUDAndHostCap(t *testing.T) {
	app, _ := newTestApp(t)
	router := NewRouter(app)
	adminTok, aliceTok, alice := seedLabWithAlice(t, app, router, store.ProjectRoleDeveloper)
	guest := createTestUserWithRole(t, app, "swgst", "senha-swgst-ok", store.RoleMember)
	gstTok := loginAndGetToken(t, app, router, "swgst", "senha-swgst-ok")
	var admin store.User
	if err := app.Store.DB.Where("username = ?", "admin").First(&admin).Error; err != nil {
		t.Fatal(err)
	}
	rec := doJSON(t, router, http.MethodPut, "/api/projects/xcorp/lab/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: admin.ID, Role: store.ProjectRoleOwner},
			{UserID: alice.ID, Role: store.ProjectRoleDeveloper},
			{UserID: guest.ID, Role: store.ProjectRoleGuest},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/swarms", createSwarmRequest{
		Name: "review swarm", MaxConcurrent: 2,
		Members: []swarmMemberJSON{{Org: "xcorp", Slug: "lab", Branch: "main", InitialPrompt: "fix CI"}},
	}, gstTok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("guest create: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/swarms", createSwarmRequest{
		Name: "review swarm", MaxConcurrent: 2,
		Members: []swarmMemberJSON{{Org: "xcorp", Slug: "lab", Branch: "main", InitialPrompt: "fix CI"}},
	}, aliceTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created swarmJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || len(created.Members) != 1 || created.Status != store.SwarmStatusDraft {
		t.Fatalf("created: %+v", created)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/swarms", nil, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d", rec.Code)
	}
	var listed struct {
		Items []swarmJSON `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil || len(listed.Items) != 1 {
		t.Fatalf("list: %s", rec.Body.String())
	}

	path := "/api/projects/xcorp/lab/swarms/" + created.ID
	rec = doJSON(t, router, http.MethodPatch, path, patchSwarmRequest{
		Name: func() *string { s := "renamed"; return &s }(),
	}, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body.String())
	}

	var lab store.Project
	if err := app.Store.DB.Where("slug = ?", "lab").First(&lab).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.Store.DB.Create(&store.CodeSpace{
		PublicID: "running1111111", UserID: admin.ID, ProjectID: lab.ID, Branch: "main",
		RelPath: "x", Kind: store.CodespaceKindRemote, Status: store.CodespaceRunning, HostPort: 20001,
	}).Error; err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodPost, path+"/start", nil, aliceTok)
	if rec.Code != http.StatusConflict {
		t.Fatalf("start host cap: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodDelete, path, nil, aliceTok)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSwarmOffensiveRequiresAllowlist(t *testing.T) {
	app, _ := newTestApp(t)
	router := NewRouter(app)
	adminTok, aliceTok, alice := seedLabWithAlice(t, app, router, store.ProjectRoleDeveloper)
	var admin store.User
	if err := app.Store.DB.Where("username = ?", "admin").First(&admin).Error; err != nil {
		t.Fatal(err)
	}
	rec := doJSON(t, router, http.MethodPut, "/api/projects/xcorp/lab/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: admin.ID, Role: store.ProjectRoleOwner},
			{UserID: alice.ID, Role: store.ProjectRoleDeveloper},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/swarms", createSwarmRequest{
		Name: "red team", Mode: store.SwarmModeOffensive, AllowlistRef: store.SwarmAllowlistProject,
		Members: []swarmMemberJSON{{Org: "xcorp", Slug: "lab", Branch: "main"}},
	}, aliceTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create offensive: %d %s", rec.Code, rec.Body.String())
	}
	var created swarmJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Mode != store.SwarmModeOffensive || created.AllowlistRef != store.SwarmAllowlistProject {
		t.Fatalf("mode: %+v", created)
	}

	path := "/api/projects/xcorp/lab/swarms/" + created.ID
	rec = doJSON(t, router, http.MethodPost, path+"/start", nil, aliceTok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("start without allowlist: %d %s", rec.Code, rec.Body.String())
	}

	var lab store.Project
	if err := app.Store.DB.Where("slug = ?", "lab").First(&lab).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.Store.DB.Create(&store.ProjectSecTarget{
		ProjectID: lab.ID, Host: "127.0.0.1",
	}).Error; err != nil {
		t.Fatal(err)
	}
	// still blocked by host concurrent cap once allowlist OK — seed a running remote
	if err := app.Store.DB.Create(&store.CodeSpace{
		PublicID: "running2222222", UserID: admin.ID, ProjectID: lab.ID, Branch: "main",
		RelPath: "x", Kind: store.CodespaceKindRemote, Status: store.CodespaceRunning, HostPort: 20002,
	}).Error; err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodPost, path+"/start", nil, aliceTok)
	if rec.Code != http.StatusConflict {
		t.Fatalf("start with allowlist+quota: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSwarmMemberBootstrap(t *testing.T) {
	if swarmMemberBootstrap(store.AgentSwarmMember{}) != nil {
		t.Fatal("prompt vazio")
	}
	b := swarmMemberBootstrap(store.AgentSwarmMember{
		InitialPrompt: "  scan  ",
		Provider:      "glm",
		Model:         "glm-4-flash",
	})
	if b == nil || b.Prompt != "scan" || b.Provider != "glm" || b.Model != "glm-4-flash" {
		t.Fatalf("bootstrap: %+v", b)
	}
}

func TestSwarmStartPassesAgentBootstrap(t *testing.T) {
	fp := &fakeUserProvisioner{}
	app, _ := withProvisioner(t, fp)
	app.Config.CodespacesDir = t.TempDir()
	app.Config.GitDir = t.TempDir()
	router := NewRouter(app)
	adminTok, aliceTok, alice := seedLabWithAlice(t, app, router, store.ProjectRoleDeveloper)
	var admin store.User
	if err := app.Store.DB.Where("username = ?", "admin").First(&admin).Error; err != nil {
		t.Fatal(err)
	}
	rec := doJSON(t, router, http.MethodPut, "/api/projects/xcorp/lab/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: admin.ID, Role: store.ProjectRoleOwner},
			{UserID: alice.ID, Role: store.ProjectRoleDeveloper},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}
	seedProjectBranches(t, app.Config.GitDir, "xcorp/lab")

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/swarms", createSwarmRequest{
		Name: "bootstrap test",
		Members: []swarmMemberJSON{{
			Org: "xcorp", Slug: "lab", Branch: "main", InitialPrompt: "find TODOs",
		}},
	}, aliceTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created swarmJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	path := "/api/projects/xcorp/lab/swarms/" + created.ID
	rec = doJSON(t, router, http.MethodPost, path+"/start", nil, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("start: %d %s", rec.Code, rec.Body.String())
	}
	found := false
	for _, call := range fp.calls {
		if !strings.Contains(call, "ApplyCodespace(") {
			continue
		}
		if strings.Contains(call, `"agent_bootstrap"`) && strings.Contains(call, "find TODOs") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("ApplyCodespace sem agent_bootstrap: %v", fp.calls)
	}
	var spec provision.CsSpec
	for _, call := range fp.calls {
		if !strings.HasPrefix(call, "ApplyCodespace(") {
			continue
		}
		raw := strings.TrimPrefix(call, "ApplyCodespace(")
		raw = strings.TrimSuffix(raw, ")")
		if err := json.Unmarshal([]byte(raw), &spec); err == nil && spec.AgentBootstrap != nil {
			if spec.AgentBootstrap.Prompt == "find TODOs" {
				return
			}
		}
	}
	t.Fatal("spec JSON não parseável com bootstrap")
}
