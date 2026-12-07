package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestIssueLabelsColoredAPI(t *testing.T) {
	app, router, adminTok := setupGitApp(t)
	reporter := createTestUserWithRole(t, app, "lblrep", "senha-lblrep-ok", store.RoleMember)
	repTok := loginAndGetToken(t, app, router, "lblrep", "senha-lblrep-ok")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "lbl-lab", Name: "Labels"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create project: %d %s", rec.Code, rec.Body.String())
	}
	var created projectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/lbl-lab/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: reporter.ID, Role: store.ProjectRoleReporter},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lbl-lab/issues", createIssueRequest{
		Title:  "Epic",
		Labels: []string{"area/suite", "phase/active"},
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create issue: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lbl-lab/labels", nil, repTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("labels: %d %s", rec.Code, rec.Body.String())
	}
	var out struct {
		Items []labelJSON `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Items) < 2 {
		t.Fatalf("items: %+v", out.Items)
	}
	for _, it := range out.Items {
		if it.Name == "" || it.Color == "" {
			t.Fatalf("item: %+v", it)
		}
	}
}
