package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestReservedSlugRejected(t *testing.T) {
	app, _ := newTestApp(t)
	createTestUserWithRole(t, app, "admin", "senha-admin-ok", store.RoleSuperAdmin)
	router := NewRouter(app)
	tok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")
	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "repositories", Name: "Nope"}, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("slug reservado deveria 400, veio %d: %s", rec.Code, rec.Body.String())
	}
}

func TestProjectStarAndOverview(t *testing.T) {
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
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/lab/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: alice.ID, Role: store.ProjectRoleDeveloper},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, "/api/xgit/overview", nil, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("overview: %d %s", rec.Code, rec.Body.String())
	}
	var ov xgitOverviewResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &ov); err != nil {
		t.Fatal(err)
	}
	if ov.Profile.Username != "alice" || ov.RepoCount != 1 {
		t.Fatalf("overview: %+v", ov)
	}

	var lab store.Project
	if err := app.Store.DB.Where("slug = ?", "lab").First(&lab).Error; err != nil {
		t.Fatal(err)
	}
	_ = app.Store.DB.Create(&store.Issue{
		ProjectID: lab.ID, Number: 1, Title: "open-a", Status: store.IssueOpen, AuthorID: alice.ID, ThreadID: 9001,
	}).Error
	_ = app.Store.DB.Create(&store.Issue{
		ProjectID: lab.ID, Number: 2, Title: "open-b", Status: store.IssueOpen, AuthorID: alice.ID, ThreadID: 9002,
	}).Error
	_ = app.Store.DB.Create(&store.Issue{
		ProjectID: lab.ID, Number: 3, Title: "closed", Status: store.IssueClosed, AuthorID: alice.ID, ThreadID: 9003,
	}).Error
	_ = app.Store.DB.Create(&store.MergeRequest{
		ProjectID: lab.ID, Number: 1, Title: "pr-open", Status: store.MROpen,
		SourceBranch: "feat", TargetBranch: "main", AuthorID: alice.ID, ThreadID: 9101,
	}).Error
	_ = app.Store.DB.Create(&store.MergeRequest{
		ProjectID: lab.ID, Number: 2, Title: "pr-merged", Status: store.MRMerged,
		SourceBranch: "fix", TargetBranch: "main", AuthorID: alice.ID, ThreadID: 9102,
	}).Error

	rec = doJSON(t, router, http.MethodGet, "/api/xgit/overview", nil, aliceTok)
	if err := json.Unmarshal(rec.Body.Bytes(), &ov); err != nil {
		t.Fatal(err)
	}
	if len(ov.Popular) != 1 {
		t.Fatalf("popular: %+v", ov.Popular)
	}
	if ov.Popular[0].OpenIssues != 2 || ov.Popular[0].OpenPullRequests != 1 {
		t.Fatalf("counts overview: issues=%d prs=%d", ov.Popular[0].OpenIssues, ov.Popular[0].OpenPullRequests)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects?scope=mine&cards=1", nil, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var listedProjects struct {
		Items []projectResponse `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listedProjects); err != nil {
		t.Fatal(err)
	}
	if len(listedProjects.Items) != 1 || listedProjects.Items[0].OpenIssues != 2 || listedProjects.Items[0].OpenPullRequests != 1 {
		t.Fatalf("list counts: %+v", listedProjects.Items)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/star", nil, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("star: %d %s", rec.Code, rec.Body.String())
	}
	var starred projectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &starred); err != nil {
		t.Fatal(err)
	}
	if !starred.Starred || starred.StarCount != 1 {
		t.Fatalf("star resp: %+v", starred)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/xgit/stars", nil, aliceTok)
	var listed struct {
		Items []projectResponse `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Items) != 1 || listed.Items[0].Slug != "lab" {
		t.Fatalf("stars: %+v", listed.Items)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/star", nil, aliceTok)
	if err := json.Unmarshal(rec.Body.Bytes(), &starred); err != nil {
		t.Fatal(err)
	}
	if starred.Starred {
		t.Fatal("toggle deveria remover a estrela")
	}
}
