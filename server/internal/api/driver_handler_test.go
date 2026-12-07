package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func doJSONHost(t *testing.T, router http.Handler, method, path string, body any, token, host string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Host = host
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestDriverListRequiresCorpHost(t *testing.T) {
	app, _ := newTestApp(t)
	shared := t.TempDir()
	app.Config.DriverSharedDir = shared
	app.Config.DriverHomeRoot = t.TempDir()
	if err := os.WriteFile(filepath.Join(shared, "readme.txt"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	createTestUserWithRole(t, app, "alice", "senha-alice-ok", store.RoleMember)
	router := NewRouter(app)
	token := loginAndGetToken(t, app, router, "alice", "senha-alice-ok")

	rec := doJSON(t, router, http.MethodGet, "/api/driver/ls?root=shared", nil, token)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("sem Host corp deveria 404, veio %d %s", rec.Code, rec.Body.String())
	}

	rec2 := doJSONHost(t, router, http.MethodGet, "/api/driver/ls?root=shared", nil, token, "xdriver.corp.ihuull.com")
	if rec2.Code != http.StatusOK {
		t.Fatalf("com Host corp: %d %s", rec2.Code, rec2.Body.String())
	}
	var body struct {
		Items []struct {
			Name       string `json:"name"`
			TargetRoot string `json:"target_root"`
			Virtual    bool   `json:"virtual"`
		} `json:"items"`
		Hub bool `json:"hub"`
	}
	if err := json.Unmarshal(rec2.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if !body.Hub || len(body.Items) < 1 || body.Items[0].Name != "Global" || !body.Items[0].Virtual {
		t.Fatalf("hub esperado Global virtual, veio %+v", body)
	}

	rec3 := doJSONHost(t, router, http.MethodGet, "/api/driver/ls?root=shared&path=Global", nil, token, "xdriver.corp.ihuull.com")
	if rec3.Code != http.StatusOK {
		t.Fatalf("Global: %d %s", rec3.Code, rec3.Body.String())
	}
	var files struct {
		Items []struct {
			Name string `json:"name"`
			Path string `json:"path"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec3.Body.Bytes(), &files); err != nil {
		t.Fatal(err)
	}
	if len(files.Items) != 1 || files.Items[0].Name != "readme.txt" || files.Items[0].Path != "Global/readme.txt" {
		t.Fatalf("ficheiros Global: %+v", files)
	}
}

func TestDriverProjectRootRequiresMembership(t *testing.T) {
	app, _ := newTestApp(t)
	app.Config.DriverSharedDir = t.TempDir()
	app.Config.DriverHomeRoot = t.TempDir()
	app.Config.DriverProjectsDir = t.TempDir()
	createTestUserWithRole(t, app, "admin", "senha-admin-ok", store.RoleSuperAdmin)
	createTestUserWithRole(t, app, "bob", "senha-bob-okxx", store.RoleMember)
	router := NewRouter(app)
	adminTok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")
	bobTok := loginAndGetToken(t, app, router, "bob", "senha-bob-okxx")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{
		Org: "xcorp", Slug: "xchat", Name: "XCHAT", FilesEnabled: true,
	}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create project: %d %s", rec.Code, rec.Body.String())
	}
	if err := os.MkdirAll(filepath.Join(app.Config.DriverProjectsDir, "xcorp", "xchat"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app.Config.DriverProjectsDir, "xcorp", "xchat", "readme.md"), []byte("wiki"), 0o644); err != nil {
		t.Fatal(err)
	}

	rec = doJSONHost(t, router, http.MethodGet, "/api/driver/ls?root=project:xcorp/xchat", nil, bobTok, "xdriver.corp.ihuull.com")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("não-membro deveria 404, veio %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSONHost(t, router, http.MethodGet, "/api/driver/ls?root=project:xcorp/xchat", nil, adminTok, "xdriver.corp.ihuull.com")
	if rec.Code != http.StatusOK {
		t.Fatalf("owner/admin: %d %s", rec.Code, rec.Body.String())
	}
}

func TestDriverProjectHidesSlugFromStrangers(t *testing.T) {
	app, _ := newTestApp(t)
	app.Config.DriverSharedDir = t.TempDir()
	app.Config.DriverHomeRoot = t.TempDir()
	app.Config.DriverProjectsDir = t.TempDir()
	createTestUserWithRole(t, app, "admin", "senha-admin-ok", store.RoleSuperAdmin)
	createTestUserWithRole(t, app, "viewer", "senha-viewer-ok", store.RoleViewer)
	createTestUserWithRole(t, app, "guest", "senha-guest-okx", store.RoleMember)
	router := NewRouter(app)
	adminTok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")
	viewerTok := loginAndGetToken(t, app, router, "viewer", "senha-viewer-ok")
	guestTok := loginAndGetToken(t, app, router, "guest", "senha-guest-okx")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "lab", Name: "Lab"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created projectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	rec = doJSONHost(t, router, http.MethodGet, "/api/driver/ls?root=project:xcorp/lab", nil, viewerTok, "xdriver.corp.ihuull.com")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("viewer sem membership deveria 404 (não 403), veio %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/lab/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: mustUserID(t, app, "guest"), Role: store.ProjectRoleGuest},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPatch, "/api/projects/xcorp/lab", updateProjectRequest{FilesEnabled: boolPtr(true)}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("enable files: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSONHost(t, router, http.MethodGet, "/api/driver/ls?root=project:xcorp/lab", nil, guestTok, "xdriver.corp.ihuull.com")
	if rec.Code != http.StatusOK {
		t.Fatalf("guest deveria listar, veio %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSONHost(t, router, http.MethodPost, "/api/driver/mkdir", map[string]string{
		"root": "project:xcorp/lab", "path": "", "name": "wiki",
	}, guestTok, "xdriver.corp.ihuull.com")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("guest não deveria mkdir, veio %d %s", rec.Code, rec.Body.String())
	}
}

func mustUserID(t *testing.T, app *App, username string) uint {
	t.Helper()
	var u store.User
	if err := app.Store.DB.Where("username = ?", username).First(&u).Error; err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func boolPtr(v bool) *bool { return &v }

func TestDriverRejectsEmptyDelete(t *testing.T) {
	app, _ := newTestApp(t)
	app.Config.DriverSharedDir = t.TempDir()
	app.Config.DriverHomeRoot = t.TempDir()
	createTestUserWithRole(t, app, "alice", "senha-alice-ok", store.RoleMember)
	router := NewRouter(app)
	token := loginAndGetToken(t, app, router, "alice", "senha-alice-ok")
	rec := doJSONHost(t, router, http.MethodDelete, "/api/driver/rm", map[string]string{"root": "shared", "path": ""}, token, "xdriver.corp.ihuull.com")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("delete vazio deveria 400, veio %d", rec.Code)
	}
}

func TestDriverWriteAndInlineDownload(t *testing.T) {
	app, _ := newTestApp(t)
	shared := t.TempDir()
	app.Config.DriverSharedDir = shared
	app.Config.DriverHomeRoot = t.TempDir()
	if err := os.WriteFile(filepath.Join(shared, "nota.txt"), []byte("velho"), 0o644); err != nil {
		t.Fatal(err)
	}
	createTestUserWithRole(t, app, "alice", "senha-alice-ok", store.RoleMember)
	router := NewRouter(app)
	token := loginAndGetToken(t, app, router, "alice", "senha-alice-ok")
	host := "xdriver.corp.ihuull.com"

	rec := doJSONHost(t, router, http.MethodPut, "/api/driver/write", map[string]string{
		"root": "shared", "path": "nota.txt", "content": "novo",
	}, token, host)
	if rec.Code != http.StatusOK {
		t.Fatalf("write: %d %s", rec.Code, rec.Body.String())
	}
	got, err := os.ReadFile(filepath.Join(shared, "nota.txt"))
	if err != nil || string(got) != "novo" {
		t.Fatalf("disco=%q err=%v", got, err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/driver/download?root=shared&path=nota.txt&inline=1", nil)
	req.Host = host
	req.Header.Set("Authorization", "Bearer "+token)
	dl := httptest.NewRecorder()
	router.ServeHTTP(dl, req)
	if dl.Code != http.StatusOK {
		t.Fatalf("download: %d", dl.Code)
	}
	if !strings.Contains(dl.Header().Get("Content-Disposition"), "inline") {
		t.Fatalf("disposition=%q", dl.Header().Get("Content-Disposition"))
	}
	if dl.Body.String() != "novo" {
		t.Fatalf("body=%q", dl.Body.String())
	}
	if dl.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("faltou nosniff")
	}
}

func TestDriverInlineHTMLIsNotExecutable(t *testing.T) {
	app, _ := newTestApp(t)
	shared := t.TempDir()
	app.Config.DriverSharedDir = shared
	app.Config.DriverHomeRoot = t.TempDir()
	if err := os.WriteFile(filepath.Join(shared, "x.html"), []byte("<script>alert(1)</script>"), 0o644); err != nil {
		t.Fatal(err)
	}
	createTestUserWithRole(t, app, "alice", "senha-alice-ok", store.RoleMember)
	router := NewRouter(app)
	token := loginAndGetToken(t, app, router, "alice", "senha-alice-ok")
	req := httptest.NewRequest(http.MethodGet, "/api/driver/download?root=shared&path=x.html&inline=1", nil)
	req.Host = "xdriver.corp.ihuull.com"
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("download: %d", rec.Code)
	}
	ct := rec.Header().Get("Content-Type")
	if strings.Contains(ct, "html") {
		t.Fatalf("HTML inline não pode ser text/html: %q", ct)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("faltou nosniff")
	}
}

func TestDriverExtractRejectsUnsupported(t *testing.T) {
	app, _ := newTestApp(t)
	app.Config.DriverSharedDir = t.TempDir()
	app.Config.DriverHomeRoot = t.TempDir()
	createTestUserWithRole(t, app, "alice", "senha-alice-ok", store.RoleMember)
	router := NewRouter(app)
	token := loginAndGetToken(t, app, router, "alice", "senha-alice-ok")
	rec := doJSONHost(t, router, http.MethodPost, "/api/driver/extract", map[string]string{
		"root": "shared", "path": "x.rar",
	}, token, "xdriver.corp.ihuull.com")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("rar deveria 400, veio %d %s", rec.Code, rec.Body.String())
	}
}

func TestDriverSharedHubShortcutsAndWriteGate(t *testing.T) {
	app, _ := newTestApp(t)
	shared := t.TempDir()
	app.Config.DriverSharedDir = shared
	app.Config.DriverHomeRoot = t.TempDir()
	app.Config.DriverProjectsDir = t.TempDir()
	createTestUserWithRole(t, app, "admin", "senha-admin-ok", store.RoleSuperAdmin)
	router := NewRouter(app)
	adminTok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")
	host := "xdriver.corp.ihuull.com"

	var admin store.User
	if err := app.Store.DB.Where("username = ?", "admin").First(&admin).Error; err != nil {
		t.Fatal(err)
	}
	admin.SambaEnabled = true
	if err := app.Store.DB.Save(&admin).Error; err != nil {
		t.Fatal(err)
	}

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{
		Org: "xcorp", Slug: "hub", Name: "Hub Proj", FilesEnabled: true,
	}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create project: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSONHost(t, router, http.MethodGet, "/api/driver/ls?root=shared", nil, adminTok, host)
	if rec.Code != http.StatusOK {
		t.Fatalf("hub: %d %s", rec.Code, rec.Body.String())
	}
	var hub struct {
		Items []struct {
			Name       string `json:"name"`
			TargetRoot string `json:"target_root"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &hub); err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, it := range hub.Items {
		names[it.Name] = it.TargetRoot
	}
	if _, ok := names["Global"]; !ok {
		t.Fatalf("faltou Global: %+v", hub.Items)
	}
	if names["Meu Drive"] != "home" {
		t.Fatalf("Meu Drive: %+v", hub.Items)
	}
	if names["Hub Proj"] != "project:xcorp/hub" {
		t.Fatalf("project shortcut: %+v", hub.Items)
	}

	rec = doJSONHost(t, router, http.MethodPost, "/api/driver/mkdir", map[string]string{
		"root": "shared", "path": "", "name": "nope",
	}, adminTok, host)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("mkdir hub root deveria 400, veio %d", rec.Code)
	}

	rec = doJSONHost(t, router, http.MethodPut, "/api/driver/write", map[string]string{
		"root": "shared", "path": "Global/hello.txt", "content": "hub",
	}, adminTok, host)
	if rec.Code != http.StatusOK {
		t.Fatalf("write Global: %d %s", rec.Code, rec.Body.String())
	}
	got, err := os.ReadFile(filepath.Join(shared, "hello.txt"))
	if err != nil || string(got) != "hub" {
		t.Fatalf("disco=%q err=%v", got, err)
	}

	rec = doJSONHost(t, router, http.MethodDelete, "/api/driver/rm", map[string]string{
		"root": "shared", "path": "Global",
	}, adminTok, host)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("rm Global deveria 400, veio %d", rec.Code)
	}
}
