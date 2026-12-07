package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestAPIv1_NetworksWithAPIKey(t *testing.T) {
	app, _ := withProvisioner(t, &fakeUserProvisioner{})
	createTestUser(t, app, "admin", "senha-forte-123")
	router := NewRouter(app)

	login := doJSON(t, router, http.MethodPost, "/api/auth/login", loginRequest{Username: "admin", Password: "senha-forte-123"}, "")
	var lr loginResponse
	_ = json.Unmarshal(login.Body.Bytes(), &lr)

	rec := doJSON(t, router, http.MethodPost, "/api/v1/service-accounts", createSARequest{Name: "net-bot"}, lr.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("sa %d: %s", rec.Code, rec.Body.String())
	}
	var sa saResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &sa)

	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts/"+sa.ID+"/keys",
		createKeyRequest{Scopes: []string{"networks"}}, lr.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("key %d: %s", rec.Code, rec.Body.String())
	}
	var key keyCreatedResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &key)

	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts/"+sa.ID+"/keys",
		createKeyRequest{Scopes: []string{"status"}}, lr.Token)
	var keyNoScope keyCreatedResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &keyNoScope)

	rec = doJSON(t, router, http.MethodPost, "/api/v1/networks",
		createV1NetworkRequest{Slug: "v1lab", Name: "V1 Lab", CorpAccess: true}, key.Secret)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create net %d: %s", rec.Code, rec.Body.String())
	}
	var created v1NetworkResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if !strings.HasPrefix(created.ID, "net-") || created.Slug != "v1lab" {
		t.Fatalf("created: %+v", created)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/networks",
		createV1NetworkRequest{Slug: "denied"}, keyNoScope.Secret)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("esperado 403 sem scope, got %d", rec.Code)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v1/networks/"+created.ID, nil, key.Secret)
	if rec.Code != http.StatusOK {
		t.Fatalf("get %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v1/networks?q=v1lab&per_page=10", nil, key.Secret)
	env := decodePage[v1NetworkResponse](t, rec.Body.Bytes())
	items := pageItems[v1NetworkResponse](t, env)
	if env.Total < 1 || len(items) < 1 || items[0].ID != created.ID {
		t.Fatalf("list: %+v items=%+v", env, items)
	}
}

func TestAPIv1_NetworksJWEAdmin(t *testing.T) {
	app, _ := withProvisioner(t, &fakeUserProvisioner{})
	createTestUser(t, app, "admin", "senha-forte-123")
	router := NewRouter(app)
	login := doJSON(t, router, http.MethodPost, "/api/auth/login", loginRequest{Username: "admin", Password: "senha-forte-123"}, "")
	var lr loginResponse
	_ = json.Unmarshal(login.Body.Bytes(), &lr)

	rec := doJSON(t, router, http.MethodPost, "/api/v1/networks",
		createV1NetworkRequest{Slug: "jwnet"}, lr.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d: %s", rec.Code, rec.Body.String())
	}
	var created v1NetworkResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if !strings.HasPrefix(created.ID, "net-") {
		t.Fatalf("%+v", created)
	}
}
