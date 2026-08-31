package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"path/filepath"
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
	a.writeMongoDatabasesList(c, row)
}

func (a *App) writeMongoDatabasesList(c *gin.Context, row store.ServiceInstance) {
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
	return a.fetchMongoAdminJSON(ctx, row, provision.SvcSpec{
		Action: "mongo-admin", Op: "metrics", Slug: row.Slug, Kind: string(row.Kind),
		Bind: "", Port: row.Port, Password: row.AuthSecret,
	})
}

// fetchMongoAdminJSON runs mongo-admin via ApplySvcOut and returns the last JSON object line.
func (a *App) fetchMongoAdminJSON(ctx context.Context, row store.ServiceInstance, base provision.SvcSpec) (string, error) {
	if a.UserProvisioner == nil {
		return "", errors.New("provisionamento privilegiado não configurado")
	}
	listen, err := a.serviceListenIP(row)
	if err != nil {
		return "", err
	}
	base.Action = "mongo-admin"
	base.Slug = row.Slug
	base.Kind = string(row.Kind)
	base.Bind = listen
	base.Port = row.Port
	base.Password = row.AuthSecret
	raw, err := json.Marshal(base)
	if err != nil {
		return "", err
	}
	out, err := a.UserProvisioner.ApplySvcOut(ctx, string(raw))
	if err != nil {
		return "", err
	}
	out = strings.TrimSpace(out)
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

func (a *App) requireMongoExplorerReady(c *gin.Context, row store.ServiceInstance) bool {
	if row.Host != store.ServiceHostLocal {
		c.JSON(http.StatusNotImplemented, gin.H{"error": "explorer Mongo só em host local nesta versão"})
		return false
	}
	if row.Status != store.SvcReady {
		c.JSON(http.StatusConflict, gin.H{"error": "serviço não está ready"})
		return false
	}
	return true
}

func (a *App) assertCatalogMongoDB(c *gin.Context, row store.ServiceInstance, dbName string) bool {
	if !store.ValidMongoDBName(dbName) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nome de database inválido"})
		return false
	}
	var n int64
	if err := a.Store.DB.Model(&store.ServiceMongoDatabase{}).
		Where("service_id = ? AND name = ?", row.ID, dbName).Count(&n).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return false
	}
	if n == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "database não encontrado"})
		return false
	}
	return true
}

