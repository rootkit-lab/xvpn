package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestLLMProvidersCatalogCRUD(t *testing.T) {
	app, _ := newTestApp(t)
	router := NewRouter(app)
	createTestUserWithRole(t, app, "admin", "senha-admin-ok", store.RoleSuperAdmin)
	tok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")

	rec := doJSON(t, router, http.MethodGet, "/api/admin/llm/providers", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var listed struct {
		Items []llmProviderJSON `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Items) < 2 {
		t.Fatalf("seed esperado ≥2 providers: %d", len(listed.Items))
	}

	rec = doJSON(t, router, http.MethodPost, "/api/admin/llm/providers", createLLMProviderRequest{
		Slug: "customlab", DisplayName: "Lab", Protocol: "openai_compat",
		BaseURL: "https://api.openai.com/v1", APIKey: "sk-test-key",
	}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created llmProviderJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !created.HasKey {
		t.Fatal("has_key deveria ser true após create com key")
	}
	if strings.Contains(rec.Body.String(), "sk-test-key") {
		t.Fatal("api_key plaintext vazou no JSON")
	}

	path := "/api/admin/llm/providers/" + strconv.FormatUint(uint64(created.ID), 10) + "/models"
	def := true
	rec = doJSON(t, router, http.MethodPost, path, createLLMModelRequest{
		ExternalID: "lab-mini", Label: "Lab Mini", IsDefault: &def,
	}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create model: %d %s", rec.Code, rec.Body.String())
	}

	var n int64
	_ = app.Store.DB.Model(&store.LLMModel{}).Count(&n)
	if n < 5 {
		t.Fatalf("models seedados: %d", n)
	}

	off := false
	rec = doJSON(t, router, http.MethodPatch, "/api/admin/llm/providers/"+strconv.FormatUint(uint64(created.ID), 10), patchLLMProviderRequest{
		Enabled: &off,
	}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodDelete, "/api/admin/llm/providers/"+strconv.FormatUint(uint64(created.ID), 10), nil, tok)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", rec.Code, rec.Body.String())
	}
}
