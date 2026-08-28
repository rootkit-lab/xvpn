package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/provision"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

type llmProviderJSON struct {
	ID          uint            `json:"id"`
	Slug        string          `json:"slug"`
	DisplayName string          `json:"display_name"`
	Protocol    string          `json:"protocol"`
	BaseURL     string          `json:"base_url"`
	HasKey      bool            `json:"has_key"`
	Enabled     bool            `json:"enabled"`
	Sort        int             `json:"sort"`
	Models      []llmModelAdmin `json:"models,omitempty"`
}

type llmModelAdmin struct {
	ID         uint   `json:"id"`
	ProviderID uint   `json:"provider_id"`
	ExternalID string `json:"external_id"`
	Label      string `json:"label"`
	Enabled    bool   `json:"enabled"`
	IsDefault  bool   `json:"is_default"`
	Sort       int    `json:"sort"`
}

type createLLMProviderRequest struct {
	Slug        string `json:"slug"`
	DisplayName string `json:"display_name"`
	Protocol    string `json:"protocol"`
	BaseURL     string `json:"base_url"`
	APIKey      string `json:"api_key"`
	Enabled     *bool  `json:"enabled"`
	Sort        *int   `json:"sort"`
}

type patchLLMProviderRequest struct {
	DisplayName *string `json:"display_name"`
	Protocol    *string `json:"protocol"`
	BaseURL     *string `json:"base_url"`
	APIKey      *string `json:"api_key"`
	Enabled     *bool   `json:"enabled"`
	Sort        *int    `json:"sort"`
}

type createLLMModelRequest struct {
	ExternalID string `json:"external_id"`
	Label      string `json:"label"`
	Enabled    *bool  `json:"enabled"`
	IsDefault  *bool  `json:"is_default"`
	Sort       *int   `json:"sort"`
}

type patchLLMModelRequest struct {
	ExternalID *string `json:"external_id"`
	Label      *string `json:"label"`
	Enabled    *bool   `json:"enabled"`
	IsDefault  *bool   `json:"is_default"`
	Sort       *int    `json:"sort"`
}

type testLLMProviderRequest struct {
	Model  *string `json:"model"`
	APIKey *string `json:"api_key"`
}

func (a *App) ensureLLMCatalog(c *gin.Context) bool {
	if err := store.EnsureLLMCatalog(a.Store.DB); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao inicializar catálogo LLM"})
		return false
	}
	return true
}

func (a *App) handleListLLMProviders(c *gin.Context) {
	if !a.ensureLLMCatalog(c) {
		return
	}
	var rows []store.LLMProvider
	if err := a.Store.DB.Preload("Models", func(db *gorm.DB) *gorm.DB {
		return db.Order("sort asc, id asc")
	}).Order("sort asc, id asc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]llmProviderJSON, 0, len(rows))
	for _, row := range rows {
		items = append(items, a.llmProviderJSON(row, true))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleCreateLLMProvider(c *gin.Context) {
	if !a.ensureLLMCatalog(c) {
		return
	}
	var req createLLMProviderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if slug == "" || utf8.RuneCountInString(slug) > 32 || strings.ContainsAny(slug, " \t\n/") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slug inválido"})
		return
	}
	name := strings.TrimSpace(req.DisplayName)
	if name == "" {
		name = slug
	}
	proto := normalizeLLMProtocol(req.Protocol)
	if proto == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "protocol inválido"})
		return
	}
	base := strings.TrimSpace(req.BaseURL)
	if base != "" {
		if _, err := parseLLMBaseURL(base); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}
	key := strings.TrimSpace(req.APIKey)
	if key != "" && (len(key) > maxLLMKeyLen || strings.ContainsAny(key, "\n\r")) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "api_key inválida"})
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	sort := 100
	if req.Sort != nil {
		sort = *req.Sort
	}
	row := store.LLMProvider{
		Slug: slug, DisplayName: name, Protocol: proto, BaseURL: base,
		APIKey: key, Enabled: enabled, Sort: sort,
	}
	if err := a.Store.DB.Create(&row).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "slug já existe"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "llm.provider.create", slug)
	c.JSON(http.StatusCreated, a.llmProviderJSON(row, true))
}

