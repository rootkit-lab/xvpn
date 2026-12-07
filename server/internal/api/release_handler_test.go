package api

import (
	"encoding/json"
	"net/http"
	"os/exec"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestHandleReleaseCRUD(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git não está no PATH")
	}
	app, router, adminTok := setupGitApp(t)
	dev := createTestUserWithRole(t, app, "dev", "senha-dev-ok-1", store.RoleMember)
	devTok := loginAndGetToken(t, app, router, "dev", "senha-dev-ok-1")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "lab", Name: "Lab"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created projectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/lab/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: dev.ID, Role: store.ProjectRoleDeveloper},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}
	seedProjectBranches(t, app.Config.GitDir, "xcorp/lab")

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/releases", createReleaseRequest{
		TagName: "v1.0.0",
		Target:  "main",
		Name:    "Primeira",
		Body:    "notas da release",
	}, devTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create release: %d %s", rec.Code, rec.Body.String())
	}
	var rel releaseJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &rel); err != nil {
		t.Fatal(err)
	}
	if rel.TagName != "v1.0.0" || rel.Name != "Primeira" || rel.Draft || rel.SHA == "" {
		t.Fatalf("release inesperada: %+v", rel)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/releases", nil, devTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var list struct {
		Items []releaseJSON `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 {
		t.Fatalf("esperava 1 release, got %d", len(list.Items))
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/releases/v1.0.0", nil, devTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get: %d %s", rec.Code, rec.Body.String())
	}

	name := "Primeira (edit)"
	draft := true
	rec = doJSON(t, router, http.MethodPatch, "/api/projects/xcorp/lab/releases/v1.0.0", patchReleaseRequest{
		Name:  &name,
		Draft: &draft,
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body.String())
	}
	rel = releaseJSON{}
	if err := json.Unmarshal(rec.Body.Bytes(), &rel); err != nil {
		t.Fatal(err)
	}
	if !rel.Draft || rel.Name != "Primeira (edit)" {
		t.Fatalf("patch inesperado: %+v", rel)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/tags", nil, devTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("tags: %d %s", rec.Code, rec.Body.String())
	}
	var tags struct {
		Items []projectTagJSON `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &tags); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, item := range tags.Items {
		if item.Name == "v1.0.0" && item.HasRelease {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("tag v1.0.0 com release não listada: %+v", tags.Items)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/archive?ref=v1.0.0&format=tar.gz", nil, devTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("archive tar.gz: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodDelete, "/api/projects/xcorp/lab/releases/v1.0.0", nil, adminTok)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/releases/v1.0.0", nil, adminTok)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("após delete esperava 404: %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/tags", nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("tags após delete: %d", rec.Code)
	}
	tags = struct {
		Items []projectTagJSON `json:"items"`
	}{}
	if err := json.Unmarshal(rec.Body.Bytes(), &tags); err != nil {
		t.Fatal(err)
	}
	tagKept := false
	for _, item := range tags.Items {
		if item.Name == "v1.0.0" {
			tagKept = true
			if item.HasRelease {
				t.Fatal("release apagada não deveria marcar has_release")
			}
		}
	}
	if !tagKept {
		t.Fatal("tag git deveria permanecer após delete da release")
	}
}
