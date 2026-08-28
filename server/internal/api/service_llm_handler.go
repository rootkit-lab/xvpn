package api

import (
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"github.com/rootkit-lab/xvpn/server/internal/auth"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// Endpoint service-LLM: libera o catálogo LLM do xadmin (GLM e demais
// providers admin-managed) para containers da intranet que não passam
// pelo host-gate do codespace (ex.: xcontainer intel-feed). A key do
// provider fica só no VPS — o container só recebe o texto classificado.
//
//	GET  /api/services/llm/models  — catálogo + default + has_key
//	POST /api/services/llm/chat    — completion reusando completeLLMChat
//
// Auth: host corp (intranet) + service token (Bearer), validado por hash
// contra CodespaceSettings.ServiceTokenHash. O token é rotacionado pelo
// admin em POST /admin/config/xcodespaces/service-token (plaintext uma
// só vez, padrão runner token).

const (
	serviceLLMMaxMessages     = 40
	serviceLLMMaxContextBytes = 16 << 10
	serviceLLMMaxTokens       = 2048
)

type serviceLLMMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type serviceLLMChatRequest struct {
	Messages  []serviceLLMMessage `json:"messages"`
	Model     string              `json:"model"`
	MaxTokens int                 `json:"max_tokens"`
	System    string              `json:"system"`
}

type serviceLLMModelsJSON struct {
	Provider string           `json:"provider"`
	Model    string           `json:"model"`
	HasKey   bool             `json:"has_key"`
	Catalog  []llmModelOption `json:"catalog"`
}

// requireServiceLLMHost restringe o endpoint à intranet corp (DNS só
// resolve no wg0) e aos hosts de runtime do codespace — defense in
// depth por cima do service token.
func (a *App) requireServiceLLMHost() gin.HandlerFunc {
	return func(c *gin.Context) {
		if serviceLLMHostOK(c.Request.Host) {
			c.Next()
			return
		}
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "endpoint de serviço só na intranet"})
	}
}

func serviceLLMHostOK(host string) bool {
	h, _, err := net.SplitHostPort(host)
	if err != nil {
		h = host
	}
	h = strings.ToLower(h)
	if codespaceRuntimeHost(h) != "" {
		return true
	}
	switch h {
	case "xadmin.corp.ihuull.com", "xadmin.corp.localhost",
		"xcodespaces.corp.ihuull.com", "xcodespaces.corp.localhost":
		return true
	}
	return false
}

// requireServiceLLMToken valida o Bearer contra o hash do service token.
func (a *App) requireServiceLLMToken() gin.HandlerFunc {
	return func(c *gin.Context) {
		token := serviceLLMBearerToken(c)
		if token == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "service token ausente"})
			return
		}
		row, err := a.loadOrInitCodespaceSettings()
		if err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
			return
		}
		if strings.TrimSpace(row.ServiceTokenHash) == "" {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"error": "service token não configurado"})
			return
		}
		ok, err := auth.VerifyPassword(row.ServiceTokenHash, token)
		if err != nil || !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "service token inválido"})
			return
		}
		c.Next()
	}
}

func serviceLLMBearerToken(c *gin.Context) string {
	raw := strings.TrimSpace(c.GetHeader("Authorization"))
	if strings.HasPrefix(strings.ToLower(raw), "bearer ") {
		return strings.TrimSpace(raw[7:])
	}
	if _, pass, ok := c.Request.BasicAuth(); ok {
		return strings.TrimSpace(pass)
	}
	return ""
}

func (a *App) handleServiceLLMModels(c *gin.Context) {
	payload, ok, err := a.dbLLMModelsPayload("")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if !ok {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "nenhum provider LLM habilitado"})
		return
	}
	c.JSON(http.StatusOK, serviceLLMModelsJSON{
		Provider: payload.Provider,
		Model:    payload.Model,
		HasKey:   payload.HasKey,
		Catalog:  payload.Catalog,
	})
}

func (a *App) handleServiceLLMChat(c *gin.Context) {
	var req serviceLLMChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payload inválido"})
		return
	}
	msgs, err := sanitizeServiceLLMMessages(req.Messages, req.System)
	if err != nil {
		writeLLMError(c, err)
		return
	}
	maxTokens := serviceLLMMaxTokens
	if req.MaxTokens > 0 && req.MaxTokens < serviceLLMMaxTokens {
		maxTokens = req.MaxTokens
	}

	base, provider, model, key, rerr := a.resolveServiceLLM(strings.TrimSpace(req.Model))
	if rerr != nil {
		writeLLMError(c, rerr)
		return
	}
	res, err := a.completeLLMChat(base, provider, model, key, msgs, nil, maxTokens)
	if err != nil {
		writeLLMError(c, err)
		return
	}
	if strings.TrimSpace(res.Text) == "" {
		c.JSON(http.StatusBadGateway, gin.H{"error": "resposta vazia do provedor"})
		return
	}
	_ = a.Store.LogAudit("service", "services.llm.chat", provider+" "+model)
	c.JSON(http.StatusOK, gin.H{"text": res.Text, "model": model, "provider": provider})
}

