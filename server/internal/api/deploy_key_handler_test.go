package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestProjectDeployKeysCRUD(t *testing.T) {
	app, _ := newTestApp(t)
	createTestUserWithRole(t, app, "admin", "senha-admin-ok", store.RoleSuperAdmin)
	router := NewRouter(app)
	tok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{
		Org: "xcorp", Slug: "lab", Name: "Lab",
	}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}

	key := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGRlcGxveS10ZXN0LWtleSBkZXBsb3k="
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/deploy-keys", createDeployKeyRequest{
		Title: "ci", PublicKey: key,
	}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create key: %d %s", rec.Code, rec.Body.String())
	}
	var created deployKeyJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == 0 || !created.ReadOnly || created.Fingerprint == "" {
		t.Fatalf("resp: %+v", created)
	}

	content, err := app.renderForgeAuthorizedKeys()
	if err != nil {
		t.Fatal(err)
	}
	ident := "deploy-" + strconv.FormatUint(uint64(created.ID), 10)
	if !strings.Contains(content, ident) {
		t.Fatalf("authorized_keys sem deploy identity:\n%s", content)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/deploy-keys", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d", rec.Code)
	}
	var listed struct {
		Items []deployKeyJSON `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Items) != 1 {
		t.Fatalf("items: %+v", listed.Items)
	}

	rec = doJSON(t, router, http.MethodDelete, "/api/projects/xcorp/lab/deploy-keys/"+strconv.FormatUint(uint64(created.ID), 10), nil, tok)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
	content, _ = app.renderForgeAuthorizedKeys()
	if strings.Contains(content, ident) {
		t.Fatal("identity deveria ter sumido do authorized_keys")
	}
}
