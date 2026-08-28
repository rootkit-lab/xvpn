package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func setupXContainerApp(t *testing.T) (*App, http.Handler, string, *fakeUserProvisioner) {
	t.Helper()
	fp := &fakeUserProvisioner{}
	app, _ := withProvisioner(t, fp)
	createTestUserWithRole(t, app, "admin", "senha-admin-ok", store.RoleSuperAdmin)
	router := NewRouter(app)
	tok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")
	return app, router, tok, fp
}

func TestXContainerCreateListDelete(t *testing.T) {
	_, router, tok, fp := setupXContainerApp(t)

	rec := doJSON(t, router, http.MethodPost, "/api/xcontainers",
		createXContainerRequest{Name: "hello-app", Image: "ubuntu:24.04"}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d: %s", rec.Code, rec.Body.String())
	}
	var created xcontainerJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Name != "hello-app" || created.HostPort < store.XContainerPortMin {
		t.Fatalf("created: %+v", created)
	}
	if !strings.Contains(created.URL, "hello-app.container.ihuull.com") {
		t.Fatalf("url: %s", created.URL)
	}
	joined := strings.Join(fp.calls, "\n")
	if !strings.Contains(joined, "ApplyXContainer(") {
		t.Fatalf("ApplyXContainer não chamado: %v", fp.calls)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/xcontainers", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list %d", rec.Code)
	}
	var list struct {
		Items []xcontainerJSON `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Items) != 1 {
		t.Fatalf("items: %d", len(list.Items))
	}

	rec = doJSON(t, router, http.MethodDelete, "/api/xcontainers/hello-app", nil, tok)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete %d: %s", rec.Code, rec.Body.String())
	}
}

func TestXContainerRejectsBadName(t *testing.T) {
	_, router, tok, _ := setupXContainerApp(t)
	rec := doJSON(t, router, http.MethodPost, "/api/xcontainers",
		createXContainerRequest{Name: "Bad_Name"}, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d %s", rec.Code, rec.Body.String())
	}
}

func TestXContainerQuotaMemberVsSuperAdmin(t *testing.T) {
	fp := &fakeUserProvisioner{}
	app, _ := withProvisioner(t, fp)
	createTestUserWithRole(t, app, "admin", "senha-admin-ok", store.RoleSuperAdmin)
	createTestUserWithRole(t, app, "alice", "senha-alice-ok", store.RoleMember)
	router := NewRouter(app)

	memberTok := loginAndGetToken(t, app, router, "alice", "senha-alice-ok")
	for i := 1; i <= store.MaxXContainersPerUser; i++ {
		name := fmt.Sprintf("m-app-%d", i)
		rec := doJSON(t, router, http.MethodPost, "/api/xcontainers",
			createXContainerRequest{Name: name, Image: "ubuntu:24.04"}, memberTok)
		if rec.Code != http.StatusCreated {
			t.Fatalf("member create #%d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	rec := doJSON(t, router, http.MethodPost, "/api/xcontainers",
		createXContainerRequest{Name: "m-app-overflow", Image: "ubuntu:24.04"}, memberTok)
	if rec.Code != http.StatusConflict {
		t.Fatalf("member overflow: got %d %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["error"] != "teto por usuário atingido" {
		t.Fatalf("error field: %v", body["error"])
	}
	if int(body["limit"].(float64)) != store.MaxXContainersPerUser {
		t.Fatalf("limit: %v", body["limit"])
	}

	superTok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")
	// Já existem 3 do member; super cria até ao 4.º próprio (além do teto default).
	for i := 1; i <= store.MaxXContainersPerUser+1; i++ {
		name := fmt.Sprintf("s-app-%d", i)
		rec := doJSON(t, router, http.MethodPost, "/api/xcontainers",
			createXContainerRequest{Name: name, Image: "ubuntu:24.04"}, superTok)
		if rec.Code != http.StatusCreated {
			t.Fatalf("super create #%d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
}

func TestXContainerAddExtraPort(t *testing.T) {
	_, router, tok, fp := setupXContainerApp(t)

	rec := doJSON(t, router, http.MethodPost, "/api/xcontainers",
		createXContainerRequest{Name: "webapp", Image: "ubuntu:24.04"}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d: %s", rec.Code, rec.Body.String())
	}
	var created xcontainerJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.ConsoleURL == "" || created.TtydPort < store.XContainerTtydPortMin {
		t.Fatalf("esperava console/ttyd: %+v", created)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/xcontainers/webapp/ports",
		addXContainerPortRequest{ContainerPort: 3000}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("add port %d: %s", rec.Code, rec.Body.String())
	}
	var updated xcontainerJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &updated)
	if len(updated.ExtraPorts) != 1 || updated.ExtraPorts[0].ContainerPort != 3000 {
		t.Fatalf("extras: %+v", updated.ExtraPorts)
	}
	if !strings.Contains(updated.ExtraPorts[0].URL, "webapp-3000.container.ihuull.com") {
		t.Fatalf("url: %s", updated.ExtraPorts[0].URL)
	}
	joined := strings.Join(fp.calls, "\n")
	if !strings.Contains(joined, `"container_port":3000`) {
		t.Fatalf("ApplyXContainer sem extra: %s", joined)
	}

	rec = doJSON(t, router, http.MethodDelete, "/api/xcontainers/webapp/ports/3000", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete port %d: %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &updated)
	if len(updated.ExtraPorts) != 0 {
		t.Fatalf("extras após delete: %+v", updated.ExtraPorts)
	}
}