func (a *App) handleGetLLMProvider(c *gin.Context) {
	if !a.ensureLLMCatalog(c) {
		return
	}
	row, ok := a.loadLLMProvider(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, a.llmProviderJSON(row, true))
}

func (a *App) handlePatchLLMProvider(c *gin.Context) {
	row, ok := a.loadLLMProvider(c)
	if !ok {
		return
	}
	var req patchLLMProviderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	updates := map[string]any{}
	if req.DisplayName != nil {
		name := strings.TrimSpace(*req.DisplayName)
		if name == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "display_name inválido"})
			return
		}
		updates["display_name"] = name
	}
	if req.Protocol != nil {
		proto := normalizeLLMProtocol(*req.Protocol)
		if proto == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "protocol inválido"})
			return
		}
		updates["protocol"] = proto
	}
	if req.BaseURL != nil {
		base := strings.TrimSpace(*req.BaseURL)
		if base != "" {
			if _, err := parseLLMBaseURL(base); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
		}
		updates["base_url"] = base
	}
	if req.APIKey != nil {
		key := strings.TrimSpace(*req.APIKey)
		if key != "" {
			if len(key) > maxLLMKeyLen || strings.ContainsAny(key, "\n\r") {
				c.JSON(http.StatusBadRequest, gin.H{"error": "api_key inválida"})
				return
			}
			updates["api_key"] = key
		}
	}
	if req.Enabled != nil {
		updates["enabled"] = *req.Enabled
	}
	if req.Sort != nil {
		updates["sort"] = *req.Sort
	}
	if len(updates) > 0 {
		if err := a.Store.DB.Model(&row).Updates(updates).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
			return
		}
	}
	_ = a.Store.DB.Preload("Models", func(db *gorm.DB) *gorm.DB {
		return db.Order("sort asc, id asc")
	}).First(&row, row.ID)
	_ = a.Store.LogAudit(callerUsername(c), "llm.provider.patch", row.Slug)
	c.JSON(http.StatusOK, a.llmProviderJSON(row, true))
}

func (a *App) handleDeleteLLMProvider(c *gin.Context) {
	row, ok := a.loadLLMProvider(c)
	if !ok {
		return
	}
	if err := a.Store.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("provider_id = ?", row.ID).Delete(&store.LLMModel{}).Error; err != nil {
			return err
		}
		return tx.Delete(&row).Error
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "llm.provider.delete", row.Slug)
	c.Status(http.StatusNoContent)
}

func (a *App) handleTestLLMProvider(c *gin.Context) {
	row, ok := a.loadLLMProvider(c)
	if !ok {
		return
	}
	var req testLLMProviderRequest
	_ = c.ShouldBindJSON(&req)
	key := row.APIKey
	if req.APIKey != nil && strings.TrimSpace(*req.APIKey) != "" {
		key = strings.TrimSpace(*req.APIKey)
	}
	if key == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "configure a api_key do provider"})
		return
	}
	base := strings.TrimSpace(row.BaseURL)
	if base == "" {
		base = displayLLMBaseURL("", row.Slug)
	}
	u, err := parseLLMBaseURL(base)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	model := ""
	if req.Model != nil {
		model = strings.TrimSpace(*req.Model)
	}
	if model == "" {
		var def store.LLMModel
		if a.Store.DB.Where("provider_id = ? AND enabled = ? AND is_default = ?", row.ID, true, true).First(&def).Error == nil {
			model = def.ExternalID
		} else if a.Store.DB.Where("provider_id = ? AND enabled = ?", row.ID, true).Order("sort asc").First(&def).Error == nil {
			model = def.ExternalID
		}
	}
	if model == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nenhum model enabled"})
		return
	}
	provider := row.Slug
	if row.Protocol == store.LLMProtocolAnthropic {
		provider = "anthropic"
	} else if provider != "glm" && provider != "openai" && provider != "anthropic" && provider != "compatible" {
		provider = "compatible"
	}
	text, err := a.completeLLM(u, provider, model, key, []llmMessage{
		{Role: "user", Content: "Responda só: ok"},
	}, 8)
	if err != nil {
		writeLLMError(c, err)
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "llm.provider.test", row.Slug+" "+model)
	c.JSON(http.StatusOK, gin.H{"ok": true, "model": model, "text": firstLine(text)})
}

