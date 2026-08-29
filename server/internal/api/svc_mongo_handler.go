package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/provision"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

type mongoDBJSON struct {
	Name      string `json:"name"`
	CreatedAt string `json:"created_at,omitempty"`
}

type mongoUserJSON struct {
	Username  string                        `json:"username"`
	Roles     []store.ServiceMongoRoleGrant `json:"roles"`
	URIHint   string                        `json:"uri_hint,omitempty"`
	Password  string                        `json:"password,omitempty"`
	CreatedAt string                        `json:"created_at,omitempty"`
}

type createMongoDBRequest struct {
	Name string `json:"name"`
}

type createMongoUserRequest struct {
	Username string                        `json:"username"`
	Password string                        `json:"password"`
	Roles    []store.ServiceMongoRoleGrant `json:"roles"`
}

func (a *App) loadCallerUser(c *gin.Context) (store.User, bool) {
	var u store.User
	if err := a.Store.DB.First(&u, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "não autenticado"})
		return store.User{}, false
	}
	return u, true
}

// canManageMongoData: produto managed OU ProjectMember developer+ no projeto dono.
func (a *App) canManageMongoData(user store.User, row store.ServiceInstance) bool {
	if store.HasProduct(user.Role, user.Products, store.ProductManaged) {
		return true
	}
	if row.ProjectID == nil {
		return false
	}
	var proj store.Project
	if err := a.Store.DB.First(&proj, *row.ProjectID).Error; err != nil {
		return false
	}
	role, ok := a.projectMemberRole(user, proj)
	if !ok {
		return false
	}
	return role.Rank() >= store.ProjectRoleDeveloper.Rank()
}

func (a *App) canViewMongoData(user store.User, row store.ServiceInstance) bool {
	if user.Role.Rank() >= store.RoleViewer.Rank() {
		return true
	}
	if a.canManageMongoData(user, row) {
		return true
	}
	if row.ProjectID == nil {
		return false
	}
	var proj store.Project
	if err := a.Store.DB.First(&proj, *row.ProjectID).Error; err != nil {
		return false
	}
	_, ok := a.projectMemberRole(user, proj)
	return ok
}

func (a *App) requireMongoService(c *gin.Context) (store.ServiceInstance, store.User, bool) {
	row, ok := a.loadService(c)
	if !ok {
		return store.ServiceInstance{}, store.User{}, false
	}
	if row.Kind != store.ServiceKindMongo {
		c.JSON(http.StatusBadRequest, gin.H{"error": "só disponível para kind=mongo"})
		return store.ServiceInstance{}, store.User{}, false
	}
	user, ok := a.loadCallerUser(c)
	if !ok {
		return store.ServiceInstance{}, store.User{}, false
	}
	return row, user, true
}

func (a *App) handleListMongoDatabases(c *gin.Context) {
	row, user, ok := a.requireMongoService(c)
	if !ok {
		return
	}
	if !a.canViewMongoData(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	var dbs []store.ServiceMongoDatabase
	if err := a.Store.DB.Where("service_id = ?", row.ID).Order("name ASC").Find(&dbs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]mongoDBJSON, 0, len(dbs))
	for _, d := range dbs {
		items = append(items, mongoDBJSON{Name: d.Name, CreatedAt: d.CreatedAt.UTC().Format("2006-01-02T15:04:05Z")})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleCreateMongoDatabase(c *gin.Context) {
	row, user, ok := a.requireMongoService(c)
	if !ok {
		return
	}
	if !a.canManageMongoData(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	if row.Host != store.ServiceHostLocal {
		c.JSON(http.StatusNotImplemented, gin.H{"error": "Database Access Mongo só em host local nesta versão"})
		return
	}
	if row.Status != store.SvcReady {
		c.JSON(http.StatusConflict, gin.H{"error": "serviço não está ready"})
		return
	}
	var req createMongoDBRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payload inválido"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if !store.ValidMongoDBName(name) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nome de database inválido"})
		return
	}
	if err := a.applyMongoAdmin(c.Request.Context(), row, provision.SvcSpec{
		Action: "mongo-admin", Op: "ensure-db", Database: name,
	}); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": provisionerErrMsg(err)})
		return
	}
	dbRow := store.ServiceMongoDatabase{ServiceID: row.ID, Name: name}
	if err := a.Store.DB.Where("service_id = ? AND name = ?", row.ID, name).
		FirstOrCreate(&dbRow).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "svc.mongo.db.create", row.Slug+"/"+name)
	c.JSON(http.StatusCreated, mongoDBJSON{Name: name, CreatedAt: dbRow.CreatedAt.UTC().Format("2006-01-02T15:04:05Z")})
}

