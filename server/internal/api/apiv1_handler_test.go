package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestAPIv1_StatusPublic(t *testing.T) {
	app, _ := newTestApp(t)
	router := NewRouter(app)
	rec := doJSON(t, router, http.MethodGet, "/api/v1/status", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var resp v1StatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.APISurface != "v1" || resp.APIVersion != APIVersion {
		t.Fatalf("unexpected: %+v", resp)
	}
}

func TestAPIv1_MeJWEAndAPIKey(t *testing.T) {
	app, _ := newTestApp(t)
	createTestUser(t, app, "admin", "senha-forte-123")
	router := NewRouter(app)

	login := doJSON(t, router, http.MethodPost, "/api/auth/login", loginRequest{Username: "admin", Password: "senha-forte-123"}, "")
	if login.Code != http.StatusOK {
		t.Fatalf("login %d", login.Code)
	}
	var lr loginResponse
	_ = json.Unmarshal(login.Body.Bytes(), &lr)

	rec := doJSON(t, router, http.MethodGet, "/api/v1/me", nil, lr.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("me jwe %d: %s", rec.Code, rec.Body.String())
	}
	var me v1MeResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me.AuthKind != "jwe" || me.Username != "admin" {
		t.Fatalf("me jwe: %+v", me)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts", createSARequest{Name: "bot"}, lr.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create sa %d: %s", rec.Code, rec.Body.String())
	}
	var sa saResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &sa)
	if !strings.HasPrefix(sa.ID, "sa-") {
		t.Fatalf("sa id: %q", sa.ID)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts/"+sa.ID+"/keys", createKeyRequest{Scopes: []string{"status"}}, lr.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create key %d: %s", rec.Code, rec.Body.String())
	}
	var created keyCreatedResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.Secret == "" || !strings.HasPrefix(created.Secret, store.APIKeySecretPrefix) {
		t.Fatalf("secret: %q", created.Secret)
	}
	if created.ID == created.Secret {
		t.Fatal("id não deve ser o secret")
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v1/me", nil, created.Secret)
	if rec.Code != http.StatusOK {
		t.Fatalf("me apikey %d: %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &me)
	if me.AuthKind != "apikey" || me.ServiceAccountID != sa.ID {
		t.Fatalf("me apikey: %+v", me)
	}

	// List keys via GET SA list — secret must not appear
	rec = doJSON(t, router, http.MethodGet, "/api/v1/service-accounts", nil, lr.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("list %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), created.Secret) {
		t.Fatal("secret vazou na listagem")
	}

	// API key cannot create another SA
	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts", createSARequest{Name: "evil"}, created.Secret)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("esperado 403, got %d", rec.Code)
	}

	rec = doJSON(t, router, http.MethodDelete, "/api/v1/service-accounts/"+sa.ID+"/keys/"+created.ID, nil, lr.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("revoke %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodGet, "/api/v1/me", nil, created.Secret)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("após revoke esperado 401, got %d", rec.Code)
	}
}

func TestAPIv1_MeUnauthorized(t *testing.T) {
	app, _ := newTestApp(t)
	router := NewRouter(app)
	rec := doJSON(t, router, http.MethodGet, "/api/v1/me", nil, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("esperado 401, got %d", rec.Code)
	}
}

func TestAPIv1_APIKeyListAndRotate(t *testing.T) {
	app, _ := newTestApp(t)
	createTestUser(t, app, "admin", "senha-forte-123")
	router := NewRouter(app)

	login := doJSON(t, router, http.MethodPost, "/api/auth/login", loginRequest{Username: "admin", Password: "senha-forte-123"}, "")
	var lr loginResponse
	_ = json.Unmarshal(login.Body.Bytes(), &lr)

	rec := doJSON(t, router, http.MethodPost, "/api/v1/service-accounts", createSARequest{Name: "rot"}, lr.Token)
	var sa saResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &sa)

	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts/"+sa.ID+"/keys",
		createKeyRequest{Scopes: []string{"forge", "git"}}, lr.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create key %d: %s", rec.Code, rec.Body.String())
	}
	var created keyCreatedResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	rec = doJSON(t, router, http.MethodGet, "/api/v1/service-accounts/"+sa.ID+"/keys", nil, lr.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("list %d: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), `"secret"`) || strings.Contains(rec.Body.String(), created.Secret) {
		t.Fatalf("list não deve expor secret: %s", rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts/"+sa.ID+"/keys/"+created.ID+"/rotate",
		rotateKeyRequest{}, lr.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("rotate %d: %s", rec.Code, rec.Body.String())
	}
	var rotated rotateKeyResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &rotated)
	if rotated.Secret == "" || rotated.Secret == created.Secret {
		t.Fatalf("rotate deve devolver secret novo")
	}
	if rotated.RevokedKeyID != created.ID {
		t.Fatalf("revoked_key_id=%q want %q", rotated.RevokedKeyID, created.ID)
	}
	if len(rotated.Scopes) != 2 {
		t.Fatalf("scopes copiados: %v", rotated.Scopes)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v1/me", nil, created.Secret)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("key antiga deveria 401, got %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodGet, "/api/v1/me", nil, rotated.Secret)
	if rec.Code != http.StatusOK {
		t.Fatalf("key nova deveria 200, got %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts/"+sa.ID+"/keys/"+created.ID+"/rotate",
		rotateKeyRequest{}, lr.Token)
	if rec.Code != http.StatusConflict {
		t.Fatalf("re-rotate key revogada esperado 409, got %d", rec.Code)
	}
}

func TestAPIv1_APIKeyRateLimit(t *testing.T) {
	app, _ := newTestApp(t)
	app.apiKeyLimiter = newIPRateLimiter(3, time.Minute)
	createTestUser(t, app, "admin", "senha-forte-123")
	router := NewRouter(app)

	login := doJSON(t, router, http.MethodPost, "/api/auth/login", loginRequest{Username: "admin", Password: "senha-forte-123"}, "")
	var lr loginResponse
	_ = json.Unmarshal(login.Body.Bytes(), &lr)

	rec := doJSON(t, router, http.MethodPost, "/api/v1/service-accounts", createSARequest{Name: "rl"}, lr.Token)
	var sa saResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &sa)
	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts/"+sa.ID+"/keys", createKeyRequest{Scopes: []string{"*"}}, lr.Token)
	var created keyCreatedResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	for i := 0; i < 3; i++ {
		rec = doJSON(t, router, http.MethodGet, "/api/v1/me", nil, created.Secret)
		if rec.Code != http.StatusOK {
			t.Fatalf("req %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	rec = doJSON(t, router, http.MethodGet, "/api/v1/me", nil, created.Secret)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("esperado 429, got %d", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("faltou Retry-After")
	}
	// JWE not limited by apiKeyLimiter
	rec = doJSON(t, router, http.MethodGet, "/api/v1/me", nil, lr.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("jwe blocked: %d", rec.Code)
	}
}

func TestAPIv1_ResourceTags(t *testing.T) {
	app, _ := newTestApp(t)
	createTestUser(t, app, "admin", "senha-forte-123")
	router := NewRouter(app)

	login := doJSON(t, router, http.MethodPost, "/api/auth/login", loginRequest{Username: "admin", Password: "senha-forte-123"}, "")
	var lr loginResponse
	_ = json.Unmarshal(login.Body.Bytes(), &lr)

	rec := doJSON(t, router, http.MethodPost, "/api/v1/service-accounts", createSARequest{Name: "tagged"}, lr.Token)
	var sa saResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &sa)

	rec = doJSON(t, router, http.MethodPut, "/api/v1/resources/sa/"+sa.ID+"/tags",
		upsertTagsRequest{Tags: map[string]string{"env": "staging"}}, lr.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("put tags %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v1/resources/sa/"+sa.ID+"/tags", nil, lr.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("get tags %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"env":"staging"`) {
		t.Fatalf("body: %s", rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodDelete, "/api/v1/resources/sa/"+sa.ID+"/tags/env", nil, lr.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodGet, "/api/v1/resources/sa/sa-does-not-exist/tags", nil, lr.Token)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("esperado 404, got %d", rec.Code)
	}
}

func TestAPIv1_ServiceAccountQuota(t *testing.T) {
	app, _ := newTestApp(t)
	createTestUserWithRole(t, app, "admin", "senha-forte-123", store.RoleAdmin)
	router := NewRouter(app)

	var plan store.Plan
	if err := app.Store.DB.Where("slug = ?", store.InternalPlanSlug).First(&plan).Error; err != nil {
		t.Fatal(err)
	}
	ents := append([]store.Entitlement(nil), plan.Entitlements...)
	for i := range ents {
		if ents[i].Product == store.EntitlementServiceAccounts {
			ents[i].Limit = 1
		}
	}
	plan.Entitlements = ents
	if err := app.Store.DB.Save(&plan).Error; err != nil {
		t.Fatal(err)
	}

	client := store.Client{Slug: "quota-co", DisplayName: "Quota Co", Status: store.ClientStatusActive}
	if err := app.Store.DB.Create(&client).Error; err != nil {
		t.Fatal(err)
	}
	sub := store.Subscription{
		ClientID:  client.ID,
		PlanID:    plan.ID,
		Status:    store.SubscriptionActive,
		StartedAt: time.Now(),
	}
	if err := app.Store.DB.Create(&sub).Error; err != nil {
		t.Fatal(err)
	}

	login := doJSON(t, router, http.MethodPost, "/api/auth/login", loginRequest{Username: "admin", Password: "senha-forte-123"}, "")
	var lr loginResponse
	_ = json.Unmarshal(login.Body.Bytes(), &lr)

	cid := client.ID
	rec := doJSON(t, router, http.MethodPost, "/api/v1/service-accounts", createSARequest{Name: "one", ClientID: &cid}, lr.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("first %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts", createSARequest{Name: "two", ClientID: &cid}, lr.Token)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("esperado 403, got %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "quota_exceeded") {
		t.Fatalf("body: %s", rec.Body.String())
	}
}

func TestAPIv1_ListServiceAccountsPaged(t *testing.T) {
	app, _ := newTestApp(t)
	createTestUser(t, app, "admin", "senha-forte-123")
	router := NewRouter(app)
	login := doJSON(t, router, http.MethodPost, "/api/auth/login", loginRequest{Username: "admin", Password: "senha-forte-123"}, "")
	var lr loginResponse
	_ = json.Unmarshal(login.Body.Bytes(), &lr)

	for _, name := range []string{"alpha-bot", "beta-bot", "gamma-other"} {
		rec := doJSON(t, router, http.MethodPost, "/api/v1/service-accounts", createSARequest{Name: name}, lr.Token)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create %s: %d %s", name, rec.Code, rec.Body.String())
		}
	}

	rec := doJSON(t, router, http.MethodGet, "/api/v1/service-accounts?page=1&per_page=2", nil, lr.Token)
	if rec.Code != http.StatusOK {
		t.Fatalf("list %d: %s", rec.Code, rec.Body.String())
	}
	env := decodePage[saResponse](t, rec.Body.Bytes())
	if env.Page != 1 || env.PerPage != 2 || env.Total != 3 {
		t.Fatalf("envelope: %+v", env)
	}
	items := pageItems[saResponse](t, env)
	if len(items) != 2 {
		t.Fatalf("items=%d", len(items))
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v1/service-accounts?per_page=999", nil, lr.Token)
	env = decodePage[saResponse](t, rec.Body.Bytes())
	if env.PerPage != maxPerPage {
		t.Fatalf("cap per_page: %d", env.PerPage)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v1/service-accounts?q=beta", nil, lr.Token)
	env = decodePage[saResponse](t, rec.Body.Bytes())
	items = pageItems[saResponse](t, env)
	if env.Total != 1 || len(items) != 1 || items[0].Name != "beta-bot" {
		t.Fatalf("q filter: %+v items=%+v", env, items)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v1/service-accounts?page=9&per_page=25", nil, lr.Token)
	env = decodePage[saResponse](t, rec.Body.Bytes())
	items = pageItems[saResponse](t, env)
	if env.Total != 3 || len(items) != 0 {
		t.Fatalf("empty page: total=%d items=%d", env.Total, len(items))
	}
}