func (a *App) handleListMongoCollections(c *gin.Context) {
	row, user, ok := a.requireMongoService(c)
	if !ok {
		return
	}
	if !a.canViewMongoData(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	a.writeMongoCollections(c, row, c.Param("db"))
}

func (a *App) writeMongoCollections(c *gin.Context, row store.ServiceInstance, dbName string) {
	dbName = strings.TrimSpace(dbName)
	if !a.requireMongoExplorerReady(c, row) || !a.assertCatalogMongoDB(c, row, dbName) {
		return
	}
	raw, err := a.fetchMongoAdminJSON(c.Request.Context(), row, provision.SvcSpec{
		Op: "list-collections", Database: dbName,
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": provisionerErrMsg(err)})
		return
	}
	var body struct {
		Items []struct {
			Name  string `json:"name"`
			Count int64  `json:"count"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "resposta de collections inválida"})
		return
	}
	if body.Items == nil {
		body.Items = []struct {
			Name  string `json:"name"`
			Count int64  `json:"count"`
		}{}
	}
	c.JSON(http.StatusOK, body)
}

type mongoFindRequest struct {
	Filter map[string]any `json:"filter"`
	Skip   int64          `json:"skip"`
	Limit  int64          `json:"limit"`
}

func (a *App) handleFindMongoDocs(c *gin.Context) {
	row, user, ok := a.requireMongoService(c)
	if !ok {
		return
	}
	if !a.canViewMongoData(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	var req mongoFindRequest
	_ = c.ShouldBindJSON(&req)
	a.writeMongoFind(c, row, c.Param("db"), c.Param("coll"), req)
}

func (a *App) writeMongoFind(c *gin.Context, row store.ServiceInstance, dbName, coll string, req mongoFindRequest) {
	dbName = strings.TrimSpace(dbName)
	coll = strings.TrimSpace(coll)
	if !a.requireMongoExplorerReady(c, row) || !a.assertCatalogMongoDB(c, row, dbName) {
		return
	}
	if !store.ValidMongoDBName(coll) { // same charset as DB names
		c.JSON(http.StatusBadRequest, gin.H{"error": "nome de collection inválido"})
		return
	}
	filterJSON := "{}"
	if req.Filter != nil {
		b, err := json.Marshal(req.Filter)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "filter inválido"})
			return
		}
		filterJSON = string(b)
	}
	if err := provision.ValidateMongoFilterJSON(filterJSON); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	raw, err := a.fetchMongoAdminJSON(c.Request.Context(), row, provision.SvcSpec{
		Op: "find", Database: dbName, Collection: coll,
		FilterJSON: filterJSON, Skip: req.Skip, Limit: req.Limit,
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": provisionerErrMsg(err)})
		return
	}
	var body struct {
		Items    []json.RawMessage `json:"items"`
		Skip     int64             `json:"skip"`
		Limit    int64             `json:"limit"`
		Returned int               `json:"returned"`
	}
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "resposta find inválida"})
		return
	}
	if body.Items == nil {
		body.Items = []json.RawMessage{}
	}
	c.JSON(http.StatusOK, body)
}

func (a *App) handleCountMongoDocs(c *gin.Context) {
	row, user, ok := a.requireMongoService(c)
	if !ok {
		return
	}
	if !a.canViewMongoData(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	var req mongoFindRequest
	_ = c.ShouldBindJSON(&req)
	a.writeMongoCount(c, row, c.Param("db"), c.Param("coll"), req)
}

func (a *App) writeMongoCount(c *gin.Context, row store.ServiceInstance, dbName, coll string, req mongoFindRequest) {
	dbName = strings.TrimSpace(dbName)
	coll = strings.TrimSpace(coll)
	if !a.requireMongoExplorerReady(c, row) || !a.assertCatalogMongoDB(c, row, dbName) {
		return
	}
	if !store.ValidMongoDBName(coll) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nome de collection inválido"})
		return
	}
	filterJSON := "{}"
	if req.Filter != nil {
		b, err := json.Marshal(req.Filter)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "filter inválido"})
			return
		}
		filterJSON = string(b)
	}
	if err := provision.ValidateMongoFilterJSON(filterJSON); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	raw, err := a.fetchMongoAdminJSON(c.Request.Context(), row, provision.SvcSpec{
		Op: "count", Database: dbName, Collection: coll, FilterJSON: filterJSON,
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": provisionerErrMsg(err)})
		return
	}
	var body struct {
		Count int64 `json:"count"`
	}
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "resposta count inválida"})
		return
	}
	c.JSON(http.StatusOK, body)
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

func (a *App) mongoSvcBackupParent(row store.ServiceInstance) string {
	clientSlug := "orphan"
	if row.ClientID != nil {
		var cl store.Client
		if a.Store.DB.First(&cl, *row.ClientID).Error == nil && store.ValidProjectSlug(cl.Slug) {
			clientSlug = cl.Slug
		}
	}
	return filepath.Join("/opt/xvpn/backups", "cli-"+clientSlug, "svc-"+row.Slug)
}

type mongoRestoreRequest struct {
	DryRun  bool   `json:"dry_run"`
	Confirm bool   `json:"confirm"`
	ID      string `json:"id"`
}

func (a *App) handleListMongoBackups(c *gin.Context) {
	row, user, ok := a.requireMongoService(c)
	if !ok {
		return
	}
	if !a.canViewMongoData(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	a.writeMongoBackupsList(c, row)
}

func (a *App) writeMongoBackupsList(c *gin.Context, row store.ServiceInstance) {
	if !a.requireMongoExplorerReady(c, row) {
		return
	}
	parent := a.mongoSvcBackupParent(row)
	raw, err := a.fetchMongoAdminJSON(c.Request.Context(), row, provision.SvcSpec{
		Op: "list-dumps", BackupPath: parent,
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": provisionerErrMsg(err)})
		return
	}
	var body struct {
		Items []struct {
			ID   string `json:"id"`
			Path string `json:"path"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "resposta list-dumps inválida"})
		return
	}
	if body.Items == nil {
		body.Items = []struct {
			ID   string `json:"id"`
			Path string `json:"path"`
		}{}
	}
	c.JSON(http.StatusOK, gin.H{"items": body.Items, "root": parent})
}

func (a *App) handleBackupMongo(c *gin.Context) {
	row, user, ok := a.requireMongoService(c)
	if !ok {
		return
	}
	if !a.canManageMongoData(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	a.writeMongoBackup(c, row, callerUsername(c))
}

func (a *App) writeMongoBackup(c *gin.Context, row store.ServiceInstance, actor string) {
	if !a.requireMongoExplorerReady(c, row) {
		return
	}
	parent := a.mongoSvcBackupParent(row)
	raw, err := a.fetchMongoAdminJSON(c.Request.Context(), row, provision.SvcSpec{
		Op: "dump", BackupPath: parent,
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": provisionerErrMsg(err)})
		return
	}
	var body struct {
		ID        string `json:"id"`
		Path      string `json:"path"`
		CreatedAt string `json:"created_at"`
	}
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "resposta dump inválida"})
		return
	}
	_ = a.Store.LogAudit(actor, "svc.mongo.backup", row.Slug+":"+body.ID)
	c.JSON(http.StatusOK, body)
}