// resolveServiceLLM carrega provider/model/key do catálogo DB
// (LLMProvider/LLMModel), a mesma fonte que o painel. Sem key → 503.
// model override precisa ser um model habilitado de um provider com key.
func (a *App) resolveServiceLLM(modelOverride string) (*url.URL, string, string, string, error) {
	if err := store.EnsureLLMCatalog(a.Store.DB); err != nil {
		return nil, "", "", "", errLLM("falha ao inicializar catálogo LLM", http.StatusInternalServerError)
	}
	var providers []store.LLMProvider
	if err := a.Store.DB.Where("enabled = ?", true).Order("sort asc, id asc").Find(&providers).Error; err != nil {
		return nil, "", "", "", errLLM("erro interno", http.StatusInternalServerError)
	}
	if len(providers) == 0 {
		return nil, "", "", "", errLLM("nenhum provider LLM habilitado", http.StatusServiceUnavailable)
	}

	override := strings.TrimSpace(modelOverride)
	var def *store.LLMProvider
	var defModel string
	for i := range providers {
		p := &providers[i]
		var models []store.LLMModel
		_ = a.Store.DB.Where("provider_id = ? AND enabled = ?", p.ID, true).Order("sort asc, id asc").Find(&models).Error
		for _, m := range models {
			hasKey := strings.TrimSpace(p.APIKey) != ""
			if hasKey && (def == nil || m.IsDefault) {
				def = p
				defModel = m.ExternalID
			}
			if m.IsDefault && hasKey {
				def = p
				defModel = m.ExternalID
			}
			if override != "" && m.ExternalID == override && hasKey {
				return parseServiceLLMBase(p), providerSlug(p), m.ExternalID, p.APIKey, nil
			}
		}
	}
	if override != "" {
		return nil, "", "", "", errLLM("model não está no catálogo habilitado", http.StatusBadRequest)
	}
	if def == nil || strings.TrimSpace(def.APIKey) == "" {
		return nil, "", "", "", errLLM("configure a api_key do provider em xadmin → Models", http.StatusServiceUnavailable)
	}
	if defModel == "" {
		return nil, "", "", "", errLLM("nenhum model habilitado no provider default", http.StatusServiceUnavailable)
	}
	return parseServiceLLMBase(def), providerSlug(def), defModel, def.APIKey, nil
}

func providerSlug(p *store.LLMProvider) string {
	if p.Protocol == store.LLMProtocolAnthropic {
		return "anthropic"
	}
	switch p.Slug {
	case "glm", "openai", "anthropic", "compatible":
		return p.Slug
	default:
		return "compatible"
	}
}

func parseServiceLLMBase(p *store.LLMProvider) *url.URL {
	base := strings.TrimSpace(p.BaseURL)
	if base == "" {
		base = displayLLMBaseURL("", p.Slug)
	}
	u, err := parseLLMBaseURL(base)
	if err != nil {
		return nil
	}
	return u
}

func sanitizeServiceLLMMessages(in []serviceLLMMessage, system string) ([]llmMessage, error) {
	if len(in) == 0 || len(in) > serviceLLMMaxMessages {
		return nil, errLLM("informe de 1 a "+strconv.Itoa(serviceLLMMaxMessages)+" mensagens", http.StatusBadRequest)
	}
	out := make([]llmMessage, 0, len(in)+1)
	if sys := strings.TrimSpace(system); sys != "" {
		if len(sys) > serviceLLMMaxContextBytes {
			sys = sys[:serviceLLMMaxContextBytes]
		}
		out = append(out, llmMessage{Role: "system", Content: sys})
	}
	for _, m := range in {
		role := strings.ToLower(strings.TrimSpace(m.Role))
		switch role {
		case "user", "assistant":
		case "system":
			continue
		default:
			role = "user"
		}
		content := strings.TrimSpace(m.Content)
		if content == "" {
			continue
		}
		if utf8.RuneCountInString(content) > serviceLLMMaxContextBytes {
			content = string([]rune(content)[:serviceLLMMaxContextBytes])
		}
		out = append(out, llmMessage{Role: role, Content: content})
	}
	if len(out) == 0 || (len(out) == 1 && out[0].Role == "system") {
		return nil, errLLM("mensagem vazia", http.StatusBadRequest)
	}
	return out, nil
}

// handleIssueServiceToken rotaciona o service token do endpoint
// /api/services/llm/*. O plaintext é devolvido uma só vez; só o hash
// bcrypt fica em CodespaceSettings.ServiceTokenHash.
func (a *App) handleIssueServiceToken(c *gin.Context) {
	plain, err := auth.GenerateRandomPassword()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	hash, err := auth.HashPassword(plain)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	row, err := a.loadOrInitCodespaceSettings()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	row.ServiceTokenHash = hash
	if err := a.Store.DB.Save(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "xcodespaces.service-token", "rotate")
	c.JSON(http.StatusOK, gin.H{
		"service_token": plain,
		"chat_url":      "https://xadmin.corp.ihuull.com/api/services/llm/chat",
		"models_url":    "https://xadmin.corp.ihuull.com/api/services/llm/models",
	})
}
