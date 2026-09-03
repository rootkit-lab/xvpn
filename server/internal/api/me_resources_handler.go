package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/auth"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// portalClientContext is the commercial account for /api/me/* portal routes.
type portalClientContext struct {
	User   store.User
	Client store.Client
	Plan   *store.Plan
}

func (a *App) loadPortalClient(c *gin.Context) (*portalClientContext, bool) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "não autenticado"})
		return nil, false
	}
	client, membership, err := store.EnsureLegacyMembership(a.Store.DB, user.ID)
	if err != nil {
		if errors.Is(err, store.ErrNoClientMembership) {
			c.JSON(http.StatusNotFound, gin.H{"error": "sem conta de cliente"})
			return nil, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return nil, false
	}
	_ = membership
	ctx := &portalClientContext{User: user, Client: *client}
	sub, err := store.ActiveSubscription(a.Store.DB, client.ID)
	if err == nil {
		ctx.Plan = &sub.Plan
	}
	return ctx, true
}

func (a *App) requirePortalEntitlement(c *gin.Context, ctx *portalClientContext, product store.EntitlementProduct) (limit int, ok bool) {
	lim, entitled := store.EffectiveLimit(ctx.User.Role, ctx.Plan, product)
	if !entitled {
		c.JSON(http.StatusForbidden, gin.H{
			"error":   "fora do plano",
			"product": product,
			"upgrade": true,
		})
		return 0, false
	}
	return lim, true
}

func (a *App) assertPortalClientOwnsService(c *gin.Context, ctx *portalClientContext, row store.ServiceInstance) bool {
	if row.ClientID == nil || *row.ClientID != ctx.Client.ID {
		c.JSON(http.StatusNotFound, gin.H{"error": "serviço não encontrado"})
		return false
	}
	return true
}

func (a *App) assertPortalClientOwnsXContainer(c *gin.Context, ctx *portalClientContext, row store.XContainer) bool {
	if row.ClientID == nil || *row.ClientID != ctx.Client.ID {
		c.JSON(http.StatusNotFound, gin.H{"error": "container não encontrado"})
		return false
	}
	return true
}

