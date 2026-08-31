package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestUserWorkProjectMultiView(t *testing.T) {
	app, _ := newTestApp(t)
	createTestUserWithRole(t, app, "admin", "senha-admin-ok", store.RoleSuperAdmin)
	alice := createTestUserWithRole(t, app, "alice", "senha-alice-ok", store.RoleMember)
	router := NewRouter(app)
	adminTok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")
	aliceTok := loginAndGetToken(t, app, router, "alice", "senha-alice-ok")

	rec := doJSON(t, router, http.MethodPost, "/api/xgit/work-projects", createWorkProjectRequest{
		Title: "Backlog", Template: "kanban",
	}, aliceTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create user wp: %d %s", rec.Code, rec.Body.String())
	}
	var wp workProjectJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &wp); err != nil {
		t.Fatal(err)
	}
	if wp.Number < 1 || len(wp.Views) < 2 {
		t.Fatalf("expected multi-view seed: %+v", wp)
	}
	layouts := map[string]bool{}
	for _, v := range wp.Views {
		layouts[v.Layout] = true
	}
	if !layouts["board"] || !layouts["table"] || !layouts["list"] {
		t.Fatalf("views: %+v", wp.Views)
	}

	n := strconv.FormatUint(uint64(wp.Number), 10)
	rec = doJSON(t, router, http.MethodPost, "/api/xgit/work-projects/"+n+"/items", createWorkItemRequest{
		Title: "Draft A",
	}, aliceTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("item: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPatch, "/api/xgit/work-projects/"+n, patchWorkProjectRequest{
		AddView: &store.WorkProjectView{Name: "Extra list", Layout: "list"},
	}, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("add view: %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &wp)
	if len(wp.Views) < 4 {
		t.Fatalf("after add_view: %+v", wp.Views)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/xgit/work-projects", nil, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d", rec.Code)
	}
	var list struct {
		Items []workProjectJSON `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Items) == 0 {
		t.Fatal("expected profile projects")
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "lab", Name: "Lab"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("repo: %d %s", rec.Code, rec.Body.String())
	}
	var created projectResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/lab/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: alice.ID, Role: store.ProjectRoleDeveloper},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/work-projects", createWorkProjectRequest{
		Title: "Repo board", Template: "table",
	}, aliceTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("repo wp: %d %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &wp)
	if len(wp.Views) < 2 || wp.Repo != "xcorp/lab" {
		t.Fatalf("repo wp views/repo: %+v", wp)
	}
}
