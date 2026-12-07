package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestDeleteIssueRBACAndCascade(t *testing.T) {
	app, router, adminTok := setupGitApp(t)
	reporter := createTestUserWithRole(t, app, "rep", "senha-rep-ok-1", store.RoleMember)
	repTok := loginAndGetToken(t, app, router, "rep", "senha-rep-ok-1")
	guest := createTestUserWithRole(t, app, "gst", "senha-gst-ok-1", store.RoleMember)
	gstTok := loginAndGetToken(t, app, router, "gst", "senha-gst-ok-1")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "lab", Name: "Lab"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create project: %d %s", rec.Code, rec.Body.String())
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

	// reporter cria a issue e comenta (gera Message na thread).
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/issues", createIssueRequest{
		Title: "Apagar", Body: "detalhe",
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create issue: %d %s", rec.Code, rec.Body.String())
	}
	var issue issueJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &issue); err != nil {
		t.Fatal(err)
	}
	threadID := issue.ThreadID
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/issues/1/comments", map[string]string{"body": "um comentário"}, repTok)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("comment: %d %s", rec.Code, rec.Body.String())
	}

	// guest e reporter não podem apagar (precisa maintainer/forge).
	rec = doJSON(t, router, http.MethodDelete, "/api/projects/xcorp/lab/issues/1", nil, gstTok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("guest delete: quer 403, veio %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodDelete, "/api/projects/xcorp/lab/issues/1", nil, repTok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("reporter delete: quer 403, veio %d", rec.Code)
	}

	// owner/forge apaga.
	rec = doJSON(t, router, http.MethodDelete, "/api/projects/xcorp/lab/issues/1", nil, adminTok)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("admin delete: quer 204, veio %d %s", rec.Code, rec.Body.String())
	}

	// a issue some (404).
	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/issues/1", nil, adminTok)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete: quer 404, veio %d", rec.Code)
	}

	// cascade: issue, thread e mensagens removidas.
	var n int64
	if err := app.Store.DB.Model(&store.Issue{}).Where("number = ?", 1).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("issue ainda existe: %d", n)
	}
	if err := app.Store.DB.Model(&store.DirectThread{}).Where("id = ?", threadID).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("thread ainda existe: %d", n)
	}
	if err := app.Store.DB.Model(&store.Message{}).Where("thread_id = ?", threadID).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("mensagens ainda existem: %d", n)
	}
}
