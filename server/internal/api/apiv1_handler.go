package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rootkit-lab/xvpn/server/internal/auth"
	"github.com/rootkit-lab/xvpn/server/internal/ops"
	"github.com/rootkit-lab/xvpn/server/internal/provision"
	"github.com/rootkit-lab/xvpn/server/internal/store"
	"gorm.io/gorm"
)

// mountAPIv1 registers the stable platform surface (PLAN.md §6.0 / Fase 77).
func (a *App) mountAPIv1(r *gin.Engine) {
	v1 := r.Group("/api/v1")
	{
		v1.GET("/status", a.handleV1Status)

		// Serial console WS — auth no primeiro frame (não na query), como /api/ws.
		v1.GET("/xec2/instances/:id/console/ws", a.handleXEC2ConsoleWS)
		v1.GET("/xec2/instances/:id/vnc/ws", a.handleXEC2VNCWS)

		authed := v1.Group("")
		authed.Use(auth.RequireJWEOrAPIKey(a.Tokens, a.Store.DB), a.refreshCallerFromDB(), rateLimitAPIKey(a.apiKeyLimiter))
		{
			authed.GET("/me", a.handleV1Me)
			authed.GET("/resources/:type/:id/tags", a.handleListResourceTags)

			// XEC2 — VMs KVM lifecycle (issue #121 · discussion #1) + images/SG/keys (#122/#125).
			xec2 := authed.Group("/xec2")
			{
				xec2.GET("/plans", a.handleListXEC2Plans)
				xec2.GET("/images", a.handleListXEC2Images)
				xec2.GET("/instances", a.handleListXEC2Instances)
				xec2.POST("/instances", a.handleCreateXEC2Instance)
				xec2.GET("/instances/:id", a.handleGetXEC2Instance)
				xec2.GET("/instances/:id/metadata", a.handleGetXEC2Metadata)
				xec2.GET("/instances/:id/user-data", a.handleGetXEC2UserData)
				xec2.GET("/instances/:id/console", a.handleGetXEC2Console)
				xec2.POST("/instances/:id/replace-key", a.handleReplaceXEC2Key)
				xec2.POST("/instances/:id/windows-password", a.handleSetXEC2WindowsPassword)
				xec2.POST("/instances/:id/start", a.handleStartXEC2Instance)
				xec2.POST("/instances/:id/stop", a.handleStopXEC2Instance)
				xec2.POST("/instances/:id/reboot", a.handleRebootXEC2Instance)
				xec2.POST("/instances/:id/domains/attach", a.handleAttachXEC2Domain)
				xec2.POST("/instances/:id/domains/detach", a.handleDetachXEC2Domain)
				xec2.POST("/instances/:id/security-group", a.handleAttachXEC2SecurityGroup)
				xec2.DELETE("/instances/:id", a.handleTerminateXEC2Instance)
				xec2.GET("/security-groups", a.handleListXEC2SecurityGroups)
				xec2.POST("/security-groups", a.handleCreateXEC2SecurityGroup)
				xec2.POST("/security-groups/:id/rules", a.handleAddXEC2SecurityRule)
				xec2.GET("/key-pairs", a.handleListXEC2KeyPairs)
				xec2.POST("/key-pairs", a.handleCreateXEC2KeyPair)
			}

			// XVDI — estações de trabalho geridas (issue #175 · épico #173).
			// Gate por papel/entitlement dentro dos handlers (xvdiCaller):
			// super_admin/admin sempre; restantes precisam do entitlement xvdi.
			xvdi := authed.Group("/xvdi")
			{
				xvdi.GET("/workspaces", a.handleListXVDIWorkspaces)
				xvdi.POST("/workspaces", a.handleCreateXVDIWorkspace)
				xvdi.GET("/workspaces/:id", a.handleGetXVDIWorkspace)
				xvdi.GET("/workspaces/:id/connect", a.handleXVDIWorkspaceConnect)
				xvdi.POST("/workspaces/:id/start", a.handleStartXVDIWorkspace)
				xvdi.POST("/workspaces/:id/stop", a.handleStopXVDIWorkspace)
				xvdi.POST("/workspaces/:id/reboot", a.handleRebootXVDIWorkspace)
				xvdi.DELETE("/workspaces/:id", a.handleTerminateXVDIWorkspace)
			}

			netsRead := authed.Group("")
			netsRead.Use(requireV1NetworksRead())
			{
				netsRead.GET("/networks", a.handleV1ListNetworks)
				netsRead.GET("/networks/:id", a.handleV1GetNetwork)
			}
			netsWrite := authed.Group("")
			netsWrite.Use(requireV1NetworksWrite())
			{
				netsWrite.POST("/networks", a.handleV1CreateNetwork)
			}

			// Object store for implant artefacts (#87): JWE or ApiKey scope objects.
			objRead := authed.Group("")
			objRead.Use(requireV1ObjectsRead())
			{
				objRead.GET("/objects/:sha256", a.handleGetObject)
			}
			objWrite := authed.Group("")
			objWrite.Use(requireV1ObjectsWrite())
			{
				objWrite.POST("/objects", a.handleUploadObject)
			}
			objDel := authed.Group("")
			objDel.Use(requireV1ObjectsDelete())
			{
				objDel.DELETE("/objects/:sha256", a.handleDeleteObject)
			}

			admin := authed.Group("")
			admin.Use(auth.RequireJWEOnly(), auth.RequireRole(store.AdminRoles...))
			{
				admin.GET("/service-accounts", a.handleListServiceAccounts)
				admin.POST("/service-accounts", a.handleCreateServiceAccount)
				admin.DELETE("/service-accounts/:id", a.handleDeleteServiceAccount)
				admin.GET("/service-accounts/:id/keys", a.handleListAPIKeys)
				admin.POST("/service-accounts/:id/keys", a.handleCreateAPIKey)
				admin.POST("/service-accounts/:id/keys/:keyId/rotate", a.handleRotateAPIKey)
				admin.DELETE("/service-accounts/:id/keys/:keyId", a.handleRevokeAPIKey)
				admin.PUT("/resources/:type/:id/tags", a.handleUpsertResourceTags)
				admin.DELETE("/resources/:type/:id/tags/:key", a.handleDeleteResourceTag)
			}
		}
	}
}