// GET /api/me/services
func (a *App) handleMeListServices(c *gin.Context) {
	ctx, ok := a.loadPortalClient(c)
	if !ok {
		return
	}
	var rows []store.ServiceInstance
	if err := a.Store.DB.Where("client_id = ?", ctx.Client.ID).Order("id DESC").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]serviceJSON, 0, len(rows))
	for _, row := range rows {
		items = append(items, a.serviceJSON(row, ""))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GET /api/me/services/:slug
func (a *App) handleMeGetService(c *gin.Context) {
	ctx, ok := a.loadPortalClient(c)
	if !ok {
		return
	}
	slug := strings.ToLower(strings.TrimSpace(c.Param("slug")))
	var row store.ServiceInstance
	if err := a.Store.DB.Where("slug = ?", slug).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "serviço não encontrado"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if !a.assertPortalClientOwnsService(c, ctx, row) {
		return
	}
	c.JSON(http.StatusOK, a.serviceJSON(row, ""))
}

// POST /api/me/services — portal create (own client only).
func (a *App) handleMeCreateService(c *gin.Context) {
	ctx, ok := a.loadPortalClient(c)
	if !ok {
		return
	}
	var req createServiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	kind := store.ServiceKind(strings.ToLower(strings.TrimSpace(req.Kind)))
	if !kind.Valid() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "kind deve ser mongo, redis, postgres, rabbitmq ou lb"})
		return
	}
	entProduct, okKind := store.EntitlementForServiceKind(kind)
	if !okKind {
		c.JSON(http.StatusBadRequest, gin.H{"error": "kind inválido"})
		return
	}
	lim, okEnt := a.requirePortalEntitlement(c, ctx, entProduct)
	if !okEnt {
		return
	}
	if lim != store.UnlimitedEntitlement {
		if lim <= 0 {
			c.JSON(http.StatusForbidden, gin.H{"error": "fora do plano", "product": entProduct, "upgrade": true})
			return
		}
		var used int64
		if err := a.Store.DB.Model(&store.ServiceInstance{}).
			Where("client_id = ? AND kind = ?", ctx.Client.ID, kind).Count(&used).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
			return
		}
		if used >= int64(lim) {
			c.JSON(http.StatusConflict, gin.H{"error": "teto do plano atingido", "used": used, "limit": lim})
			return
		}
	}

	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if !store.ValidServiceSlug(slug) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slug inválido (2–20, [a-z0-9-])"})
		return
	}
	host := store.ServiceHostLocal
	bind := store.ServiceBindWG0
	port := req.Port
	if port == 0 {
		port = kind.DefaultPort()
	}
	if kind == store.ServiceKindMongo && port == 27017 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "mongo gerenciado não usa 27017 (control-plane intocável)"})
		return
	}
	if reason, reserved := reservedServicePort(port); reserved {
		c.JSON(http.StatusBadRequest, gin.H{"error": "porta " + strconv.Itoa(int(port)) + " reservada (" + reason + ")"})
		return
	}
	cid := ctx.Client.ID
	row := store.ServiceInstance{
		Slug: slug, Kind: kind, ClientID: &cid, Host: host, Bind: bind, Port: port,
		Status: store.SvcPending, Backends: req.Backends,
	}
	if kind == store.ServiceKindLB && len(req.Backends) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "lb exige backends"})
		return
	}
	if err := a.assertPortFree(row); err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	plain, err := auth.GenerateRandomPassword()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	row.AuthSecret = plain
	if err := a.Store.DB.Create(&row).Error; err != nil {
		if isUniqueErr(err) {
			c.JSON(http.StatusConflict, gin.H{"error": "já existe um serviço com esse slug"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.upsertServiceDNS(c.Request.Context(), row)
	a.applyLocalService(c.Request.Context(), &row, "apply")
	_ = a.Store.LogAudit(callerUsername(c), "me.svc.create", row.Slug)
	c.JSON(http.StatusCreated, a.serviceJSON(row, plain))
}

// DELETE /api/me/services/:slug
func (a *App) handleMeDeleteService(c *gin.Context) {
	ctx, ok := a.loadPortalClient(c)
	if !ok {
		return
	}
	slug := strings.ToLower(strings.TrimSpace(c.Param("slug")))
	var row store.ServiceInstance
	if err := a.Store.DB.Where("slug = ?", slug).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "serviço não encontrado"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if !a.assertPortalClientOwnsService(c, ctx, row) {
		return
	}
	a.applyLocalService(c.Request.Context(), &row, "stop")
	_ = a.removeServiceDNS(c.Request.Context(), row)
	_ = a.Store.DB.Where("service_id = ?", row.ID).Delete(&store.ServiceMongoUser{}).Error
	_ = a.Store.DB.Where("service_id = ?", row.ID).Delete(&store.ServiceMongoDatabase{}).Error
	if err := a.Store.DB.Delete(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "me.svc.delete", row.Slug)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// GET /api/me/services/:slug/mongo/metrics
func (a *App) handleMeGetMongoMetrics(c *gin.Context) {
	row, ok := a.loadMeMongoService(c)
	if !ok {
		return
	}
	a.writeMongoMetrics(c, row)
}

func (a *App) loadMeMongoService(c *gin.Context) (store.ServiceInstance, bool) {
	ctx, ok := a.loadPortalClient(c)
	if !ok {
		return store.ServiceInstance{}, false
	}
	slug := strings.ToLower(strings.TrimSpace(c.Param("slug")))
	var row store.ServiceInstance
	if err := a.Store.DB.Where("slug = ?", slug).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "serviço não encontrado"})
			return store.ServiceInstance{}, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return store.ServiceInstance{}, false
	}
	if !a.assertPortalClientOwnsService(c, ctx, row) {
		return store.ServiceInstance{}, false
	}
	if row.Kind != store.ServiceKindMongo {
		c.JSON(http.StatusBadRequest, gin.H{"error": "só disponível para kind=mongo"})
		return store.ServiceInstance{}, false
	}
	return row, true
}

func (a *App) handleMeListMongoDatabases(c *gin.Context) {
	row, ok := a.loadMeMongoService(c)
	if !ok {
		return
	}
	a.writeMongoDatabasesList(c, row)
}

func (a *App) handleMeListMongoCollections(c *gin.Context) {
	row, ok := a.loadMeMongoService(c)
	if !ok {
		return
	}
	a.writeMongoCollections(c, row, c.Param("db"))
}

func (a *App) handleMeFindMongoDocs(c *gin.Context) {
	row, ok := a.loadMeMongoService(c)
	if !ok {
		return
	}
	var req mongoFindRequest
	_ = c.ShouldBindJSON(&req)
	a.writeMongoFind(c, row, c.Param("db"), c.Param("coll"), req)
}

func (a *App) handleMeCountMongoDocs(c *gin.Context) {
	row, ok := a.loadMeMongoService(c)
	if !ok {
		return
	}
	var req mongoFindRequest
	_ = c.ShouldBindJSON(&req)
	a.writeMongoCount(c, row, c.Param("db"), c.Param("coll"), req)
}

func (a *App) handleMeListMongoBackups(c *gin.Context) {
	row, ok := a.loadMeMongoService(c)
	if !ok {
		return
	}
	a.writeMongoBackupsList(c, row)
}

func (a *App) handleMeBackupMongo(c *gin.Context) {
	row, ok := a.loadMeMongoService(c)
	if !ok {
		return
	}
	a.writeMongoBackup(c, row, callerUsername(c))
}

func (a *App) handleMeRestoreMongo(c *gin.Context) {
	row, ok := a.loadMeMongoService(c)
	if !ok {
		return
	}
	var req mongoRestoreRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payload inválido"})
		return
	}
	a.writeMongoRestore(c, row, req, callerUsername(c))
}