func (a *App) handleCreateLLMModel(c *gin.Context) {
	prov, ok := a.loadLLMProvider(c)
	if !ok {
		return
	}
	var req createLLMModelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	ext := strings.TrimSpace(req.ExternalID)
	label := strings.TrimSpace(req.Label)
	if ext == "" || utf8.RuneCountInString(ext) > 96 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "external_id inválido"})
		return
	}
	if label == "" {
		label = ext
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	isDefault := false
	if req.IsDefault != nil {
		isDefault = *req.IsDefault
	}
	sort := 100
	if req.Sort != nil {
		sort = *req.Sort
	}
	row := store.LLMModel{
		ProviderID: prov.ID, ExternalID: ext, Label: label,
		Enabled: enabled, IsDefault: isDefault, Sort: sort,
	}
	if err := a.Store.DB.Transaction(func(tx *gorm.DB) error {
		if isDefault {
			if err := tx.Model(&store.LLMModel{}).Where("provider_id = ?", prov.ID).Update("is_default", false).Error; err != nil {
				return err
			}
		}
		return tx.Create(&row).Error
	}); err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "model já existe"})
		return
	}
	c.JSON(http.StatusCreated, llmModelAdminJSON(row))
}

func (a *App) handlePatchLLMModel(c *gin.Context) {
	row, ok := a.loadLLMModel(c)
	if !ok {
		return
	}
	var req patchLLMModelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	updates := map[string]any{}
	if req.ExternalID != nil {
		ext := strings.TrimSpace(*req.ExternalID)
		if ext == "" || utf8.RuneCountInString(ext) > 96 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "external_id inválido"})
			return
		}
		updates["external_id"] = ext
	}
	if req.Label != nil {
		label := strings.TrimSpace(*req.Label)
		if label == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "label inválido"})
			return
		}
		updates["label"] = label
	}
	if req.Enabled != nil {
		updates["enabled"] = *req.Enabled
	}
	if req.Sort != nil {
		updates["sort"] = *req.Sort
	}
	if err := a.Store.DB.Transaction(func(tx *gorm.DB) error {
		if req.IsDefault != nil && *req.IsDefault {
			if err := tx.Model(&store.LLMModel{}).Where("provider_id = ?", row.ProviderID).Update("is_default", false).Error; err != nil {
				return err
			}
			updates["is_default"] = true
		} else if req.IsDefault != nil {
			updates["is_default"] = false
		}
		if len(updates) == 0 {
			return nil
		}
		return tx.Model(&row).Updates(updates).Error
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.DB.First(&row, row.ID)
	c.JSON(http.StatusOK, llmModelAdminJSON(row))
}

func (a *App) handleDeleteLLMModel(c *gin.Context) {
	row, ok := a.loadLLMModel(c)
	if !ok {
		return
	}
	if err := a.Store.DB.Delete(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (a *App) loadLLMProvider(c *gin.Context) (store.LLMProvider, bool) {
	var id uint
	if _, err := parseUintParam(c, "id", &id); err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return store.LLMProvider{}, false
	}
	var row store.LLMProvider
	if err := a.Store.DB.Preload("Models", func(db *gorm.DB) *gorm.DB {
		return db.Order("sort asc, id asc")
	}).First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "provider não encontrado"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		}
		return store.LLMProvider{}, false
	}
	return row, true
}