func (a *App) handleRestoreMongo(c *gin.Context) {
	row, user, ok := a.requireMongoService(c)
	if !ok {
		return
	}
	if !a.canManageMongoData(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	var req mongoRestoreRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payload inválido"})
		return
	}
	a.writeMongoRestore(c, row, req, callerUsername(c))
}

func (a *App) writeMongoRestore(c *gin.Context, row store.ServiceInstance, req mongoRestoreRequest, actor string) {
	if !req.DryRun && !req.Confirm {
		c.JSON(http.StatusBadRequest, gin.H{"error": "confirm obrigatório (ou dry_run)"})
		return
	}
	id := strings.TrimSpace(req.ID)
	if len(id) != 15 || id[8] != '-' {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id de snapshot inválido"})
		return
	}
	if !a.requireMongoExplorerReady(c, row) {
		return
	}
	parent := a.mongoSvcBackupParent(row)
	snap := filepath.Join(parent, id)
	raw, err := a.fetchMongoAdminJSON(c.Request.Context(), row, provision.SvcSpec{
		Op: "restore-dump", BackupPath: snap, DryRun: req.DryRun,
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": provisionerErrMsg(err)})
		return
	}
	var body struct {
		OK     bool   `json:"ok"`
		DryRun bool   `json:"dry_run"`
		Detail string `json:"detail"`
	}
	_ = json.Unmarshal([]byte(raw), &body)
	action := "svc.mongo.restore"
	if req.DryRun {
		action = "svc.mongo.restore.dry_run"
	}
	_ = a.Store.LogAudit(actor, action, row.Slug+":"+id)
	c.JSON(http.StatusOK, gin.H{"ok": true, "dry_run": req.DryRun, "id": id, "detail": body.Detail})
}

type mongoDocBodyRequest struct {
	Document map[string]any `json:"document"`
}

type mongoCreateIndexRequest struct {
	Keys   map[string]any `json:"keys"`
	Name   string         `json:"name"`
	Unique bool           `json:"unique"`
}

func (a *App) requireMongoWriteExplorer(c *gin.Context) (store.ServiceInstance, store.User, string, string, bool) {
	row, user, ok := a.requireMongoService(c)
	if !ok {
		return store.ServiceInstance{}, store.User{}, "", "", false
	}
	if !a.canManageMongoData(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return store.ServiceInstance{}, store.User{}, "", "", false
	}
	dbName := strings.TrimSpace(c.Param("db"))
	coll := strings.TrimSpace(c.Param("coll"))
	if !a.requireMongoExplorerReady(c, row) || !a.assertCatalogMongoDB(c, row, dbName) {
		return store.ServiceInstance{}, store.User{}, "", "", false
	}
	if !store.ValidMongoDBName(coll) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nome de collection inválido"})
		return store.ServiceInstance{}, store.User{}, "", "", false
	}
	return row, user, dbName, coll, true
}

func (a *App) handleInsertMongoDoc(c *gin.Context) {
	row, _, dbName, coll, ok := a.requireMongoWriteExplorer(c)
	if !ok {
		return
	}
	var req mongoDocBodyRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Document == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payload inválido"})
		return
	}
	b, err := json.Marshal(req.Document)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "documento inválido"})
		return
	}
	raw, err := a.fetchMongoAdminJSON(c.Request.Context(), row, provision.SvcSpec{
		Op: "insert-one", Database: dbName, Collection: coll, DocumentJSON: string(b),
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": provisionerErrMsg(err)})
		return
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(raw), &body)
	_ = a.Store.LogAudit(callerUsername(c), "svc.mongo.doc.insert", row.Slug+"/"+dbName+"/"+coll)
	c.JSON(http.StatusCreated, body)
}

