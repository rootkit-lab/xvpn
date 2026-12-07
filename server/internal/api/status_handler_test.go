package api

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/ops"
)

func TestHandleStatus_NoAuthRequired(t *testing.T) {
	app, _ := newTestApp(t)
	router := NewRouter(app)

	rec := doJSON(t, router, http.MethodGet, "/api/status", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d: %s", rec.Code, rec.Body.String())
	}

	var resp statusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("erro decodificando resposta: %v", err)
	}
	if resp.APIVersion != APIVersion {
		t.Fatalf("esperado api_version=%d, obtido %d", APIVersion, resp.APIVersion)
	}
	if resp.TotalPeers != 0 {
		t.Fatalf("esperava 0 peers num servidor recém-criado, obtido %d", resp.TotalPeers)
	}
	if resp.Maintenance {
		t.Fatal("maintenance não deveria estar activo sem ficheiro")
	}
}

func TestHandleStatus_MaintenanceFlag(t *testing.T) {
	app, _ := newTestApp(t)
	path := t.TempDir() + "/maintenance.json"
	app.Config.MaintenanceFile = path
	if err := ops.WriteMaintenanceActive(path, "janela de teste"); err != nil {
		t.Fatal(err)
	}
	router := NewRouter(app)
	rec := doJSON(t, router, http.MethodGet, "/api/status", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d", rec.Code)
	}
	var resp statusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !resp.Maintenance || resp.MaintenanceMessage != "janela de teste" {
		t.Fatalf("maintenance: %+v", resp)
	}
}

// TestHandleStatus_CachesShortWindow confere que chamadas consecutivas
// dentro de statusCacheTTL não repetem a consulta real ao WG (ver
// ROADMAP.md Fase 9) — sem isso, cada poll do painel/cliente batia direto
// no kernel via wgctrl.
func TestHandleStatus_CachesShortWindow(t *testing.T) {
	app, wg := newTestApp(t)
	router := NewRouter(app)

	rec := doJSON(t, router, http.MethodGet, "/api/status", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodGet, "/api/status", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d", rec.Code)
	}
	if wg.listPeersCalls != 1 {
		t.Fatalf("esperava 1 chamada real a ListPeers (cache deveria evitar a segunda), obtido %d", wg.listPeersCalls)
	}

	// Expira o cache manualmente (sem depender de time.Sleep real) e
	// confirma que uma nova consulta de fato acontece.
	app.statusCacheAt = time.Now().Add(-statusCacheTTL - time.Second)
	rec = doJSON(t, router, http.MethodGet, "/api/status", nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("esperado 200, obtido %d", rec.Code)
	}
	if wg.listPeersCalls != 2 {
		t.Fatalf("esperava 2ª chamada real após expirar o cache, obtido %d", wg.listPeersCalls)
	}
}
