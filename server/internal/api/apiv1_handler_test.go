package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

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
