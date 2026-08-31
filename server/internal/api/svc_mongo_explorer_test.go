package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func seedMongoDB(t *testing.T, app *App, slug, dbName string) store.ServiceInstance {
	t.Helper()
	var row store.ServiceInstance
	if err := app.Store.DB.Where("slug = ?", slug).First(&row).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.Store.DB.Create(&store.ServiceMongoDatabase{ServiceID: row.ID, Name: dbName}).Error; err != nil {
		t.Fatal(err)
	}
	return row
}

func TestMongoExplorerCollectionsFindCount(t *testing.T) {
	app, router, tok, fp := setupSvcApp(t)
	rec := doJSON(t, router, http.MethodPost, "/api/services", createServiceRequest{
		Slug: "appdb", Kind: "mongo", Host: "local", Bind: "wg0", Port: 27018,
	}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	seedMongoDB(t, app, "appdb", "appdata")

	rec = doJSON(t, router, http.MethodGet, "/api/services/appdb/mongo/databases/appdata/collections", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("collections: %d %s", rec.Code, rec.Body.String())
	}
	var cols struct {
		Items []struct {
			Name  string `json:"name"`
			Count int64  `json:"count"`
		} `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &cols); err != nil {
		t.Fatal(err)
	}
	if len(cols.Items) < 1 {
		t.Fatalf("items: %+v", cols)
	}
	joined := strings.Join(fp.calls, "\n")
	if !strings.Contains(joined, `"op":"list-collections"`) {
		t.Fatalf("ApplySvcOut list-collections: %v", fp.calls)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/services/appdb/mongo/databases/appdata/collections/users/find",
		map[string]any{"filter": map[string]any{"active": true}, "skip": 0, "limit": 10}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("find: %d %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "AuthSecret") || strings.Contains(rec.Body.String(), "root-secret") {
		t.Fatal("segredo vazou no find")
	}

	rec = doJSON(t, router, http.MethodPost, "/api/services/appdb/mongo/databases/appdata/collections/users/count",
		map[string]any{"filter": map[string]any{}}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("count: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/services/appdb/mongo/databases/appdata/collections/users/find",
		map[string]any{"filter": map[string]any{"$where": "1==1"}}, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("$where: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, "/api/services/appdb/mongo/databases/missing/collections", nil, tok)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("db missing: %d", rec.Code)
	}
}

func TestMongoExplorerCRUDAndIndexes(t *testing.T) {
	app, router, tok, fp := setupSvcApp(t)
	rec := doJSON(t, router, http.MethodPost, "/api/services", createServiceRequest{
		Slug: "appdb", Kind: "mongo", Host: "local", Bind: "wg0", Port: 27018,
	}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	seedMongoDB(t, app, "appdb", "appdata")

	rec = doJSON(t, router, http.MethodPost, "/api/services/appdb/mongo/databases/appdata/collections/users/docs",
		map[string]any{"document": map[string]any{"email": "a@b.c"}}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("insert: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPut, "/api/services/appdb/mongo/databases/appdata/collections/users/docs/507f1f77bcf86cd799439011",
		map[string]any{"document": map[string]any{"email": "x@y.z"}}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("replace: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodDelete, "/api/services/appdb/mongo/databases/appdata/collections/users/docs/507f1f77bcf86cd799439011", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, "/api/services/appdb/mongo/databases/appdata/collections/users/indexes", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list indexes: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/services/appdb/mongo/databases/appdata/collections/users/indexes",
		map[string]any{"keys": map[string]any{"email": 1}, "unique": true}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create index: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodDelete, "/api/services/appdb/mongo/databases/appdata/collections/users/indexes/email_1", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("drop index: %d %s", rec.Code, rec.Body.String())
	}

	joined := strings.Join(fp.calls, "\n")
	for _, op := range []string{"insert-one", "replace-one", "delete-one", "list-indexes", "create-index", "drop-index"} {
		if !strings.Contains(joined, `"op":"`+op+`"`) {
			t.Fatalf("missing op %s in %v", op, fp.calls)
		}
	}
	if strings.Contains(rec.Body.String(), "root-secret") {
		t.Fatal("segredo vazou")
	}
}

func TestMeMongoExplorerOwnsClient(t *testing.T) {
	app, router, tok, _ := setupSvcApp(t)
	var legacy store.Client
	if err := app.Store.DB.Where("slug = ?", "legacy").First(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	cid := legacy.ID
	row := store.ServiceInstance{
		Slug: "portaldb", Kind: store.ServiceKindMongo, ClientID: &cid,
		Host: store.ServiceHostLocal, Bind: store.ServiceBindWG0, Port: 27019,
		Status: store.SvcReady, AuthSecret: "secret-ok-long",
	}
	if err := app.Store.DB.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	_ = app.Store.DB.Create(&store.ServiceMongoDatabase{ServiceID: row.ID, Name: "appdata"}).Error
	var u store.User
	_ = app.Store.DB.Where("username = ?", "admin").First(&u)
	_ = app.Store.DB.Where("client_id = ? AND user_id = ?", legacy.ID, u.ID).
		FirstOrCreate(&store.ClientMember{ClientID: legacy.ID, UserID: u.ID, Role: store.ClientMemberOwner})

	rec := doJSON(t, router, http.MethodGet, "/api/me/services/portaldb/mongo/databases/appdata/collections", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("me collections: %d %s", rec.Code, rec.Body.String())
	}
}