func (a *App) handleListMongoUsers(c *gin.Context) {
	row, user, ok := a.requireMongoService(c)
	if !ok {
		return
	}
	if !a.canViewMongoData(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	var users []store.ServiceMongoUser
	if err := a.Store.DB.Where("service_id = ?", row.ID).Order("username ASC").Find(&users).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	endpoint := a.serviceJSON(row, "").Endpoint
	items := make([]mongoUserJSON, 0, len(users))
	for _, u := range users {
		items = append(items, mongoUserJSON{
			Username:  u.Username,
			Roles:     u.Roles,
			URIHint:   mongoURIHint(endpoint, u.Username),
			CreatedAt: u.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleCreateMongoUser(c *gin.Context) {
	row, user, ok := a.requireMongoService(c)
	if !ok {
		return
	}
	if !a.canManageMongoData(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	if row.Host != store.ServiceHostLocal {
		c.JSON(http.StatusNotImplemented, gin.H{"error": "Database Access Mongo só em host local nesta versão"})
		return
	}
	if row.Status != store.SvcReady {
		c.JSON(http.StatusConflict, gin.H{"error": "serviço não está ready"})
		return
	}
	var req createMongoUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payload inválido"})
		return
	}
	username := strings.TrimSpace(req.Username)
	pass := req.Password
	if !store.ValidMongoUsername(username) || username == "root" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "username inválido"})
		return
	}
	if len(pass) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "senha com pelo menos 8 caracteres"})
		return
	}
	if len(req.Roles) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "roles obrigatórios"})
		return
	}
	roles := make([]store.ServiceMongoRoleGrant, 0, len(req.Roles))
	provRoles := make([]provision.MongoRoleSpec, 0, len(req.Roles))
	for _, g := range req.Roles {
		role := store.MongoDBRole(strings.TrimSpace(string(g.Role)))
		db := strings.TrimSpace(g.DB)
		if !role.Valid() || !store.ValidMongoDBName(db) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "role ou db inválido"})
			return
		}
		roles = append(roles, store.ServiceMongoRoleGrant{Role: role, DB: db})
		provRoles = append(provRoles, provision.MongoRoleSpec{Role: string(role), DB: db})
		_ = a.Store.DB.Where("service_id = ? AND name = ?", row.ID, db).
			FirstOrCreate(&store.ServiceMongoDatabase{ServiceID: row.ID, Name: db})
	}
	var existing store.ServiceMongoUser
	if err := a.Store.DB.Where("service_id = ? AND username = ?", row.ID, username).First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "username já existe"})
		return
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if err := a.applyMongoAdmin(c.Request.Context(), row, provision.SvcSpec{
		Action: "mongo-admin", Op: "create-user",
		Username: username, UserPassword: pass, Roles: provRoles,
	}); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": provisionerErrMsg(err)})
		return
	}
	rowUser := store.ServiceMongoUser{ServiceID: row.ID, Username: username, Roles: roles}
	if err := a.Store.DB.Create(&rowUser).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "svc.mongo.user.create", row.Slug+"/"+username)
	endpoint := a.serviceJSON(row, "").Endpoint
	c.JSON(http.StatusCreated, mongoUserJSON{
		Username: username,
		Roles:    roles,
		URIHint:  mongoURIHint(endpoint, username),
		Password: pass,
	})
}

func (a *App) handleDeleteMongoUser(c *gin.Context) {
	row, user, ok := a.requireMongoService(c)
	if !ok {
		return
	}
	if !a.canManageMongoData(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	if row.Host != store.ServiceHostLocal {
		c.JSON(http.StatusNotImplemented, gin.H{"error": "Database Access Mongo só em host local nesta versão"})
		return
	}
	username := strings.TrimSpace(c.Param("username"))
	if !store.ValidMongoUsername(username) || username == "root" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "username inválido"})
		return
	}
	var rowUser store.ServiceMongoUser
	if err := a.Store.DB.Where("service_id = ? AND username = ?", row.ID, username).First(&rowUser).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "user não encontrado"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if err := a.applyMongoAdmin(c.Request.Context(), row, provision.SvcSpec{
		Action: "mongo-admin", Op: "drop-user", Username: username,
	}); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": provisionerErrMsg(err)})
		return
	}
	if err := a.Store.DB.Delete(&rowUser).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "svc.mongo.user.delete", row.Slug+"/"+username)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (a *App) applyMongoAdmin(ctx context.Context, row store.ServiceInstance, partial provision.SvcSpec) error {
	if a.UserProvisioner == nil {
		return errors.New("provisionamento privilegiado não configurado")
	}
	listen, err := a.serviceListenIP(row)
	if err != nil {
		return err
	}
	spec := provision.SvcSpec{
		Action: partial.Action, Op: partial.Op, Slug: row.Slug, Kind: string(row.Kind),
		Bind: listen, Port: row.Port, Password: row.AuthSecret,
		Username: partial.Username, UserPassword: partial.UserPassword,
		Database: partial.Database, Roles: partial.Roles,
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	return a.UserProvisioner.ApplySvc(ctx, string(raw))
}

func mongoURIHint(endpoint, username string) string {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" || username == "" {
		return ""
	}
	// mongodb://host:port → mongodb://user@host:port/?authSource=admin (sem senha)
	const pfx = "mongodb://"
	if !strings.HasPrefix(endpoint, pfx) {
		return ""
	}
	rest := strings.TrimPrefix(endpoint, pfx)
	return pfx + username + "@" + rest + "/?authSource=admin"
}