type v1StatusResponse struct {
	APIVersion  int    `json:"api_version"`
	APISurface  string `json:"api_surface"`
	Maintenance bool   `json:"maintenance"`
	Message     string `json:"maintenance_message,omitempty"`
}

func (a *App) handleV1Status(c *gin.Context) {
	resp := v1StatusResponse{
		APIVersion: APIVersion,
		APISurface: "v1",
	}
	if a.Config != nil {
		if flag, err := ops.ReadMaintenance(a.Config.MaintenanceFile); err == nil && flag.Active {
			resp.Maintenance = true
			resp.Message = flag.Message
		}
	}
	c.JSON(http.StatusOK, resp)
}

type v1MeResponse struct {
	AuthKind           string   `json:"auth_kind"`
	UserID             uint     `json:"user_id,omitempty"`
	Username           string   `json:"username,omitempty"`
	Role               string   `json:"role,omitempty"`
	ServiceAccountID   string   `json:"service_account_id,omitempty"`
	ServiceAccountName string   `json:"service_account_name,omitempty"`
	Scopes             []string `json:"scopes,omitempty"`
	ClientID           *uint    `json:"client_id,omitempty"`
}

func (a *App) handleV1Me(c *gin.Context) {
	kind := auth.AuthKindFromContext(c)
	if kind == auth.AuthKindAPIKey {
		pid, _ := c.Get(auth.ContextServiceAccountPID)
		saPID, _ := pid.(string)
		scopes, _ := c.Get(auth.ContextAPIKeyScopesKey)
		sc, _ := scopes.([]string)
		var sa store.ServiceAccount
		_ = a.Store.DB.Where("public_id = ?", saPID).First(&sa).Error
		c.JSON(http.StatusOK, v1MeResponse{
			AuthKind:           kind,
			ServiceAccountID:   saPID,
			ServiceAccountName: sa.Name,
			Scopes:             sc,
			ClientID:           sa.ClientID,
		})
		return
	}
	c.JSON(http.StatusOK, v1MeResponse{
		AuthKind: kind,
		UserID:   callerUserID(c),
		Username: callerUsername(c),
		Role:     string(callerRole(c)),
	})
}

type createSARequest struct {
	Name          string `json:"name" binding:"required"`
	ClientID      *uint  `json:"client_id"`
	ForgeUsername string `json:"forge_username"` // optional: cria User RoleBot e liga ao SA (#186)
}

type saResponse struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	ClientID      *uint     `json:"client_id,omitempty"`
	ForgeUsername string    `json:"forge_username,omitempty"`
	ForgeUserID   *uint     `json:"forge_user_id,omitempty"`
	Disabled      bool      `json:"disabled"`
	CreatedAt     time.Time `json:"created_at"`
}

