package api

import (
	"encoding/json"
	"net/http"
	"os/exec"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestCompareAndGetCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git não está no PATH")
	}
	app, router, adminTok := setupGitApp(t)
	dev := createTestUserWithRole(t, app, "devcmp", "senha-dev-ok-1", store.RoleMember)
	devTok := loginAndGetToken(t, app, router, "devcmp", "senha-dev-ok-1")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "cmp", Name: "Cmp"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created projectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/cmp/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: dev.ID, Role: store.ProjectRoleDeveloper},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}
	seedProjectBranches(t, app.Config.GitDir, "xcorp/cmp")

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/cmp/compare?base=main&head=feat", nil, devTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("compare: %d %s", rec.Code, rec.Body.String())
	}
	var cmp struct {
		Ahead     int    `json:"ahead"`
		Mergeable string `json:"mergeable"`
		Commits   []struct {
			SHA string `json:"sha"`
		} `json:"commits"`
		Diff string `json:"diff"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cmp); err != nil {
		t.Fatal(err)
	}
	if cmp.Ahead < 1 || len(cmp.Commits) < 1 {
		t.Fatalf("compare ahead/commits: %+v", cmp)
	}
	if cmp.Mergeable != "clean" && cmp.Mergeable != "conflict" && cmp.Mergeable != "unknown" {
		t.Fatalf("mergeable: %q", cmp.Mergeable)
	}
	if cmp.Diff == "" {
		t.Fatal("expected diff")
	}
	sha := cmp.Commits[0].SHA

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/cmp/commits/"+sha[:7], nil, devTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get commit: %d %s", rec.Code, rec.Body.String())
	}
	var view struct {
		SHA     string   `json:"sha"`
		Subject string   `json:"subject"`
		Files   []string `json:"files"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.SHA != sha || view.Subject == "" {
		t.Fatalf("commit view: %+v", view)
	}
	if len(view.Files) < 1 {
		t.Fatalf("files: %v", view.Files)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/cmp/branches?sort=recent", nil, devTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("branches recent: %d %s", rec.Code, rec.Body.String())
	}
	var recent struct {
		Items []struct {
			Name string `json:"name"`
			Date string `json:"date"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &recent); err != nil {
		t.Fatal(err)
	}
	if len(recent.Items) < 2 || recent.Items[0].Name == "" {
		t.Fatalf("recent: %+v", recent.Items)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/cmp/merge-requests", createMRRequest{
		Title: "With labels", SourceBranch: "feat", TargetBranch: "main",
		Labels: []string{"enhancement"}, Assignees: []string{"devcmp"},
	}, devTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create mr: %d %s", rec.Code, rec.Body.String())
	}
	var mr mergeRequestJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &mr); err != nil {
		t.Fatal(err)
	}
	if len(mr.Labels) != 1 || mr.Labels[0] != "enhancement" {
		t.Fatalf("labels: %v", mr.Labels)
	}
	if len(mr.Assignees) != 1 || mr.Assignees[0] != "devcmp" {
		t.Fatalf("assignees: %v", mr.Assignees)
	}
}
