package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestProjectEnvironmentsCRUDAndScopedSecrets(t *testing.T) {
	app, _ := newTestApp(t)
	app.Config.DriverProjectsDir = t.TempDir()
	createTestUserWithRole(t, app, "admin", "senha-admin-ok", store.RoleSuperAdmin)
	dev := createTestUserWithRole(t, app, "dev", "senha-dev-okxx", store.RoleMember)
	router := NewRouter(app)
	adminTok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")
	devTok := loginAndGetToken(t, app, router, "dev", "senha-dev-okxx")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "lab", Name: "Lab"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create project: %d %s", rec.Code, rec.Body.String())
	}
	var createdProj projectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &createdProj); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/lab/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: createdProj.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: dev.ID, Role: store.ProjectRoleDeveloper},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}

	// developer não gerencia environments
	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/environments", nil, devTok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("dev list: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/environments", createEnvironmentRequest{
		Name: "staging",
	}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create env: %d %s", rec.Code, rec.Body.String())
	}
	var env environmentJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env.ID == 0 || env.Name != "staging" {
		t.Fatalf("parse env: %v %+v %s", err, env, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/environments", createEnvironmentRequest{
		Name: "1bad",
	}, adminTok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid name: %d", rec.Code)
	}

	// repo-level secret
	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/lab/actions/envs", putProjectEnvsRequest{
		Items: []putProjectEnvItem{
			{Name: "REPO_TOKEN", Value: "repo-secret", Secret: true},
			{Name: "REPO_URL", Value: "https://repo.example", Secret: false},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("put repo envs: %d %s", rec.Code, rec.Body.String())
	}

	// environment-scoped secret via query
	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/lab/actions/envs?environment=staging", putProjectEnvsRequest{
		Items: []putProjectEnvItem{
			{Name: "DEPLOY_KEY", Value: "staging-secret", Secret: true},
			{Name: "DEPLOY_URL", Value: "https://staging.example", Secret: false},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("put env envs: %d %s", rec.Code, rec.Body.String())
	}

	// list repo-level must not mix
	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/actions/envs", nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get repo: %d", rec.Code)
	}
	var listed struct {
		Items []projectEnvJSON `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listed)
	if len(listed.Items) != 2 {
		t.Fatalf("repo items=%d %+v", len(listed.Items), listed.Items)
	}
	for _, it := range listed.Items {
		if it.Name == "DEPLOY_KEY" || it.Name == "DEPLOY_URL" {
			t.Fatalf("env secret vazou no repo-level: %+v", it)
		}
	}

	// list via /environments/:name/secrets
	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/environments/staging/secrets", nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get env secrets: %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listed)
	if len(listed.Items) != 2 {
		t.Fatalf("env items=%d %+v", len(listed.Items), listed.Items)
	}
	names := map[string]bool{}
	for _, it := range listed.Items {
		names[it.Name] = true
		if it.Name == "DEPLOY_KEY" && (it.Value != "" || !it.HasValue || !it.Secret) {
			t.Fatalf("secret vazou: %+v", it)
		}
		if it.Name == "DEPLOY_URL" && it.Value != "https://staging.example" {
			t.Fatalf("var: %+v", it)
		}
	}
	if !names["DEPLOY_KEY"] || !names["DEPLOY_URL"] {
		t.Fatalf("missing env secrets: %+v", listed.Items)
	}

	// claim CI: só repo (Environment vazio)
	var proj store.Project
	if err := app.Store.DB.Where("slug = ?", "lab").First(&proj).Error; err != nil {
		t.Fatal(err)
	}
	secrets := app.projectCiEnvs(proj.ID, "", true)
	if secrets["REPO_TOKEN"] != "repo-secret" {
		t.Fatalf("repo secret missing: %+v", secrets)
	}
	if _, ok := secrets["DEPLOY_KEY"]; ok {
		t.Fatalf("env secret no claim sem environment: %+v", secrets)
	}
	secrets = app.projectCiEnvs(proj.ID, "staging", true)
	if secrets["REPO_TOKEN"] != "repo-secret" || secrets["DEPLOY_KEY"] != "staging-secret" {
		t.Fatalf("merged claim: %+v", secrets)
	}

	// delete environment removes scoped secrets
	rec = doJSON(t, router, http.MethodDelete, "/api/projects/xcorp/lab/environments/staging", nil, adminTok)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	var n int64
	_ = app.Store.DB.Model(&store.ProjectEnv{}).Where("project_id = ? AND environment_id IS NOT NULL", proj.ID).Count(&n).Error
	if n != 0 {
		t.Fatalf("scoped envs leftover: %d", n)
	}
	_ = app.Store.DB.Model(&store.ProjectEnv{}).Where("project_id = ? AND environment_id IS NULL", proj.ID).Count(&n).Error
	if n != 2 {
		t.Fatalf("repo envs should remain: %d", n)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/environments", nil, adminTok)
	_ = json.Unmarshal(rec.Body.Bytes(), &listed)
	// reuse listed struct wrongly — parse environments
	var envList struct {
		Items []environmentJSON `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &envList)
	if len(envList.Items) != 0 {
		t.Fatalf("after delete: %+v", envList.Items)
	}
}