func (a *App) saToResp(sa store.ServiceAccount) saResponse {
	out := saResponse{
		ID:          sa.PublicID,
		Name:        sa.Name,
		ClientID:    sa.ClientID,
		ForgeUserID: sa.UserID,
		Disabled:    sa.Disabled,
		CreatedAt:   sa.CreatedAt,
	}
	if sa.UserID != nil && *sa.UserID != 0 {
		var u store.User
		if err := a.Store.DB.Select("username").First(&u, *sa.UserID).Error; err == nil {
			out.ForgeUsername = u.Username
		}
	}
	return out
}

func saToResp(sa store.ServiceAccount) saResponse {
	// Compat tests that call saToResp without App — sem lookup de username.
	return saResponse{
		ID:          sa.PublicID,
		Name:        sa.Name,
		ClientID:    sa.ClientID,
		ForgeUserID: sa.UserID,
		Disabled:    sa.Disabled,
		CreatedAt:   sa.CreatedAt,
	}
}

func (a *App) handleListServiceAccounts(c *gin.Context) {
	p := parsePage(c)
	q := a.Store.DB.Model(&store.ServiceAccount{})
	if p.Q != "" {
		q = q.Where("name LIKE ? OR public_id LIKE ?", p.like(), p.like())
	}
	switch strings.TrimSpace(strings.ToLower(c.Query("disabled"))) {
	case "true", "1":
		q = q.Where("disabled = ?", true)
	case "false", "0":
		q = q.Where("disabled = ?", false)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro listando service accounts"})
		return
	}
	var list []store.ServiceAccount
	if err := p.apply(q.Order("id desc")).Find(&list).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro listando service accounts"})
		return
	}
	out := make([]saResponse, 0, len(list))
	for _, sa := range list {
		out = append(out, a.saToResp(sa))
	}
	writePage(c, out, total, p)
}

func (a *App) handleCreateServiceAccount(c *gin.Context) {
	var req createSARequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nome obrigatório"})
		return
	}
	if err := store.AssertServiceAccountQuota(a.Store.DB, callerRole(c), req.ClientID); err != nil {
		if errors.Is(err, store.ErrQuotaExceeded) {
			c.JSON(http.StatusForbidden, store.QuotaExceededJSON(store.EntitlementServiceAccounts))
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro verificando quota"})
		return
	}
	forgeUser := strings.TrimSpace(strings.ToLower(req.ForgeUsername))
	if forgeUser != "" {
		if !provision.ValidUsername(forgeUser) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "forge_username inválido (3-32 chars, minúsculas/dígitos/_/-)"})
			return
		}
		if forgeUser == "xbot" || forgeUser == "root" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "forge_username reservado"})
			return
		}
		var exists int64
		if err := a.Store.DB.Model(&store.User{}).Where("username = ?", forgeUser).Count(&exists).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro verificando username"})
			return
		}
		if exists > 0 {
			c.JSON(http.StatusConflict, gin.H{"error": "forge_username já existe"})
			return
		}
	}
	sa, err := store.CreateServiceAccount(a.Store.DB, req.Name, callerUserID(c), req.ClientID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if forgeUser != "" {
		randSecret, rerr := store.GenerateAPIKeySecret()
		if rerr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro gerando credencial do bot"})
			return
		}
		hash, herr := auth.HashPassword(randSecret)
		if herr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro hasheando credencial do bot"})
			return
		}
		bot := store.User{
			Username:     forgeUser,
			PasswordHash: hash,
			Role:         store.RoleBot,
		}
		if err := a.Store.DB.Create(&bot).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro criando utilizador forge"})
			return
		}
		uid := bot.ID
		if err := a.Store.DB.Model(sa).Update("user_id", uid).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro ligando service account ao bot"})
			return
		}
		sa.UserID = &uid
		_ = a.logV1Audit(c, "service_account.forge_user", "id="+sa.PublicID+" user="+forgeUser, sa.ClientID)
	}
	_ = a.logV1Audit(c, "service_account.create", "id="+sa.PublicID+" name="+sa.Name, sa.ClientID)
	c.JSON(http.StatusCreated, a.saToResp(*sa))
}

