package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/rootkit-lab/xvpn/server/internal/auth"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func issueServiceToken(t *testing.T, router http.Handler, adminTok string) string {
	t.Helper()
	rec := doJSON(t, router, http.MethodPost, "/api/xcontainers/settings/service-token", nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("issue service-token: %d %s", rec.Code, rec.Body.String())
	}
	var got struct {
		ServiceToken string `json:"service_token"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.ServiceToken == "" {
		t.Fatalf("issue body: %s err=%v", rec.Body.String(), err)
	}
	return got.ServiceToken
}

func TestServiceLLM_HostGate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	_, router, adminTok := setupGitApp(t)
	tok := issueServiceToken(t, router, adminTok)

	// Host público → 403 (host gate antes do token).
	rec := doJSONHost(t, router, http.MethodGet, "/api/services/llm/models", nil, tok, "xvpn.ihuull.com")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("host público deveria 403, veio %d %s", rec.Code, rec.Body.String())
	}
	// Host corp sem token → 401 (passou host gate, faltou token).
	rec = doJSONHost(t, router, http.MethodGet, "/api/services/llm/models", nil, "", "xadmin.corp.ihuull.com")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("corp sem token deveria 401, veio %d %s", rec.Code, rec.Body.String())
	}
	// Host corp com token inválido → 401.
	rec = doJSONHost(t, router, http.MethodGet, "/api/services/llm/models", nil, "wrong-token-xx", "xadmin.corp.ihuull.com")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("token inválido deveria 401, veio %d %s", rec.Code, rec.Body.String())
	}
}

func TestServiceLLM_Models(t *testing.T) {
	gin.SetMode(gin.TestMode)
	app, router, adminTok := setupGitApp(t)
	tok := issueServiceToken(t, router, adminTok)

	// Garante catálogo seedado e dá key ao provider glm.
	if err := store.EnsureLLMCatalog(app.Store.DB); err != nil {
		t.Fatal(err)
	}
	if err := app.Store.DB.Model(&store.LLMProvider{}).Where("slug = ?", "glm").
		Updates(map[string]any{"api_key": "test-glm-key-xx", "base_url": "https://open.bigmodel.cn/api/paas/v4"}).Error; err != nil {
		t.Fatal(err)
	}

	rec := doJSONHost(t, router, http.MethodGet, "/api/services/llm/models", nil, tok, "xadmin.corp.ihuull.com")
	if rec.Code != http.StatusOK {
		t.Fatalf("models: %d %s", rec.Code, rec.Body.String())
	}
	var got serviceLLMModelsJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.HasKey || got.Provider != "glm" || got.Model == "" {
		t.Fatalf("models payload: %+v", got)
	}
	if !strings.Contains(rec.Body.String(), "glm-4.7-flash") {
		t.Fatalf("catálogo sem glm-4.7-flash: %s", rec.Body.String())
	}
}

func TestServiceLLM_Chat(t *testing.T) {
	gin.SetMode(gin.TestMode)
	app, router, adminTok := setupGitApp(t)
	tok := issueServiceToken(t, router, adminTok)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-glm-key-xx" {
			t.Errorf("upstream auth: %s", r.Header.Get("Authorization"))
		}
		if !strings.HasSuffix(r.URL.Path, "/chat/completions") {
			t.Errorf("path inesperado: %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": "vuln"}},
			},
		})
	}))
	t.Cleanup(upstream.Close)
	app.llmHTTP = upstream.Client()

	if err := store.EnsureLLMCatalog(app.Store.DB); err != nil {
		t.Fatal(err)
	}
	// Provider glm aponta para o upstream de teste (localhost permitido
	// em modo teste pelo parseLLMBaseURL).
	if err := app.Store.DB.Model(&store.LLMProvider{}).Where("slug = ?", "glm").
		Updates(map[string]any{"api_key": "test-glm-key-xx", "base_url": upstream.URL}).Error; err != nil {
		t.Fatal(err)
	}

	rec := doJSONHost(t, router, http.MethodPost, "/api/services/llm/chat", serviceLLMChatRequest{
		Messages: []serviceLLMMessage{{Role: "user", Content: "classifique"}},
	}, tok, "xadmin.corp.ihuull.com")
	if rec.Code != http.StatusOK {
		t.Fatalf("chat: %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"vuln"`) {
		t.Fatalf("body: %s", rec.Body.String())
	}

	// Model override válido (glm-4.7-flash está no catálogo).
	rec = doJSONHost(t, router, http.MethodPost, "/api/services/llm/chat", serviceLLMChatRequest{
		Messages: []serviceLLMMessage{{Role: "user", Content: "x"}},
		Model:    "glm-4.7-flash",
	}, tok, "xadmin.corp.ihuull.com")
	if rec.Code != http.StatusOK {
		t.Fatalf("chat override: %d %s", rec.Code, rec.Body.String())
	}

	// Model override inexistente → 400.
	rec = doJSONHost(t, router, http.MethodPost, "/api/services/llm/chat", serviceLLMChatRequest{
		Messages: []serviceLLMMessage{{Role: "user", Content: "x"}},
		Model:    "nao-existe-model",
	}, tok, "xadmin.corp.ihuull.com")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("model inexistente deveria 400, veio %d %s", rec.Code, rec.Body.String())
	}
}

