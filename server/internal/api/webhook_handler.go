package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"github.com/rootkit-lab/xvpn/server/internal/store"
	"github.com/rootkit-lab/xvpn/server/internal/webhook"
)

type webhookJSON struct {
	ID        uint      `json:"id"`
	URL       string    `json:"url"`
	Events    []string  `json:"events"`
	Active    bool      `json:"active"`
	HasSecret bool      `json:"has_secret"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type webhookDeliveryJSON struct {
	ID              uint      `json:"id"`
	DeliveryID      string    `json:"delivery_id"`
	Event           string    `json:"event"`
	StatusCode      int       `json:"status_code"`
	Success         bool      `json:"success"`
	RequestSnippet  string    `json:"request_snippet,omitempty"`
	ResponseSnippet string    `json:"response_snippet,omitempty"`
	Error           string    `json:"error,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

type createWebhookRequest struct {
	URL    string   `json:"url"`
	Secret string   `json:"secret"`
	Events []string `json:"events"`
	Active *bool    `json:"active"`
}

type patchWebhookRequest struct {
	URL    *string  `json:"url"`
	Secret *string  `json:"secret"`
	Events []string `json:"events"`
	Active *bool    `json:"active"`
}

func (a *App) webhookToJSON(h store.ProjectWebhook) webhookJSON {
	events := h.Events
	if events == nil {
		events = []string{}
	}
	return webhookJSON{
		ID:        h.ID,
		URL:       h.URL,
		Events:    events,
		Active:    h.Active,
		HasSecret: strings.TrimSpace(h.Secret) != "",
		CreatedAt: h.CreatedAt,
		UpdatedAt: h.UpdatedAt,
	}
}

func (a *App) requireWebhookMaintainer(c *gin.Context) (store.Project, store.User, bool) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return proj, user, false
	}
	if !a.canMaintainerWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return proj, user, false
	}
	return proj, user, true
}

func (a *App) loadProjectWebhook(c *gin.Context, proj store.Project) (store.ProjectWebhook, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return store.ProjectWebhook{}, false
	}
	var h store.ProjectWebhook
	if err := a.Store.DB.Where("id = ? AND project_id = ?", id, proj.ID).First(&h).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "webhook não encontrado"})
		return store.ProjectWebhook{}, false
	}
	return h, true
}

func (a *App) handleListProjectWebhooks(c *gin.Context) {
	proj, _, ok := a.requireWebhookMaintainer(c)
	if !ok {
		return
	}
	var rows []store.ProjectWebhook
	if err := a.Store.DB.Where("project_id = ?", proj.ID).Order("id asc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao listar webhooks"})
		return
	}
	out := make([]webhookJSON, 0, len(rows))
	for _, h := range rows {
		out = append(out, a.webhookToJSON(h))
	}
	c.JSON(http.StatusOK, gin.H{"items": out})
}

func (a *App) handleCreateProjectWebhook(c *gin.Context) {
	proj, _, ok := a.requireWebhookMaintainer(c)
	if !ok {
		return
	}
	var req createWebhookRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payload inválido"})
		return
	}
	var n int64
	_ = a.Store.DB.Model(&store.ProjectWebhook{}).Where("project_id = ?", proj.ID).Count(&n).Error
	if n >= store.MaxProjectWebhooks {
		c.JSON(http.StatusBadRequest, gin.H{"error": "limite de webhooks atingido"})
		return
	}
	if err := store.ValidateWebhookURL(req.URL); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	events, err := store.NormalizeWebhookEvents(req.Events)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	secret := req.Secret
	if len(secret) > store.MaxWebhookSecretBytes || utf8.RuneCountInString(secret) > store.MaxWebhookSecretBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "secret longo demais"})
		return
	}
	active := true
	if req.Active != nil {
		active = *req.Active
	}
	h := store.ProjectWebhook{
		ProjectID: proj.ID,
		URL:       strings.TrimSpace(req.URL),
		Secret:    secret,
		Events:    events,
		Active:    active,
	}
	if err := a.Store.DB.Create(&h).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao criar webhook"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.webhook.create", a.projectRepo(proj))
	c.JSON(http.StatusCreated, a.webhookToJSON(h))
}

func (a *App) handlePatchProjectWebhook(c *gin.Context) {
	proj, _, ok := a.requireWebhookMaintainer(c)
	if !ok {
		return
	}
	h, ok := a.loadProjectWebhook(c, proj)
	if !ok {
		return
	}
	var req patchWebhookRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payload inválido"})
		return
	}
	changed := false
	if req.URL != nil {
		if err := store.ValidateWebhookURL(*req.URL); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		h.URL = strings.TrimSpace(*req.URL)
		changed = true
	}
	if req.Secret != nil {
		sec := *req.Secret
		if strings.TrimSpace(sec) != "" {
			if len(sec) > store.MaxWebhookSecretBytes {
				c.JSON(http.StatusBadRequest, gin.H{"error": "secret longo demais"})
				return
			}
			h.Secret = sec
			changed = true
		}
		// vazio = manter secret existente (como ProjectEnv)
	}
	if req.Events != nil {
		events, err := store.NormalizeWebhookEvents(req.Events)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		h.Events = events
		changed = true
	}
	if req.Active != nil {
		h.Active = *req.Active
		changed = true
	}
	if !changed {
		c.JSON(http.StatusOK, a.webhookToJSON(h))
		return
	}
	if err := a.Store.DB.Save(&h).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao atualizar webhook"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.webhook.update", a.projectRepo(proj))
	c.JSON(http.StatusOK, a.webhookToJSON(h))
}

func (a *App) handleDeleteProjectWebhook(c *gin.Context) {
	proj, _, ok := a.requireWebhookMaintainer(c)
	if !ok {
		return
	}
	h, ok := a.loadProjectWebhook(c, proj)
	if !ok {
		return
	}
	_ = a.Store.DB.Where("webhook_id = ?", h.ID).Delete(&store.WebhookDelivery{}).Error
	if err := a.Store.DB.Delete(&h).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao remover webhook"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.webhook.delete", a.projectRepo(proj))
	c.Status(http.StatusNoContent)
}

func (a *App) handleListWebhookDeliveries(c *gin.Context) {
	proj, _, ok := a.requireWebhookMaintainer(c)
	if !ok {
		return
	}
	h, ok := a.loadProjectWebhook(c, proj)
	if !ok {
		return
	}
	var rows []store.WebhookDelivery
	if err := a.Store.DB.Where("webhook_id = ?", h.ID).
		Order("id desc").
		Limit(store.MaxWebhookDeliveriesKept).
		Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao listar entregas"})
		return
	}
	out := make([]webhookDeliveryJSON, 0, len(rows))
	for _, d := range rows {
		out = append(out, webhookDeliveryJSON{
			ID:              d.ID,
			DeliveryID:      d.DeliveryID,
			Event:           d.Event,
			StatusCode:      d.StatusCode,
			Success:         d.Success,
			RequestSnippet:  d.RequestSnippet,
			ResponseSnippet: d.ResponseSnippet,
			Error:           d.Error,
			CreatedAt:       d.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": out})
}

// dispatchWebhooks dispara hooks do projeto em background (no-op se não houver).
func (a *App) dispatchWebhooks(proj store.Project, event string, extra webhook.Payload) {
	if a == nil || a.Store == nil || a.Store.DB == nil {
		return
	}
	webhook.Dispatch(a.Store.DB, proj, event, extra)
}
