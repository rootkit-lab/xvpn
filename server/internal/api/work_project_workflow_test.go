package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestParseIssueNumberFromBranch(t *testing.T) {
	cases := []struct {
		in   string
		want uint
		ok   bool
	}{
		{"feat/113-project-workflows", 113, true},
		{"refs/heads/fix/9-foo", 9, true},
		{"chore/issue-12-bar", 12, true},
		{"docs/1", 1, true},
		{"main", 0, false},
		{"feat/no-number", 0, false},
		{"random/113-x", 0, false},
	}
	for _, tc := range cases {
		got, ok := ParseIssueNumberFromBranch(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("%q: got (%d,%v) want (%d,%v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestWorkProjectWorkflowAutoAddAssignClose(t *testing.T) {
	app, router, adminTok := setupGitApp(t)
	reporter := createTestUserWithRole(t, app, "wfrep", "senha-rep-ok-1", store.RoleMember)
	repTok := loginAndGetToken(t, app, router, "wfrep", "senha-rep-ok-1")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "wfboard", Name: "WF"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created projectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/wfboard/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: reporter.ID, Role: store.ProjectRoleReporter},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d", rec.Code)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/wfboard/work-projects", createWorkProjectRequest{
		Title: "Backlog", Template: "kanban",
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("board: %d %s", rec.Code, rec.Body.String())
	}
	var wp workProjectJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &wp); err != nil {
		t.Fatal(err)
	}
	if len(wp.Workflows) < 7 {
		t.Fatalf("workflows seeded: %+v", wp.Workflows)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/wfboard/issues", createIssueRequest{Title: "Abrir vai a Todo"}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("issue: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/wfboard/work-projects/1", nil, repTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &wp); err != nil {
		t.Fatal(err)
	}
	if len(wp.Items) != 1 || wp.Items[0].Column != "Todo" || wp.Items[0].IssueStatus != "open" {
		t.Fatalf("auto-add todo: %+v", wp.Items)
	}

	assignees := []string{"wfrep"}
	rec = doJSON(t, router, http.MethodPatch, "/api/projects/xcorp/wfboard/issues/1", patchIssueRequest{Assignees: assignees}, repTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("assign: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/wfboard/work-projects/1", nil, repTok)
	if err := json.Unmarshal(rec.Body.Bytes(), &wp); err != nil {
		t.Fatal(err)
	}
	if len(wp.Items) != 1 || wp.Items[0].Column != "In Progress" {
		t.Fatalf("assign in progress: %+v", wp.Items)
	}

	st := "closed"
	rec = doJSON(t, router, http.MethodPatch, "/api/projects/xcorp/wfboard/issues/1", patchIssueRequest{Status: &st}, repTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("close: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/wfboard/work-projects/1", nil, repTok)
	if err := json.Unmarshal(rec.Body.Bytes(), &wp); err != nil {
		t.Fatal(err)
	}
	if len(wp.Items) != 1 || wp.Items[0].Column != "Done" || wp.Items[0].IssueStatus != "closed" {
		t.Fatalf("closed done: %+v", wp.Items)
	}
}

func TestWorkProjectWorkflowAutoCloseFromDone(t *testing.T) {
	app, router, adminTok := setupGitApp(t)
	reporter := createTestUserWithRole(t, app, "wfclose", "senha-rep-ok-1", store.RoleMember)
	repTok := loginAndGetToken(t, app, router, "wfclose", "senha-rep-ok-1")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "wfclose", Name: "WF"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d", rec.Code)
	}
	var created projectResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/wfclose/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: reporter.ID, Role: store.ProjectRoleReporter},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/wfclose/work-projects", createWorkProjectRequest{
		Title: "Backlog", Template: "kanban",
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("board: %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/wfclose/issues", createIssueRequest{Title: "Fecha pelo board"}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("issue: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/wfclose/work-projects/1", nil, repTok)
	var wp workProjectJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &wp)
	if len(wp.Items) != 1 {
		t.Fatalf("items: %+v", wp.Items)
	}
	done := "Done"
	itemPath := "/api/projects/xcorp/wfclose/work-projects/1/items/" + strconv.FormatUint(uint64(wp.Items[0].ID), 10)
	rec = doJSON(t, router, http.MethodPatch, itemPath, patchWorkItemRequest{
		Column: &done,
	}, repTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("move done: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/wfclose/issues/1", nil, repTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("issue get: %d", rec.Code)
	}
	var issue issueJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &issue); err != nil {
		t.Fatal(err)
	}
	if issue.Status != store.IssueClosed {
		t.Fatalf("auto-close: %+v", issue)
	}

	rec = doJSON(t, router, http.MethodPatch, "/api/projects/xcorp/wfclose/work-projects/1/items/"+strconv.FormatUint(uint64(wp.Items[0].ID), 10), patchWorkItemRequest{
		Column: &done,
	}, repTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("second done: %d", rec.Code)
	}
}

func TestWorkProjectWorkflowClosedBackfill(t *testing.T) {
	app, router, adminTok := setupGitApp(t)
	reporter := createTestUserWithRole(t, app, "wfback", "senha-rep-ok-1", store.RoleMember)
	repTok := loginAndGetToken(t, app, router, "wfback", "senha-rep-ok-1")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "wfback", Name: "WF"}, adminTok)
	var created projectResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	doJSON(t, router, http.MethodPut, "/api/projects/xcorp/wfback/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: reporter.ID, Role: store.ProjectRoleReporter},
		},
	}, adminTok)
	doJSON(t, router, http.MethodPost, "/api/projects/xcorp/wfback/work-projects", createWorkProjectRequest{
		Title: "Backlog", Template: "kanban",
	}, repTok)
	doJSON(t, router, http.MethodPost, "/api/projects/xcorp/wfback/issues", createIssueRequest{Title: "Stuck"}, repTok)

	if err := app.Store.DB.Model(&store.Issue{}).Where("number = 1").Updates(map[string]any{
		"status":    store.IssueClosed,
		"closed_at": time.Now(),
	}).Error; err != nil {
		t.Fatal(err)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/wfback/work-projects/1", nil, repTok)
	var wp workProjectJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &wp)
	if len(wp.Items) != 1 || wp.Items[0].Column != "Done" {
		t.Fatalf("backfill: %+v", wp.Items)
	}
}