// GET /api/me/xcontainers
func (a *App) handleMeListXContainers(c *gin.Context) {
	ctx, ok := a.loadPortalClient(c)
	if !ok {
		return
	}
	var rows []store.XContainer
	if err := a.Store.DB.Where("client_id = ?", ctx.Client.ID).Order("id DESC").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	owners := map[uint]string{}
	items := make([]xcontainerJSON, 0, len(rows))
	for _, row := range rows {
		owner := owners[row.UserID]
		if owner == "" {
			var u store.User
			if a.Store.DB.First(&u, row.UserID).Error == nil {
				owner = u.Username
				owners[row.UserID] = owner
			}
		}
		items = append(items, a.xcontainerJSON(row, owner, false))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// GET /api/me/xcontainers/:name
func (a *App) handleMeGetXContainer(c *gin.Context) {
	ctx, ok := a.loadPortalClient(c)
	if !ok {
		return
	}
	name := strings.ToLower(strings.TrimSpace(c.Param("name")))
	var row store.XContainer
	if err := a.Store.DB.Where("name = ?", name).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "container não encontrado"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if !a.assertPortalClientOwnsXContainer(c, ctx, row) {
		return
	}
	owner := ctx.User.Username
	if row.UserID != ctx.User.ID {
		var u store.User
		if a.Store.DB.First(&u, row.UserID).Error == nil {
			owner = u.Username
		}
	}
	c.JSON(http.StatusOK, a.xcontainerJSON(row, owner, a.canWriteXContainer(ctx.User, row)))
}

// POST /api/me/xcontainers delegates create after entitlement check.
func (a *App) handleMeCreateXContainer(c *gin.Context) {
	ctx, ok := a.loadPortalClient(c)
	if !ok {
		return
	}
	if _, okEnt := a.requirePortalEntitlement(c, ctx, store.EntitlementXContainers); !okEnt {
		return
	}
	a.handleCreateXContainer(c)
}

// DELETE /api/me/xcontainers/:name
func (a *App) handleMeDeleteXContainer(c *gin.Context) {
	ctx, ok := a.loadPortalClient(c)
	if !ok {
		return
	}
	name := strings.ToLower(strings.TrimSpace(c.Param("name")))
	var row store.XContainer
	if err := a.Store.DB.Where("name = ?", name).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "container não encontrado"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if !a.assertPortalClientOwnsXContainer(c, ctx, row) {
		return
	}
	a.handleDeleteXContainer(c)
}
