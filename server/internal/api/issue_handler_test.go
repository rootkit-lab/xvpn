package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestIssueLifecycleRBAC(t *testing.T) {
	app, router, adminTok := setupGitApp(t)
	reporter := createTestUserWithRole(t, app, "rep", "senha-rep-ok-1", store.RoleMember)
	repTok := loginAndGetToken(t, app, router, "rep", "senha-rep-ok-1")
	guest := createTestUserWithRole(t, app, "gst", "senha-gst-ok-1", store.RoleMember)
	gstTok := loginAndGetToken(t, app, router, "gst", "senha-gst-ok-1")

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
			{UserID: reporter.ID, Role: store.ProjectRoleReporter},
			{UserID: guest.ID, Role: store.ProjectRoleGuest},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/issues", createIssueRequest{
		Title: "Primeira", Body: "detalhe", Labels: []string{"bug"},
	}, gstTok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("guest create: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/issues", createIssueRequest{
		Title: "Primeira", Body: "detalhe", Labels: []string{"bug"}, Assignee: []string{"rep"},
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("reporter create: %d %s", rec.Code, rec.Body.String())
	}
	var issue issueJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &issue); err != nil {
		t.Fatal(err)
	}
	if issue.Number != 1 || issue.Status != store.IssueOpen || issue.ThreadID == 0 || issue.Author != "rep" {
		t.Fatalf("issue: %+v", issue)
	}
	if len(issue.Assignees) != 1 || issue.Assignees[0] != "rep" {
		t.Fatalf("assignees: %v", issue.Assignees)
	}

	var th store.DirectThread
	if err := app.Store.DB.First(&th, issue.ThreadID).Error; err != nil {
		t.Fatal(err)
	}
	if th.Kind != store.ThreadKindIssue {
		t.Fatalf("thread kind: %q", th.Kind)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/issues", nil, gstTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("guest list: %d", rec.Code)
	}
	var listed struct {
		Items []issueJSON `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Items) != 1 {
		t.Fatalf("list: %+v", listed.Items)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/issues/1", nil, gstTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("guest get: %d", rec.Code)
	}

	closed := "closed"
	rec = doJSON(t, router, http.MethodPatch, "/api/projects/xcorp/lab/issues/1", patchIssueRequest{Status: &closed}, gstTok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("guest patch: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPatch, "/api/projects/xcorp/lab/issues/1", patchIssueRequest{Status: &closed}, repTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("close: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &issue); err != nil {
		t.Fatal(err)
	}
	if issue.Status != store.IssueClosed || issue.ClosedBy != "rep" {
		t.Fatalf("closed: %+v", issue)
	}

	open := "open"
	rec = doJSON(t, router, http.MethodPatch, "/api/projects/xcorp/lab/issues/1", patchIssueRequest{Status: &open}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("reopen: %d %s", rec.Code, rec.Body.String())
	}
	issue = issueJSON{}
	if err := json.Unmarshal(rec.Body.Bytes(), &issue); err != nil {
		t.Fatal(err)
	}
	if issue.Status != store.IssueOpen || issue.ClosedBy != "" {
		t.Fatalf("reopened: %+v", issue)
	}
}

func TestIssueFiltersMilestoneAndLabels(t *testing.T) {
	app, router, adminTok := setupGitApp(t)
	reporter := createTestUserWithRole(t, app, "rep", "senha-rep-ok-1", store.RoleMember)
	repTok := loginAndGetToken(t, app, router, "rep", "senha-rep-ok-1")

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
			{UserID: reporter.ID, Role: store.ProjectRoleReporter},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/milestones", createMilestoneRequest{Title: "v1"}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("milestone: %d %s", rec.Code, rec.Body.String())
	}
	var ms milestoneJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &ms); err != nil {
		t.Fatal(err)
	}
	if ms.Number != 1 {
		t.Fatalf("milestone number: %+v", ms)
	}

	one := uint(1)
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/issues", createIssueRequest{
		Title: "Bug no login", Body: "ping @rep", Labels: []string{"bug"}, Assignee: []string{"rep"}, Milestone: &one,
	}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("issue1: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/issues", createIssueRequest{
		Title: "Docs", Body: "sem menção", Labels: []string{"docs"},
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("issue2: %d %s", rec.Code, rec.Body.String())
	}

	type listed struct {
		Items       []issueJSON `json:"items"`
		OpenCount   int         `json:"open_count"`
		ClosedCount int         `json:"closed_count"`
	}
	get := func(qs string) listed {
		t.Helper()
		r := doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/issues"+qs, nil, repTok)
		if r.Code != http.StatusOK {
			t.Fatalf("list %s: %d %s", qs, r.Code, r.Body.String())
		}
		var out listed
		if err := json.Unmarshal(r.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	all := get("")
	if len(all.Items) != 2 || all.OpenCount != 2 {
		t.Fatalf("all: %+v", all)
	}
	assigned := get("?assignee=me")
	if len(assigned.Items) != 1 || assigned.Items[0].Title != "Bug no login" {
		t.Fatalf("assignee: %+v", assigned.Items)
	}
	authored := get("?author=rep")
	if len(authored.Items) != 1 || authored.Items[0].Title != "Docs" {
		t.Fatalf("author: %+v", authored.Items)
	}
	labeled := get("?label=bug")
	if len(labeled.Items) != 1 {
		t.Fatalf("label: %+v", labeled.Items)
	}
	mentioned := get("?mentioned=me")
	if len(mentioned.Items) != 1 || mentioned.Items[0].Number != 1 {
		t.Fatalf("mentioned: %+v", mentioned.Items)
	}
	byMS := get("?milestone=1")
	if len(byMS.Items) != 1 || byMS.Items[0].Milestone == nil || *byMS.Items[0].Milestone != 1 {
		t.Fatalf("milestone filter: %+v", byMS.Items)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/labels", nil, repTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("labels: %d %s", rec.Code, rec.Body.String())
	}
}

func TestIssueSubIssuesAndLinkedMR(t *testing.T) {
	app, router, adminTok := setupGitApp(t)
	reporter := createTestUserWithRole(t, app, "subrep", "senha-subrep-ok", store.RoleMember)
	repTok := loginAndGetToken(t, app, router, "subrep", "senha-subrep-ok")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "subs", Name: "Subs"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created projectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/subs/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: reporter.ID, Role: store.ProjectRoleDeveloper},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}

	parentN := uint(1)
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/subs/issues", createIssueRequest{
		Title: "Parent", Body: "root",
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("parent: %d %s", rec.Code, rec.Body.String())
	}
	var parent issueJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &parent); err != nil {
		t.Fatal(err)
	}
	parentN = parent.Number

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/subs/issues", createIssueRequest{
		Title: "Child", Body: "sub", ParentID: &parentN,
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("child: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/subs/issues/"+fmt.Sprint(parentN), nil, repTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get parent: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &parent); err != nil {
		t.Fatal(err)
	}
	if len(parent.SubIssues) != 1 || parent.SubIssues[0].Number != parentN+1 {
		t.Fatalf("sub_issues: %+v", parent.SubIssues)
	}

	var proj store.Project
	if err := app.Store.DB.Where("slug = ?", "subs").First(&proj).Error; err != nil {
		t.Fatal(err)
	}
	mr := store.MergeRequest{
		ProjectID:    proj.ID,
		Number:       1,
		Title:        "Link PR",
		Description:  "Closes #1",
		SourceBranch: "feat/x",
		TargetBranch: "main",
		AuthorID:     reporter.ID,
		Status:       store.MROpen,
		ThreadID:     1,
	}
	if err := app.Store.DB.Create(&mr).Error; err != nil {
		t.Fatal(err)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/subs/issues/1", nil, repTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get linked: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &parent); err != nil {
		t.Fatal(err)
	}
	if len(parent.LinkedMergeRequests) != 1 || parent.LinkedMergeRequests[0].SourceBranch != "feat/x" {
		t.Fatalf("linked MRs: %+v", parent.LinkedMergeRequests)
	}
}

func TestIssueCommentsListAndCreate(t *testing.T) {
	app, router, adminTok := setupGitApp(t)
	reporter := createTestUserWithRole(t, app, "icrep", "senha-icrep-ok", store.RoleMember)
	repTok := loginAndGetToken(t, app, router, "icrep", "senha-icrep-ok")
	guest := createTestUserWithRole(t, app, "icgst", "senha-icgst-ok", store.RoleMember)
	gstTok := loginAndGetToken(t, app, router, "icgst", "senha-icgst-ok")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "ic", Name: "IC"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created projectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/ic/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: reporter.ID, Role: store.ProjectRoleReporter},
			{UserID: guest.ID, Role: store.ProjectRoleGuest},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/ic/issues", createIssueRequest{
		Title: "Discuss", Body: "detalhe",
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("issue: %d %s", rec.Code, rec.Body.String())
	}
	var issue issueJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &issue); err != nil {
		t.Fatal(err)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/ic/issues/1/comments", nil, gstTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("guest list comments: %d %s", rec.Code, rec.Body.String())
	}
	env := decodePage[issueCommentJSON](t, rec.Body.Bytes())
	items := pageItems[issueCommentJSON](t, env)
	// F9: xbot posta checklist de higiene no create (#188).
	if env.Total != 1 || len(items) != 1 || items[0].Author != "xbot" || !strings.Contains(items[0].Body, issueHygieneMarker) {
		t.Fatalf("esperava só hygiene bot: total=%d %+v", env.Total, items)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/ic/issues/1/comments", createIssueCommentRequest{Body: "primeiro comment"}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create comment: %d %s", rec.Code, rec.Body.String())
	}
	var createdComment issueCommentJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &createdComment); err != nil {
		t.Fatal(err)
	}
	if createdComment.Body != "primeiro comment" || createdComment.Author != "icrep" {
		t.Fatalf("comment: %+v", createdComment)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/ic/issues/1/comments", nil, gstTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list after comment: %d %s", rec.Code, rec.Body.String())
	}
	env = decodePage[issueCommentJSON](t, rec.Body.Bytes())
	items = pageItems[issueCommentJSON](t, env)
	if env.Total != 2 || len(items) != 2 {
		t.Fatalf("listed: total=%d %+v", env.Total, items)
	}
	human := items[1]
	if human.Body != "primeiro comment" || human.Author != "icrep" {
		t.Fatalf("human comment: %+v", human)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/ic/issues/1/comments", createIssueCommentRequest{Body: "guest tenta"}, gstTok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("guest comment: %d %s", rec.Code, rec.Body.String())
	}
}

func TestIssueBodyRuneLimit(t *testing.T) {
	app, router, adminTok := setupGitApp(t)
	reporter := createTestUserWithRole(t, app, "blim", "senha-blim-ok-1", store.RoleMember)
	tok := loginAndGetToken(t, app, router, "blim", "senha-blim-ok-1")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "blim", Name: "BodyLim"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created projectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/blim/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: reporter.ID, Role: store.ProjectRoleReporter},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}

	// Former 8k cap must succeed; absolute max+1 must fail.
	overOld := strings.Repeat("á", 8001)
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/blim/issues", createIssueRequest{
		Title: "corpo longo", Body: overOld,
	}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create >8k: %d %s", rec.Code, rec.Body.String())
	}
	var issue issueJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &issue); err != nil {
		t.Fatal(err)
	}
	if len([]rune(issue.Body)) != 8001 {
		t.Fatalf("body runes: %d", len([]rune(issue.Body)))
	}

	tooBig := strings.Repeat("b", maxIssueBodyRunes+1)
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/blim/issues", createIssueRequest{
		Title: "overflow", Body: tooBig,
	}, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("create over max: %d %s", rec.Code, rec.Body.String())
	}

	atMax := strings.Repeat("c", maxIssueBodyRunes)
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/blim/issues/1/comments", createIssueCommentRequest{Body: atMax}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("comment at max: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/blim/issues/1/comments", createIssueCommentRequest{Body: tooBig}, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("comment over max: %d %s", rec.Code, rec.Body.String())
	}

	patchOver := tooBig
	rec = doJSON(t, router, http.MethodPatch, "/api/projects/xcorp/blim/issues/1", patchIssueRequest{Body: &patchOver}, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("patch over max: %d %s", rec.Code, rec.Body.String())
	}
	patchOK := overOld
	rec = doJSON(t, router, http.MethodPatch, "/api/projects/xcorp/blim/issues/1", patchIssueRequest{Body: &patchOK}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch >8k: %d %s", rec.Code, rec.Body.String())
	}
}