func (a *App) loadLLMModel(c *gin.Context) (store.LLMModel, bool) {
	var id uint
	if _, err := parseUintParam(c, "id", &id); err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return store.LLMModel{}, false
	}
	var row store.LLMModel
	if err := a.Store.DB.First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "model não encontrado"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		}
		return store.LLMModel{}, false
	}
	return row, true
}

func (a *App) llmProviderJSON(row store.LLMProvider, withModels bool) llmProviderJSON {
	out := llmProviderJSON{
		ID: row.ID, Slug: row.Slug, DisplayName: row.DisplayName, Protocol: row.Protocol,
		BaseURL: row.BaseURL, HasKey: strings.TrimSpace(row.APIKey) != "",
		Enabled: row.Enabled, Sort: row.Sort,
	}
	if withModels {
		out.Models = make([]llmModelAdmin, 0, len(row.Models))
		for _, m := range row.Models {
			out.Models = append(out.Models, llmModelAdminJSON(m))
		}
	}
	return out
}

func llmModelAdminJSON(m store.LLMModel) llmModelAdmin {
	return llmModelAdmin{
		ID: m.ID, ProviderID: m.ProviderID, ExternalID: m.ExternalID, Label: m.Label,
		Enabled: m.Enabled, IsDefault: m.IsDefault, Sort: m.Sort,
	}
}

func normalizeLLMProtocol(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case store.LLMProtocolOpenAICompat, "openai", "openai-compatible":
		return store.LLMProtocolOpenAICompat
	case store.LLMProtocolAnthropic:
		return store.LLMProtocolAnthropic
	case store.LLMProtocolGoogle, "gemini":
		return store.LLMProtocolGoogle
	}
	return ""
}

func (a *App) dbLLMModelsPayload(username string) (llmModelsJSON, bool, error) {
	if err := store.EnsureLLMCatalog(a.Store.DB); err != nil {
		return llmModelsJSON{}, false, err
	}
	var providers []store.LLMProvider
	if err := a.Store.DB.Where("enabled = ?", true).Order("sort asc, id asc").Find(&providers).Error; err != nil {
		return llmModelsJSON{}, false, err
	}
	if len(providers) == 0 {
		return llmModelsJSON{}, false, nil
	}
	catalog := make([]llmModelOption, 0)
	var defaultProv *store.LLMProvider
	var defaultModel string
	hasKey := false
	for i := range providers {
		p := &providers[i]
		var models []store.LLMModel
		_ = a.Store.DB.Where("provider_id = ? AND enabled = ?", p.ID, true).Order("sort asc, id asc").Find(&models).Error
		for _, m := range models {
			catalog = append(catalog, llmModelOption{ID: m.ExternalID, Label: fmt.Sprintf("%s · %s", p.DisplayName, m.Label)})
			if defaultProv == nil && (m.IsDefault || defaultModel == "") {
				defaultProv = p
				defaultModel = m.ExternalID
				hasKey = strings.TrimSpace(p.APIKey) != ""
			}
			if m.IsDefault && (defaultProv == nil || defaultProv.ID == p.ID) {
				defaultProv = p
				defaultModel = m.ExternalID
				hasKey = strings.TrimSpace(p.APIKey) != ""
			}
		}
		if defaultProv == nil && strings.TrimSpace(p.APIKey) != "" {
			defaultProv = p
			hasKey = true
		}
	}
	if defaultProv == nil {
		defaultProv = &providers[0]
		hasKey = strings.TrimSpace(defaultProv.APIKey) != ""
	}
	out := llmModelsJSON{
		Provider: defaultProv.Slug,
		Model:    defaultModel,
		HasKey:   hasKey,
		Catalog:  catalog,
	}
	if name, email, ok := provision.CodespaceGitIdentity(username); ok {
		out.GitName = name
		out.GitEmail = email
	}
	return out, true, nil
}
