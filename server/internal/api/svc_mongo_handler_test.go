package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestMongoDatabaseAccess_CreateUserOncePassword(t *testing.T) {
	_, router, tok, fp := setupSvcApp(t)
	rec := doJSON(t, router, http.MethodPost, "/api/services", createServiceRequest{
		Slug: "appdb", Kind: "mongo", Host: "local", Bind: "wg0",
	}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create svc: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/services/appdb/mongo/databases", createMongoDBRequest{Name: "appdata"}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create db: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(strings.Join(fp.calls, "\n"), `"op":"ensure-db"`) {
		t.Fatalf("ensure-db não chamado: %v", fp.calls)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/services/appdb/mongo/users", createMongoUserRequest{
		Username: "appuser",
		Password: "secret-ok-12",
		Roles:    []store.ServiceMongoRoleGrant{{Role: store.MongoRoleReadWrite, DB: "appdata"}},
	}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create user: %d %s", rec.Code, rec.Body.String())
	}
	var created mongoUserJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Password != "secret-ok-12" || created.URIHint == "" {
		t.Fatalf("create: %+v", created)
	}
	if !strings.Contains(created.URIHint, "appuser@") || strings.Contains(created.URIHint, "secret") {
		t.Fatalf("uri_hint: %s", created.URIHint)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/services/appdb/mongo/users", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "secret-ok-12") {
		t.Fatal("GET não deve devolver senha")
	}

	rec = doJSON(t, router, http.MethodDelete, "/api/services/appdb/mongo/users/appuser", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(strings.Join(fp.calls, "\n"), `"op":"drop-user"`) {
		t.Fatalf("drop-user: %v", fp.calls)
	}
}

func TestMongoDatabaseAccess_RejectsControlPlaneKind(t *testing.T) {
	_, router, tok, _ := setupSvcApp(t)
	rec := doJSON(t, router, http.MethodPost, "/api/services", createServiceRequest{
		Slug: "cache", Kind: "redis", Host: "local", Bind: "loopback",
	}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodGet, "/api/services/cache/mongo/databases", nil, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400, veio %d", rec.Code)
	}
}

func TestMongoURIHint(t *testing.T) {
	got := mongoURIHint("mongodb://svc-appdb.corp.ihuull.com:27018", "app")
	want := "mongodb://app@svc-appdb.corp.ihuull.com:27018/?authSource=admin"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
