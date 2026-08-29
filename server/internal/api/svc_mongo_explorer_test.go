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