func TestWorkProjectWorkflowBranchStarted(t *testing.T) {
	app, router, adminTok := setupGitApp(t)
	reporter := createTestUserWithRole(t, app, "wfbr", "senha-rep-ok-1", store.RoleMember)
	repTok := loginAndGetToken(t, app, router, "wfbr", "senha-rep-ok-1")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "wfbr", Name: "WF"}, adminTok)
	var created projectResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	doJSON(t, router, http.MethodPut, "/api/projects/xcorp/wfbr/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: reporter.ID, Role: store.ProjectRoleReporter},
		},
	}, adminTok)
	doJSON(t, router, http.MethodPost, "/api/projects/xcorp/wfbr/work-projects", createWorkProjectRequest{
		Title: "Backlog", Template: "kanban",
	}, repTok)
	doJSON(t, router, http.MethodPost, "/api/projects/xcorp/wfbr/issues", createIssueRequest{Title: "Branch"}, repTok)

	var proj store.Project
	if err := app.Store.DB.Where("slug = ?", "wfbr").First(&proj).Error; err != nil {
		t.Fatal(err)
	}
	app.applyBranchStarted(proj, []forge.RefUpdate{{
		Ref:    "refs/heads/feat/1-branch",
		NewHex: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	}})

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/wfbr/work-projects/1", nil, repTok)
	var wp workProjectJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &wp)
	if len(wp.Items) != 1 || wp.Items[0].Column != "In Progress" {
		t.Fatalf("branch: %+v", wp.Items)
	}
}
