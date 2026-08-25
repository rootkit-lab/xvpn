package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestProjectWebhooksCRUD(t *testing.T) {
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

	// developer não gerencia hooks
	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/hooks", nil, devTok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("dev list: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/hooks", createWebhookRequest{
		URL:    "https://example.com/xgit-hook",
		Secret: "s3cret",
		Events: []string{"push", "pull_request"},
	}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create hook: %d %s", rec.Code, rec.Body.String())
	}
	var created webhookJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.ID == 0 {
		t.Fatalf("parse: %v %s", err, rec.Body.String())
	}
	if !created.HasSecret || created.URL != "https://example.com/xgit-hook" {
		t.Fatalf("created: %+v", created)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/hooks", nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d", rec.Code)
	}
	var listed struct {
		Items []webhookJSON `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listed)
	if len(listed.Items) != 1 {
		t.Fatalf("list len=%d", len(listed.Items))
	}

	active := false
	rec = doJSON(t, router, http.MethodPatch, fmt.Sprintf("/api/projects/xcorp/lab/hooks/%d", created.ID), patchWebhookRequest{
		Events: []string{"release"},
		Active: &active,
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body.String())
	}
	var patched webhookJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &patched)
	if patched.Active || len(patched.Events) != 1 || patched.Events[0] != "release" {
		t.Fatalf("patched: %+v", patched)
	}
	if !patched.HasSecret {
		t.Fatal("secret deveria permanecer")
	}

	rec = doJSON(t, router, http.MethodGet, fmt.Sprintf("/api/projects/xcorp/lab/hooks/%d/deliveries", created.ID), nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("deliveries: %d", rec.Code)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/hooks", createWebhookRequest{
		URL:    "http://127.0.0.1/hook",
		Events: []string{"push"},
	}, adminTok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("ssrf: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodDelete, fmt.Sprintf("/api/projects/xcorp/lab/hooks/%d", created.ID), nil, adminTok)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/hooks", nil, adminTok)
	_ = json.Unmarshal(rec.Body.Bytes(), &listed)
	if len(listed.Items) != 0 {
		t.Fatalf("after delete: %d", len(listed.Items))
	}
}
