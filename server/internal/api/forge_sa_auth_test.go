package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// #186: ApiKey com forge_username + scope forge autentica no forge; sem isso, 403.
func TestForgeAuth_ServiceAccountAPIKey(t *testing.T) {
	app, _ := newTestApp(t)
	app.Config.GitDir = t.TempDir()
	createTestUser(t, app, "admin", "senha-forte-123")
	router := NewRouter(app)

	login := doJSON(t, router, http.MethodPost, "/api/auth/login", loginRequest{Username: "admin", Password: "senha-forte-123"}, "")
	if login.Code != http.StatusOK {
		t.Fatalf("login %d", login.Code)
	}
	var lr loginResponse
	_ = json.Unmarshal(login.Body.Bytes(), &lr)

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "sa-lab", Name: "SA Lab"}, lr.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create project %d: %s", rec.Code, rec.Body.String())
	}
	var dbProj store.Project
	if err := app.Store.DB.Where("slug = ?", "sa-lab").First(&dbProj).Error; err != nil {
		t.Fatal(err)
	}

	// Platform-only SA (sem forge_username) + scope forge → 403 no forge.
	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts", createSARequest{Name: "plat-only"}, lr.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create sa plat %d: %s", rec.Code, rec.Body.String())
	}
	var saPlat saResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &saPlat)
	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts/"+saPlat.ID+"/keys",
		createKeyRequest{Scopes: []string{store.ScopeForge}}, lr.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("key plat %d: %s", rec.Code, rec.Body.String())
	}
	var keyPlat keyCreatedResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &keyPlat)
	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/sa-lab", nil, keyPlat.Secret)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("plat SA no forge deveria 403, got %d %s", rec.Code, rec.Body.String())
	}

	// SA com forge_username.
	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts",
		createSARequest{Name: "ci-bot", ForgeUsername: "ci-bot"}, lr.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create sa forge %d: %s", rec.Code, rec.Body.String())
	}
	var sa saResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &sa)
	if sa.ForgeUsername != "ci-bot" || sa.ForgeUserID == nil {
		t.Fatalf("esperava forge user ligado: %+v", sa)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts/"+sa.ID+"/keys",
		createKeyRequest{Scopes: []string{store.ScopeForge, store.ScopeGit}}, lr.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("key forge %d: %s", rec.Code, rec.Body.String())
	}
	var key keyCreatedResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &key)

	// Sem membership → 404 (não vê o project).
	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/sa-lab", nil, key.Secret)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("sem membership deveria 404, got %d %s", rec.Code, rec.Body.String())
	}

	var bot store.User
	if err := app.Store.DB.Where("username = ?", "ci-bot").First(&bot).Error; err != nil {
		t.Fatal(err)
	}
	if bot.Role != store.RoleBot {
		t.Fatalf("role=%q want xbot", bot.Role)
	}
	if err := app.Store.DB.Create(&store.ProjectMember{
		ProjectID: dbProj.ID, UserID: bot.ID, Role: store.ProjectRoleDeveloper,
	}).Error; err != nil {
		t.Fatal(err)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/sa-lab", nil, key.Secret)
	if rec.Code != http.StatusOK {
		t.Fatalf("forge ApiKey com membership: %d %s", rec.Code, rec.Body.String())
	}

	// Scope errado → 403.
	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts/"+sa.ID+"/keys",
		createKeyRequest{Scopes: []string{"status"}}, lr.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("key status %d", rec.Code)
	}
	var keyStatus keyCreatedResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &keyStatus)
	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/sa-lab", nil, keyStatus.Secret)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("scope status no forge deveria 403, got %d", rec.Code)
	}

	// Path fora do allowlist (devices) → 403.
	rec = doJSON(t, router, http.MethodGet, "/api/me/devices", nil, key.Secret)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("devices com ApiKey deveria 403, got %d %s", rec.Code, rec.Body.String())
	}

	// Git Smart HTTP com Basic bot:xvpn_…
	rec = doGitBasic(t, router, http.MethodGet, "/xcorp/sa-lab/info/refs?service=git-upload-pack", nil, "ci-bot", key.Secret)
	if rec.Code != http.StatusOK && rec.Code != http.StatusNotFound {
		// NotFound se o bare ainda não existe — auth já passou.
		t.Fatalf("git ApiKey: %d %s", rec.Code, rec.Body.String())
	}

	// Username Basic divergente → 401.
	rec = doGitBasic(t, router, http.MethodGet, "/xcorp/sa-lab/info/refs?service=git-upload-pack", nil, "outro", key.Secret)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("git user divergente deveria 401, got %d", rec.Code)
	}

	// GraphQL / GitHub-compat com ApiKey (#187).
	rec = doJSON(t, router, http.MethodPost, "/api/graphql", map[string]any{
		"query": `query { repository(owner: "xcorp", name: "sa-lab") { name } }`,
	}, key.Secret)
	if rec.Code != http.StatusOK {
		t.Fatalf("graphql ApiKey: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodGet, "/api/v3/user", nil, key.Secret)
	if rec.Code != http.StatusOK {
		t.Fatalf("v3/user ApiKey: %d %s", rec.Code, rec.Body.String())
	}
}