type mongoMetricsJSON struct {
	Connections struct {
		Current   int64 `json:"current"`
		Available int64 `json:"available"`
	} `json:"connections"`
	MemMB struct {
		Resident int64 `json:"resident"`
		Virtual  int64 `json:"virtual"`
	} `json:"mem_mb"`
	StorageEngine string `json:"storage_engine"`
	DataSize      int64  `json:"data_size"`
	IndexSize     int64  `json:"index_size"`
	Cached        bool   `json:"cached,omitempty"`
	FetchedAt     string `json:"fetched_at"`
}

type mongoMetricsCacheEntry struct {
	at   time.Time
	body mongoMetricsJSON
}

const mongoMetricsTTL = 15 * time.Second

func (a *App) handleGetMongoMetrics(c *gin.Context) {
	row, user, ok := a.requireMongoService(c)
	if !ok {
		return
	}
	if !a.canViewMongoData(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	a.writeMongoMetrics(c, row)
}

func (a *App) writeMongoMetrics(c *gin.Context, row store.ServiceInstance) {
	if row.Host != store.ServiceHostLocal {
		c.JSON(http.StatusNotImplemented, gin.H{"error": "métricas Mongo só em host local nesta versão"})
		return
	}
	if row.Status != store.SvcReady {
		c.JSON(http.StatusConflict, gin.H{"error": "serviço não está ready"})
		return
	}
	if cached, ok := a.cachedMongoMetrics(row.Slug); ok {
		cached.Cached = true
		c.JSON(http.StatusOK, cached)
		return
	}
	raw, err := a.fetchMongoMetricsRaw(c.Request.Context(), row)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": provisionerErrMsg(err)})
		return
	}
	var body mongoMetricsJSON
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "resposta de métricas inválida"})
		return
	}
	body.FetchedAt = time.Now().UTC().Format(time.RFC3339)
	a.storeMongoMetrics(row.Slug, body)
	c.JSON(http.StatusOK, body)
}

func (a *App) fetchMongoMetricsRaw(ctx context.Context, row store.ServiceInstance) (string, error) {
	if a.UserProvisioner == nil {
		return "", errors.New("provisionamento privilegiado não configurado")
	}
	listen, err := a.serviceListenIP(row)
	if err != nil {
		return "", err
	}
	spec := provision.SvcSpec{
		Action: "mongo-admin", Op: "metrics", Slug: row.Slug, Kind: string(row.Kind),
		Bind: listen, Port: row.Port, Password: row.AuthSecret,
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return "", err
	}
	out, err := a.UserProvisioner.ApplySvcOut(ctx, string(raw))
	if err != nil {
		return "", err
	}
	out = strings.TrimSpace(out)
	// Prefer the last line that looks like a JSON object (mongosh may print
	// warnings first). Never use LastIndex("{") — nested objects break it.
	chosen := ""
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "{") && strings.HasSuffix(line, "}") {
			chosen = line
		}
	}
	if chosen != "" {
		return chosen, nil
	}
	if i := strings.Index(out, "{"); i >= 0 {
		return out[i:], nil
	}
	return out, nil
}

func (a *App) cachedMongoMetrics(slug string) (mongoMetricsJSON, bool) {
	a.mongoMetricsMu.Lock()
	defer a.mongoMetricsMu.Unlock()
	if a.mongoMetricsCache == nil {
		return mongoMetricsJSON{}, false
	}
	ent, ok := a.mongoMetricsCache[slug]
	if !ok || time.Since(ent.at) > mongoMetricsTTL {
		return mongoMetricsJSON{}, false
	}
	return ent.body, true
}

func (a *App) storeMongoMetrics(slug string, body mongoMetricsJSON) {
	a.mongoMetricsMu.Lock()
	defer a.mongoMetricsMu.Unlock()
	if a.mongoMetricsCache == nil {
		a.mongoMetricsCache = map[string]mongoMetricsCacheEntry{}
	}
	a.mongoMetricsCache[slug] = mongoMetricsCacheEntry{at: time.Now(), body: body}
}
