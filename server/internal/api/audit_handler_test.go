package api

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestHandleListAudit_RequiresAuth(t *testing.T) {
	app, _ := newTestApp(t)
	router := NewRouter(app)

	rec := doJSON(t, router, http.MethodGet, "/api/audit", nil, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("esperado 401 sem token, obtido %d", rec.Code)
	}
}

func TestHandleListAudit_ListsMostRecentFirst(t *testing.T) {
	app, _ := newTestApp(t)
	createTestUser(t, app, "admin", "senha-admin-123")
	router := NewRouter(app)
	token := loginAndGetToken(t, app, router, "admin", "senha-admin-123")

	// O próprio login acima já gera uma entrada de auditoria. Criamos mais
	// uma ação para confirmar a ordenação (mais recente primeiro).
	rec := doJSON(t, router, http.MethodPost, "/api/users", createUserRequest{Username: "novo", Password: "senha-do-novo"}, token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("esperado 201 criando usuário, obtido %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, "/api/audit", nil, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d: %s", rec.Code, rec.Body.String())
	}

	logs := pageItems[auditLogResponse](t, decodePage[auditLogResponse](t, rec.Body.Bytes()))
	if len(logs) < 2 {
		t.Fatalf("esperava ao menos 2 entradas de auditoria (login + user.create), obtido %d", len(logs))
	}
	if logs[0].Action != "user.create" {
		t.Fatalf("esperava a entrada mais recente ser user.create, obtido %q", logs[0].Action)
	}
}

func TestHandleListAudit_FilterClientAndAuthKind(t *testing.T) {
	app, _ := newTestApp(t)
	createTestUser(t, app, "admin", "senha-admin-123")
	router := NewRouter(app)
	token := loginAndGetToken(t, app, router, "admin", "senha-admin-123")

	client := store.Client{Slug: "audit-co", DisplayName: "Audit Co", Status: store.ClientStatusActive}
	if err := app.Store.DB.Create(&client).Error; err != nil {
		t.Fatal(err)
	}
	cid := client.ID
	rec := doJSON(t, router, http.MethodPost, "/api/v1/service-accounts", createSARequest{Name: "audited", ClientID: &cid}, token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create sa %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, "/api/audit?auth_kind=jwe&q=service", nil, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("list %d", rec.Code)
	}
	logs := pageItems[auditLogResponse](t, decodePage[auditLogResponse](t, rec.Body.Bytes()))
	if len(logs) < 1 {
		t.Fatal("expected audit row")
	}
	found := false
	for _, l := range logs {
		if l.Action == "service_account.create" && l.AuthKind == "jwe" && l.ClientID != nil && *l.ClientID == cid {
			if l.ActorID == "" {
				t.Fatal("actor_id empty")
			}
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("missing enriched audit: %+v", logs)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/audit?client_id="+strconv.FormatUint(uint64(cid), 10), nil, token)
	logs = pageItems[auditLogResponse](t, decodePage[auditLogResponse](t, rec.Body.Bytes()))
	if len(logs) < 1 {
		t.Fatal("client_id filter empty")
	}
	for _, l := range logs {
		if l.ClientID == nil || *l.ClientID != cid {
			t.Fatalf("leak other tenant: %+v", l)
		}
	}
}