func (a *App) handleReplaceMongoDoc(c *gin.Context) {
	row, _, dbName, coll, ok := a.requireMongoWriteExplorer(c)
	if !ok {
		return
	}
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "_id obrigatório"})
		return
	}
	var req mongoDocBodyRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Document == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payload inválido"})
		return
	}
	b, err := json.Marshal(req.Document)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "documento inválido"})
		return
	}
	raw, err := a.fetchMongoAdminJSON(c.Request.Context(), row, provision.SvcSpec{
		Op: "replace-one", Database: dbName, Collection: coll, DocID: id, DocumentJSON: string(b),
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": provisionerErrMsg(err)})
		return
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(raw), &body)
	_ = a.Store.LogAudit(callerUsername(c), "svc.mongo.doc.replace", row.Slug+"/"+dbName+"/"+coll+":"+id)
	c.JSON(http.StatusOK, body)
}

func (a *App) handleDeleteMongoDoc(c *gin.Context) {
	row, _, dbName, coll, ok := a.requireMongoWriteExplorer(c)
	if !ok {
		return
	}
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "_id obrigatório"})
		return
	}
	raw, err := a.fetchMongoAdminJSON(c.Request.Context(), row, provision.SvcSpec{
		Op: "delete-one", Database: dbName, Collection: coll, DocID: id,
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": provisionerErrMsg(err)})
		return
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(raw), &body)
	_ = a.Store.LogAudit(callerUsername(c), "svc.mongo.doc.delete", row.Slug+"/"+dbName+"/"+coll+":"+id)
	c.JSON(http.StatusOK, body)
}

func (a *App) handleListMongoIndexes(c *gin.Context) {
	row, user, ok := a.requireMongoService(c)
	if !ok {
		return
	}
	if !a.canViewMongoData(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	dbName := strings.TrimSpace(c.Param("db"))
	coll := strings.TrimSpace(c.Param("coll"))
	if !a.requireMongoExplorerReady(c, row) || !a.assertCatalogMongoDB(c, row, dbName) {
		return
	}
	if !store.ValidMongoDBName(coll) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nome de collection inválido"})
		return
	}
	raw, err := a.fetchMongoAdminJSON(c.Request.Context(), row, provision.SvcSpec{
		Op: "list-indexes", Database: dbName, Collection: coll,
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": provisionerErrMsg(err)})
		return
	}
	var body struct {
		Items []json.RawMessage `json:"items"`
	}
	_ = json.Unmarshal([]byte(raw), &body)
	if body.Items == nil {
		body.Items = []json.RawMessage{}
	}
	c.JSON(http.StatusOK, body)
}

func (a *App) handleCreateMongoIndex(c *gin.Context) {
	row, _, dbName, coll, ok := a.requireMongoWriteExplorer(c)
	if !ok {
		return
	}
	var req mongoCreateIndexRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Keys == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payload inválido"})
		return
	}
	b, err := json.Marshal(req.Keys)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "keys inválidas"})
		return
	}
	raw, err := a.fetchMongoAdminJSON(c.Request.Context(), row, provision.SvcSpec{
		Op: "create-index", Database: dbName, Collection: coll,
		IndexKeys: string(b), IndexName: strings.TrimSpace(req.Name), IndexUnique: req.Unique,
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": provisionerErrMsg(err)})
		return
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(raw), &body)
	_ = a.Store.LogAudit(callerUsername(c), "svc.mongo.index.create", row.Slug+"/"+dbName+"/"+coll)
	c.JSON(http.StatusCreated, body)
}

func (a *App) handleDropMongoIndex(c *gin.Context) {
	row, _, dbName, coll, ok := a.requireMongoWriteExplorer(c)
	if !ok {
		return
	}
	name := strings.TrimSpace(c.Param("name"))
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nome de index obrigatório"})
		return
	}
	raw, err := a.fetchMongoAdminJSON(c.Request.Context(), row, provision.SvcSpec{
		Op: "drop-index", Database: dbName, Collection: coll, IndexName: name,
	})
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": provisionerErrMsg(err)})
		return
	}
	var body map[string]any
	_ = json.Unmarshal([]byte(raw), &body)
	_ = a.Store.LogAudit(callerUsername(c), "svc.mongo.index.drop", row.Slug+"/"+dbName+"/"+coll+":"+name)
	c.JSON(http.StatusOK, body)
}