func TestServiceLLM_NoKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	app, router, adminTok := setupGitApp(t)
	tok := issueServiceToken(t, router, adminTok)

	// Catálogo seedado, mas nenhum provider tem key → 503.
	if err := store.EnsureLLMCatalog(app.Store.DB); err != nil {
		t.Fatal(err)
	}
	rec := doJSONHost(t, router, http.MethodPost, "/api/services/llm/chat", serviceLLMChatRequest{
		Messages: []serviceLLMMessage{{Role: "user", Content: "x"}},
	}, tok, "xadmin.corp.ihuull.com")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("sem key deveria 503, veio %d %s", rec.Code, rec.Body.String())
	}
}

func TestServiceLLM_IssueTokenRequiresAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	app, _ := newTestApp(t)
	createTestUserWithRole(t, app, "viewer", "senha-viewer-ok", store.RoleViewer)
	router := NewRouter(app)
	viewerTok := loginAndGetToken(t, app, router, "viewer", "senha-viewer-ok")

	for _, path := range []string{
		"/api/xcontainers/settings/service-token",
		"/api/config/xcodespaces/service-token",
	} {
		rec := doJSON(t, router, http.MethodPost, path, nil, viewerTok)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("viewer não pode emitir service token em %s: %d %s", path, rec.Code, rec.Body.String())
		}
	}
}

func TestXContainerSettings_GetAndMigrateToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	app, router, adminTok := setupGitApp(t)

	// Seed legado em CodespaceSettings.
	hash, err := auth.HashPassword("legacy-token-value-ok")
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Store.DB.Save(&store.CodespaceSettings{
		ID: 1, Provider: "glm", ServiceTokenHash: hash,
	}).Error; err != nil {
		t.Fatal(err)
	}

	if _, err := app.loadOrInitXContainerSettings(); err != nil {
		t.Fatalf("loadOrInit: %v", err)
	}

	rec := doJSON(t, router, http.MethodGet, "/api/xcontainers/settings", nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET settings: %d %s", rec.Code, rec.Body.String())
	}
	var got xcontainerSettingsJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.HasServiceToken {
		t.Fatal("esperava has_service_token após migrate do codespace")
	}
	if got.MaxPerUser != store.MaxXContainersPerUser || len(got.Images) == 0 {
		t.Fatalf("quotas/images incompletos: %+v", got)
	}

	// Rotate via novo endpoint; legado ainda funciona.
	_ = issueServiceToken(t, router, adminTok)
	rec = doJSON(t, router, http.MethodPost, "/api/config/xcodespaces/service-token", nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("alias legado: %d %s", rec.Code, rec.Body.String())
	}
}

func TestServiceLLMHostOK(t *testing.T) {
	cases := map[string]bool{
		"xadmin.corp.ihuull.com":          true,
		"xadmin.corp.localhost":           true,
		"xcodespaces.corp.ihuull.com":     true,
		"cs-aabbccddeeff.corp.ihuull.com": true,
		"xvpn.ihuull.com":                 false,
		"evil.example":                    false,
	}
	for host, want := range cases {
		if got := serviceLLMHostOK(host); got != want {
			t.Errorf("serviceLLMHostOK(%q)=%v want %v", host, got, want)
		}
	}
}