func (a *App) handleDeleteServiceAccount(c *gin.Context) {
	sa, err := a.findSA(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "service account não encontrada"})
		return
	}
	if err := a.Store.DB.Model(&store.ApiKey{}).Where("service_account_id = ?", sa.ID).Update("disabled", true).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro revogando keys"})
		return
	}
	if err := a.Store.DB.Model(sa).Update("disabled", true).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro desativando service account"})
		return
	}
	_ = a.logV1Audit(c, "service_account.disable", "id="+sa.PublicID, sa.ClientID)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

type createKeyRequest struct {
	Scopes    []string   `json:"scopes"`
	ExpiresAt *time.Time `json:"expires_at"`
}

type rotateKeyRequest struct {
	ExpiresAt *time.Time `json:"expires_at"`
}

type keyCreatedResponse struct {
	ID        string     `json:"id"`
	Prefix    string     `json:"prefix"`
	Scopes    []string   `json:"scopes"`
	Secret    string     `json:"secret"` // once
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

type keyListItem struct {
	ID         string     `json:"id"`
	Prefix     string     `json:"prefix"`
	Scopes     []string   `json:"scopes"`
	Disabled   bool       `json:"disabled"`
	ExpiresAt  *time.Time `json:"expires_at,omitempty"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

type rotateKeyResponse struct {
	ID           string     `json:"id"`
	Prefix       string     `json:"prefix"`
	Scopes       []string   `json:"scopes"`
	Secret       string     `json:"secret"` // once
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	RevokedKeyID string     `json:"revoked_key_id"`
}

func (a *App) handleListAPIKeys(c *gin.Context) {
	sa, err := a.findSA(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "service account não encontrada"})
		return
	}
	var keys []store.ApiKey
	if err := a.Store.DB.Where("service_account_id = ?", sa.ID).Order("created_at desc").Find(&keys).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro listando api keys"})
		return
	}
	out := make([]keyListItem, 0, len(keys))
	for _, k := range keys {
		out = append(out, keyListItem{
			ID:         k.PublicID,
			Prefix:     k.Prefix,
			Scopes:     k.Scopes,
			Disabled:   k.Disabled,
			ExpiresAt:  k.ExpiresAt,
			LastUsedAt: k.LastUsedAt,
			CreatedAt:  k.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": out})
}

func (a *App) handleCreateAPIKey(c *gin.Context) {
	sa, err := a.findSA(c.Param("id"))
	if err != nil || sa.Disabled {
		c.JSON(http.StatusNotFound, gin.H{"error": "service account não encontrada"})
		return
	}
	var req createKeyRequest
	_ = c.ShouldBindJSON(&req)
	key, secret, err := store.CreateAPIKeyForSA(a.Store.DB, sa.ID, req.Scopes, req.ExpiresAt)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro criando api key"})
		return
	}
	_ = a.logV1Audit(c, "api_key.create", "id="+key.PublicID+" sa="+sa.PublicID+" prefix="+key.Prefix, sa.ClientID)
	c.JSON(http.StatusCreated, keyCreatedResponse{
		ID:        key.PublicID,
		Prefix:    key.Prefix,
		Scopes:    key.Scopes,
		Secret:    secret,
		ExpiresAt: key.ExpiresAt,
	})
}

func (a *App) handleRotateAPIKey(c *gin.Context) {
	sa, err := a.findSA(c.Param("id"))
	if err != nil || sa.Disabled {
		c.JSON(http.StatusNotFound, gin.H{"error": "service account não encontrada"})
		return
	}
	keyID := strings.TrimSpace(c.Param("keyId"))
	var old store.ApiKey
	if err := a.Store.DB.Where("public_id = ? AND service_account_id = ?", keyID, sa.ID).First(&old).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "api key não encontrada"})
		return
	}
	if old.Disabled {
		c.JSON(http.StatusConflict, gin.H{"error": "api key já revogada"})
		return
	}
	var req rotateKeyRequest
	_ = c.ShouldBindJSON(&req)
	expires := req.ExpiresAt
	if expires == nil {
		expires = old.ExpiresAt
	}
	newKey, secret, err := store.CreateAPIKeyForSA(a.Store.DB, sa.ID, old.Scopes, expires)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro criando api key"})
		return
	}
	if err := a.Store.DB.Model(&old).Update("disabled", true).Error; err != nil {
		// Best-effort: new key exists; still mark rotate incomplete for ops.
		_ = a.Store.DB.Model(newKey).Update("disabled", true).Error
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro revogando api key antiga"})
		return
	}
	_ = a.logV1Audit(c, "api_key.rotate",
		"id="+newKey.PublicID+" revoked="+old.PublicID+" sa="+sa.PublicID+" prefix="+newKey.Prefix, sa.ClientID)
	c.JSON(http.StatusCreated, rotateKeyResponse{
		ID:           newKey.PublicID,
		Prefix:       newKey.Prefix,
		Scopes:       newKey.Scopes,
		Secret:       secret,
		ExpiresAt:    newKey.ExpiresAt,
		RevokedKeyID: old.PublicID,
	})
}

func (a *App) handleRevokeAPIKey(c *gin.Context) {
	sa, err := a.findSA(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "service account não encontrada"})
		return
	}
	keyID := strings.TrimSpace(c.Param("keyId"))
	var key store.ApiKey
	if err := a.Store.DB.Where("public_id = ? AND service_account_id = ?", keyID, sa.ID).First(&key).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "api key não encontrada"})
		return
	}
	if err := a.Store.DB.Model(&key).Update("disabled", true).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro revogando api key"})
		return
	}
	_ = a.logV1Audit(c, "api_key.revoke", "id="+key.PublicID+" sa="+sa.PublicID, sa.ClientID)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (a *App) findSA(idOrPublic string) (*store.ServiceAccount, error) {
	idOrPublic = strings.TrimSpace(idOrPublic)
	if idOrPublic == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var sa store.ServiceAccount
	if err := a.Store.DB.Where("public_id = ?", idOrPublic).First(&sa).Error; err != nil {
		return nil, err
	}
	return &sa, nil
}

type upsertTagsRequest struct {
	Tags map[string]string `json:"tags" binding:"required"`
}

func (a *App) handleListResourceTags(c *gin.Context) {
	tags, err := store.ListResourceTags(a.Store.DB, c.Param("type"), c.Param("id"))
	if err != nil {
		writeResourceTagError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"tags": tags})
}

func (a *App) handleUpsertResourceTags(c *gin.Context) {
	var req upsertTagsRequest
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Tags) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "tags obrigatórias"})
		return
	}
	tags, err := store.UpsertResourceTags(a.Store.DB, c.Param("type"), c.Param("id"), req.Tags)
	if err != nil {
		writeResourceTagError(c, err)
		return
	}
	_ = a.logV1Audit(c, "resource_tag.upsert",
		"type="+c.Param("type")+" id="+c.Param("id"), a.clientIDForResource(c.Param("type"), c.Param("id")))
	c.JSON(http.StatusOK, gin.H{"tags": tags})
}

func (a *App) handleDeleteResourceTag(c *gin.Context) {
	err := store.DeleteResourceTag(a.Store.DB, c.Param("type"), c.Param("id"), c.Param("key"))
	if err != nil {
		writeResourceTagError(c, err)
		return
	}
	_ = a.logV1Audit(c, "resource_tag.delete",
		"type="+c.Param("type")+" id="+c.Param("id")+" key="+c.Param("key"),
		a.clientIDForResource(c.Param("type"), c.Param("id")))
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func writeResourceTagError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, store.ErrResourceNotFound), errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "recurso ou tag não encontrado"})
	case errors.Is(err, store.ErrUnsupportedResourceType):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	}
}

// logV1Audit writes audit with auth_kind + actor_id + optional tenant.
func (a *App) logV1Audit(c *gin.Context, action, detail string, clientID *uint) error {
	kind := auth.AuthKindFromContext(c)
	if kind == "" {
		kind = auth.AuthKindJWE
	}
	entry := store.AuditEntry{
		Actor:    callerUsername(c),
		Action:   action,
		Detail:   detail,
		ClientID: clientID,
		AuthKind: kind,
	}
	if kind == auth.AuthKindAPIKey {
		if v, ok := c.Get(auth.ContextServiceAccountPID); ok {
			if pid, ok := v.(string); ok && pid != "" {
				entry.Actor = pid
				entry.ActorID = pid
			}
		}
	} else if uid := callerUserID(c); uid != 0 {
		entry.ActorID = strconv.FormatUint(uint64(uid), 10)
	}
	return a.Store.LogAuditEntry(entry)
}

func (a *App) clientIDForResource(resourceType, publicID string) *uint {
	if store.NormalizeResourceType(resourceType) != store.PrefixServiceAccount {
		return nil
	}
	sa, err := a.findSA(publicID)
	if err != nil {
		return nil
	}
	return sa.ClientID
}
