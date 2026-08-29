package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestMongoMetricsEndpoint(t *testing.T) {
	_, router, tok, fp := setupSvcApp(t)
	rec := doJSON(t, router, http.MethodPost, "/api/services", createServiceRequest{
		Slug: "appdb", Kind: "mongo", Host: "local", Bind: "wg0", Port: 27018,
	}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, "/api/services/appdb/mongo/metrics", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics: %d %s", rec.Code, rec.Body.String())
	}
	var m mongoMetricsJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m.Connections.Current != 12 || m.Connections.Available != 100 {
		t.Fatalf("connections: %+v", m.Connections)
	}
	if m.DataSize == 0 || m.IndexSize == 0 {
		t.Fatalf("storage: %+v", m)
	}
	if strings.Contains(rec.Body.String(), "password") || strings.Contains(rec.Body.String(), "root-secret") {
		t.Fatal("senha vazou nas métricas")
	}
	joined := strings.Join(fp.calls, "\n")
	if !strings.Contains(joined, "ApplySvcOut(") || !strings.Contains(joined, `"op":"metrics"`) {
		t.Fatalf("ApplySvcOut metrics: %v", fp.calls)
	}

	// Cache: segunda chamada não re-invoca o provisioner.
	n := len(fp.calls)
	rec = doJSON(t, router, http.MethodGet, "/api/services/appdb/mongo/metrics", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("cached: %d", rec.Code)
	}
	if len(fp.calls) != n {
		t.Fatalf("esperava cache (sem nova chamada), calls=%d→%d", n, len(fp.calls))
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &m)
	if !m.Cached {
		t.Fatal("esperava cached=true")
	}

	rec = doJSON(t, router, http.MethodGet, "/api/services/appdb/mongo/metrics", nil, tok)
	// Redis service should 400
	rec = doJSON(t, router, http.MethodPost, "/api/services", createServiceRequest{
		Slug: "cache2", Kind: "redis", Host: "local", Bind: "wg0",
	}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("redis: %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodGet, "/api/services/cache2/mongo/metrics", nil, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("não-mongo: %d %s", rec.Code, rec.Body.String())
	}
}

func TestMeMongoMetricsOwnsClient(t *testing.T) {
	app, router, tok, _ := setupSvcApp(t)
	// Create legacy client membership for admin via seed already exists;
	// create mongo owned by legacy client.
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
	// Ensure admin is member of legacy client.
	var u store.User
	_ = app.Store.DB.Where("username = ?", "admin").First(&u)
	_ = app.Store.DB.Where("client_id = ? AND user_id = ?", legacy.ID, u.ID).
		FirstOrCreate(&store.ClientMember{ClientID: legacy.ID, UserID: u.ID, Role: store.ClientMemberOwner})

	rec := doJSON(t, router, http.MethodGet, "/api/me/services/portaldb/mongo/metrics", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("me metrics: %d %s", rec.Code, rec.Body.String())
	}
}
