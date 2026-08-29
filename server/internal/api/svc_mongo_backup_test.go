package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestMongoBackupRestoreEndpoints(t *testing.T) {
	_, router, tok, fp := setupSvcApp(t)
	rec := doJSON(t, router, http.MethodPost, "/api/services", createServiceRequest{
		Slug: "appdb", Kind: "mongo", Host: "local", Bind: "wg0", Port: 27018,
	}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/services/appdb/mongo/backup", map[string]any{}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("backup: %d %s", rec.Code, rec.Body.String())
	}
	var snap struct {
		ID   string `json:"id"`
		Path string `json:"path"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil || snap.ID == "" {
		t.Fatalf("snap: %v %s", err, rec.Body.String())
	}
	if !strings.Contains(strings.Join(fp.calls, "\n"), `"op":"dump"`) {
		t.Fatalf("dump call: %v", fp.calls)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/services/appdb/mongo/backups", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/services/appdb/mongo/restore",
		map[string]any{"dry_run": true, "id": snap.ID}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("dry_run: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/services/appdb/mongo/restore",
		map[string]any{"id": snap.ID}, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("sem confirm: %d", rec.Code)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/services/appdb/mongo/restore",
		map[string]any{"confirm": true, "id": snap.ID}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("confirm: %d %s", rec.Code, rec.Body.String())
	}
}

func TestMeMongoBackupOwnsClient(t *testing.T) {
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
	var u store.User
	_ = app.Store.DB.Where("username = ?", "admin").First(&u)
	_ = app.Store.DB.Where("client_id = ? AND user_id = ?", legacy.ID, u.ID).
		FirstOrCreate(&store.ClientMember{ClientID: legacy.ID, UserID: u.ID, Role: store.ClientMemberOwner})

	rec := doJSON(t, router, http.MethodPost, "/api/me/services/portaldb/mongo/backup", map[string]any{}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("me backup: %d %s", rec.Code, rec.Body.String())
	}
}
