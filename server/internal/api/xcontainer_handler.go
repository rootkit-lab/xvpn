package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/provision"
	"github.com/rootkit-lab/xvpn/server/internal/store"
	"github.com/rootkit-lab/xvpn/server/internal/userprovision"
)

type xcontainerExtraJSON struct {
	ContainerPort int    `json:"container_port"`
	HostPort      int    `json:"host_port"`
	FQDN          string `json:"fqdn"`
	URL           string `json:"url"`
}

type xcontainerJSON struct {
	ID         uint                  `json:"id"`
	Name       string                `json:"name"`
	Image      string                `json:"image"`
	Status     string                `json:"status"`
	HostPort   int                   `json:"host_port"`
	ExtraPorts []xcontainerExtraJSON `json:"extra_ports"`
	TtydPort   int                   `json:"ttyd_port,omitempty"`
	Network    string                `json:"network"`
	CPULimit   string                `json:"cpu_limit"`
	MemLimit   string                `json:"mem_limit"`
	URL        string                `json:"url"`
	FQDN       string                `json:"fqdn"`
	ConsoleURL string                `json:"console_url,omitempty"`
	DeployMode string                `json:"deploy_mode,omitempty"`
	DeployOrg  string                `json:"deploy_org,omitempty"`
	DeploySlug string                `json:"deploy_slug,omitempty"`
	DeployRef  string                `json:"deploy_ref,omitempty"`
	Env        map[string]string     `json:"env,omitempty"`
	EnvKeys    []string              `json:"env_keys,omitempty"`
	Owner      string                `json:"owner,omitempty"`
	Error      string                `json:"error,omitempty"`
	CreatedAt  time.Time             `json:"created_at"`
	UpdatedAt  time.Time             `json:"updated_at"`
}

type createXContainerRequest struct {
	Name     string            `json:"name"`
	Image    string            `json:"image"`
	Network  string            `json:"network"`
	CPULimit string            `json:"cpu_limit"`
	MemLimit string            `json:"mem_limit"`
	Env      map[string]string `json:"env"`
}

type addXContainerPortRequest struct {
	ContainerPort int `json:"container_port"`
}

type deployXContainerRequest struct {
	Org  string            `json:"org"`
	Slug string            `json:"slug"`
	Mode string            `json:"mode"` // static | image
	Ref  string            `json:"ref"`
	Env  map[string]string `json:"env"`
}

type patchXContainerEnvRequest struct {
	Env      map[string]string `json:"env"`
	MemLimit string            `json:"mem_limit"`
}

func (a *App) xcontainerJSON(row store.XContainer, owner string, revealEnv bool) xcontainerJSON {
	extras := make([]xcontainerExtraJSON, 0, len(row.ExtraPorts))
	for _, ep := range row.ExtraPorts {
		extras = append(extras, xcontainerExtraJSON{
			ContainerPort: ep.ContainerPort,
			HostPort:      ep.HostPort,
			FQDN:          store.XContainerExtraFQDN(row.Name, ep.ContainerPort),
			URL:           store.XContainerExtraURL(row.Name, ep.ContainerPort),
		})
	}
	out := xcontainerJSON{
		ID: row.ID, Name: row.Name, Image: row.Image, Status: row.Status,
		HostPort: row.HostPort, ExtraPorts: extras, TtydPort: row.TtydPort,
		Network: row.Network, CPULimit: row.CPULimit,
		MemLimit: row.MemLimit, Owner: owner, Error: row.Error,
		DeployMode: row.DeployMode, DeployOrg: row.DeployOrg, DeploySlug: row.DeploySlug, DeployRef: row.DeployRef,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		FQDN: store.XContainerFQDN(row.Name),
		URL:  store.XContainerURL(row.Name),
	}
	if row.TtydPort > 0 {
		out.ConsoleURL = store.XContainerConsoleURL(row.Name)
	}
	if len(row.Env) > 0 {
		keys := make([]string, 0, len(row.Env))
		for k := range row.Env {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		out.EnvKeys = keys
		if revealEnv {
			out.Env = row.Env
		}
	}
	return out
}

func (a *App) loadXContainer(c *gin.Context) (store.User, store.XContainer, bool) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return store.User{}, store.XContainer{}, false
	}
	name := strings.ToLower(strings.TrimSpace(c.Param("name")))
	var row store.XContainer
	if err := a.Store.DB.Where("name = ?", name).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "container não encontrado"})
			return user, store.XContainer{}, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return user, store.XContainer{}, false
	}
	if !a.canAccessXContainer(user, row) {
		c.JSON(http.StatusNotFound, gin.H{"error": "container não encontrado"})
		return user, store.XContainer{}, false
	}
	return user, row, true
}

func (a *App) handleListXContainers(c *gin.Context) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return
	}
	q := a.Store.DB.Order("id DESC")
	scopeAll := c.Query("scope") == "all"
	if scopeAll && consoleSeesAllResources(user) {
		// console: all tenants
	} else {
		client, err := store.ResolveClientForUser(a.Store.DB, user.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
			return
		}
		q = q.Where("client_id = ?", client.ID)
	}
	var rows []store.XContainer
	if err := q.Find(&rows).Error; err != nil {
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
		reveal := a.canWriteXContainer(user, row)
		items = append(items, a.xcontainerJSON(row, owner, reveal))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleGetXContainer(c *gin.Context) {
	user, row, ok := a.loadXContainer(c)
	if !ok {
		return
	}
	owner := user.Username
	if row.UserID != user.ID {
		var u store.User
		if a.Store.DB.First(&u, row.UserID).Error == nil {
			owner = u.Username
		}
	}
	c.JSON(http.StatusOK, a.xcontainerJSON(row, owner, a.canWriteXContainer(user, row)))
}

func (a *App) handleCreateXContainer(c *gin.Context) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return
	}
	var req createXContainerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "JSON inválido"})
		return
	}
	name := strings.ToLower(strings.TrimSpace(req.Name))
	if !store.ValidXContainerName(name) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nome inválido (ex.: my-app)"})
		return
	}
	image := strings.TrimSpace(req.Image)
	if image == "" {
		image = store.DefaultXContainerImage
	}
	network := strings.TrimSpace(strings.ToLower(req.Network))
	if network == "" {
		network = store.XContainerNetworkPublic
	}
	if network != store.XContainerNetworkPublic && network != store.XContainerNetworkVPN {
		c.JSON(http.StatusBadRequest, gin.H{"error": "network deve ser public ou vpn"})
		return
	}
	cpu := strings.TrimSpace(req.CPULimit)
	if cpu == "" {
		cpu = "1"
	}
	mem := strings.TrimSpace(req.MemLimit)
	if mem == "" {
		mem = "512m"
	}
	env, err := store.NormalizeXContainerEnv(req.Env)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	perUserLimit := store.MaxXContainersPerUser
	client, err := store.ResolveClientForUser(a.Store.DB, user.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	clientID := client.ID
	if lim, ok := store.PlanLimitForClient(a.Store.DB, user.Role, clientID, store.EntitlementXContainers); ok {
		if lim == store.UnlimitedEntitlement {
			perUserLimit = store.MaxXContainersTotal
		} else if lim > 0 {
			perUserLimit = lim
		} else {
			c.JSON(http.StatusForbidden, gin.H{"error": "plano sem entitlement xcontainers"})
			return
		}
	} else if user.Role != store.RoleSuperAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "plano sem entitlement xcontainers"})
		return
	}
	var userCount int64
	if err := a.Store.DB.Model(&store.XContainer{}).Where("client_id = ?", clientID).Count(&userCount).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if userCount >= int64(perUserLimit) {
		c.JSON(http.StatusConflict, gin.H{
			"error": "teto do plano atingido",
			"used":  userCount,
			"limit": perUserLimit,
		})
		return
	}
	var total int64
	if err := a.Store.DB.Model(&store.XContainer{}).Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if total >= store.MaxXContainersTotal {
		c.JSON(http.StatusConflict, gin.H{
			"error": "teto global atingido",
			"used":  total,
			"limit": store.MaxXContainersTotal,
		})
		return
	}

	usedPorts, err := a.collectXContainerHTTPPorts()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	port, err := provision.AllocateXContainerPort(usedPorts)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	usedTtyd, err := a.collectXContainerTtydPorts()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	ttydPort, err := provision.AllocateXContainerTtydPort(usedTtyd)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}

	row := store.XContainer{
		Name: name, UserID: user.ID, ClientID: &clientID, Image: image, Status: store.XContainerStarting,
		HostPort: port, TtydPort: ttydPort, Network: network, CPULimit: cpu, MemLimit: mem,
		Container: "xvpn-xc-" + name, ExtraPorts: []store.XContainerExtraPort{}, Env: env,
	}
	if err := a.Store.DB.Create(&row).Error; err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			c.JSON(http.StatusConflict, gin.H{"error": "nome já existe"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}

	if err := a.applyXContainer(c.Request.Context(), "create", row); err != nil {
		row.Status = store.XContainerError
		row.Error = err.Error()
		_ = a.Store.DB.Save(&row).Error
		c.JSON(http.StatusBadGateway, gin.H{"error": "falha ao provisionar", "detail": err.Error()})
		return
	}
	row.Status = store.XContainerRunning
	row.Error = ""
	_ = a.Store.DB.Save(&row).Error
	c.JSON(http.StatusCreated, a.xcontainerJSON(row, user.Username, true))
}

func (a *App) handleStartXContainer(c *gin.Context) {
	user, row, ok := a.loadXContainer(c)
	if !ok {
		return
	}
	if row.UserID != user.ID && !store.HasProduct(user.Role, user.Products, store.ProductContainers) &&
		!(user.Role == store.RoleAdmin && len(user.Products) == 0) && user.Role != store.RoleSuperAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	row.Status = store.XContainerStarting
	_ = a.Store.DB.Save(&row).Error
	if err := a.applyXContainer(c.Request.Context(), "start", row); err != nil {
		row.Status = store.XContainerError
		row.Error = err.Error()
		_ = a.Store.DB.Save(&row).Error
		c.JSON(http.StatusBadGateway, gin.H{"error": "falha ao iniciar", "detail": err.Error()})
		return
	}
	row.Status = store.XContainerRunning
	row.Error = ""
	_ = a.Store.DB.Save(&row).Error
	c.JSON(http.StatusOK, a.xcontainerJSON(row, user.Username, true))
}

func (a *App) handleStopXContainer(c *gin.Context) {
	user, row, ok := a.loadXContainer(c)
	if !ok {
		return
	}
	if row.UserID != user.ID && !store.HasProduct(user.Role, user.Products, store.ProductContainers) &&
		!(user.Role == store.RoleAdmin && len(user.Products) == 0) && user.Role != store.RoleSuperAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	if err := a.applyXContainer(c.Request.Context(), "stop", row); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "falha ao parar", "detail": err.Error()})
		return
	}
	row.Status = store.XContainerStopped
	row.Error = ""
	_ = a.Store.DB.Save(&row).Error
	c.JSON(http.StatusOK, a.xcontainerJSON(row, user.Username, true))
}

func (a *App) handleDeleteXContainer(c *gin.Context) {
	user, row, ok := a.loadXContainer(c)
	if !ok {
		return
	}
	if row.UserID != user.ID && !store.HasProduct(user.Role, user.Products, store.ProductContainers) &&
		!(user.Role == store.RoleAdmin && len(user.Products) == 0) && user.Role != store.RoleSuperAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	if err := a.applyXContainer(c.Request.Context(), "delete", row); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "falha ao apagar", "detail": err.Error()})
		return
	}
	if err := a.Store.DB.Delete(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (a *App) handleDeployXContainer(c *gin.Context) {
	user, row, ok := a.loadXContainer(c)
	if !ok {
		return
	}
	if !a.canWriteXContainer(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	var req deployXContainerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "JSON inválido"})
		return
	}
	org := strings.ToLower(strings.TrimSpace(req.Org))
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	ref := strings.TrimSpace(req.Ref)
	if ref == "" {
		ref = "main"
	}
	if mode != store.XContainerDeployStatic && mode != store.XContainerDeployImage {
		c.JSON(http.StatusBadRequest, gin.H{"error": "mode deve ser static ou image"})
		return
	}
	if req.Env != nil {
		env, err := store.NormalizeXContainerEnv(req.Env)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		row.Env = env
	}
	proj, found := a.findProject(org, slug)
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "projecto não encontrado"})
		return
	}
	if !a.canAccessProjectFiles(user, proj, false) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem acesso ao projecto"})
		return
	}
	bare := ""
	image := row.Image
	if mode == store.XContainerDeployStatic {
		p, err := forge.RepoPath(a.gitDir(), a.projectRepo(proj))
		if err != nil || !forge.Exists(a.gitDir(), a.projectRepo(proj)) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "repositório bare em falta"})
			return
		}
		bare = p
		image = "nginx:alpine"
	} else {
		if ref == "main" {
			ref = "latest"
		}
		image = store.XContainerRegistryImage(org, slug, ref)
	}
	row.DeployMode = mode
	row.DeployOrg = org
	row.DeploySlug = slug
	row.DeployRef = ref
	row.Image = image
	row.Status = store.XContainerStarting
	_ = a.Store.DB.Save(&row).Error
	if err := a.applyXContainerDeploy(c.Request.Context(), row, bare); err != nil {
		row.Status = store.XContainerError
		row.Error = err.Error()
		_ = a.Store.DB.Save(&row).Error
		c.JSON(http.StatusBadGateway, gin.H{"error": "falha no deploy", "detail": err.Error()})
		return
	}
	row.Status = store.XContainerRunning
	row.Error = ""
	_ = a.Store.DB.Save(&row).Error
	c.JSON(http.StatusOK, a.xcontainerJSON(row, user.Username, true))
}

func (a *App) handlePatchXContainerEnv(c *gin.Context) {
	user, row, ok := a.loadXContainer(c)
	if !ok {
		return
	}
	if !a.canWriteXContainer(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	var req patchXContainerEnvRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "JSON inválido"})
		return
	}
	env, err := store.NormalizeXContainerEnv(req.Env)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	row.Env = env
	if mem := strings.TrimSpace(req.MemLimit); mem != "" {
		row.MemLimit = mem
	}
	row.Status = store.XContainerStarting
	_ = a.Store.DB.Save(&row).Error
	if err := a.applyXContainer(c.Request.Context(), "start", row); err != nil {
		row.Status = store.XContainerError
		row.Error = err.Error()
		_ = a.Store.DB.Save(&row).Error
		c.JSON(http.StatusBadGateway, gin.H{"error": "falha ao aplicar env", "detail": err.Error()})
		return
	}
	row.Status = store.XContainerRunning
	row.Error = ""
	_ = a.Store.DB.Save(&row).Error
	c.JSON(http.StatusOK, a.xcontainerJSON(row, user.Username, true))
}

func (a *App) handleAddXContainerPort(c *gin.Context) {
	user, row, ok := a.loadXContainer(c)
	if !ok {
		return
	}
	if !a.canWriteXContainer(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	var req addXContainerPortRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "JSON inválido"})
		return
	}
	if !store.ValidXContainerExtraPort(req.ContainerPort) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "porta fora da allowlist", "allowlist": store.XContainerExtraPortAllowlist()})
		return
	}
	for _, ep := range row.ExtraPorts {
		if ep.ContainerPort == req.ContainerPort {
			c.JSON(http.StatusConflict, gin.H{"error": "porta já publicada"})
			return
		}
	}
	if len(row.ExtraPorts) >= store.MaxXContainerExtraPorts {
		c.JSON(http.StatusConflict, gin.H{"error": "máximo de portas extras atingido"})
		return
	}
	used, err := a.collectXContainerHTTPPorts()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	hostPort, err := provision.AllocateXContainerPort(used)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	row.ExtraPorts = append(row.ExtraPorts, store.XContainerExtraPort{
		ContainerPort: req.ContainerPort, HostPort: hostPort,
	})
	row.Status = store.XContainerStarting
	_ = a.Store.DB.Save(&row).Error
	if err := a.applyXContainer(c.Request.Context(), "start", row); err != nil {
		row.Status = store.XContainerError
		row.Error = err.Error()
		_ = a.Store.DB.Save(&row).Error
		c.JSON(http.StatusBadGateway, gin.H{"error": "falha ao publicar porta", "detail": err.Error()})
		return
	}
	row.Status = store.XContainerRunning
	row.Error = ""
	_ = a.Store.DB.Save(&row).Error
	c.JSON(http.StatusOK, a.xcontainerJSON(row, user.Username, true))
}

func (a *App) handleDeleteXContainerPort(c *gin.Context) {
	user, row, ok := a.loadXContainer(c)
	if !ok {
		return
	}
	if !a.canWriteXContainer(user, row) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	portStr := strings.TrimSpace(c.Param("port"))
	var want int
	if _, err := fmt.Sscanf(portStr, "%d", &want); err != nil || want < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "porta inválida"})
		return
	}
	filtered := make([]store.XContainerExtraPort, 0, len(row.ExtraPorts))
	found := false
	for _, ep := range row.ExtraPorts {
		if ep.ContainerPort == want {
			found = true
			continue
		}
		filtered = append(filtered, ep)
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "porta não publicada"})
		return
	}
	row.ExtraPorts = filtered
	row.Status = store.XContainerStarting
	_ = a.Store.DB.Save(&row).Error
	if err := a.applyXContainer(c.Request.Context(), "start", row); err != nil {
		row.Status = store.XContainerError
		row.Error = err.Error()
		_ = a.Store.DB.Save(&row).Error
		c.JSON(http.StatusBadGateway, gin.H{"error": "falha ao remover porta", "detail": err.Error()})
		return
	}
	row.Status = store.XContainerRunning
	row.Error = ""
	_ = a.Store.DB.Save(&row).Error
	c.JSON(http.StatusOK, a.xcontainerJSON(row, user.Username, true))
}

func consoleSeesAllResources(user store.User) bool {
	switch user.Role {
	case store.RoleSuperAdmin, store.RoleAdmin, store.RoleViewer:
		return true
	default:
		return false
	}
}

func (a *App) canAccessXContainer(user store.User, row store.XContainer) bool {
	if consoleSeesAllResources(user) {
		return true
	}
	if row.UserID == user.ID {
		return true
	}
	client, err := store.ResolveClientForUser(a.Store.DB, user.ID)
	if err != nil || row.ClientID == nil {
		return false
	}
	return *row.ClientID == client.ID
}

func (a *App) canWriteXContainer(user store.User, row store.XContainer) bool {
	if row.UserID == user.ID {
		return true
	}
	if user.Role == store.RoleSuperAdmin {
		return true
	}
	if user.Role == store.RoleAdmin && len(user.Products) == 0 {
		return true
	}
	if store.HasProduct(user.Role, user.Products, store.ProductContainers) {
		return true
	}
	if !consoleSeesAllResources(user) {
		client, err := store.ResolveClientForUser(a.Store.DB, user.ID)
		if err == nil && row.ClientID != nil && *row.ClientID == client.ID {
			return true
		}
	}
	return false
}

func (a *App) dockerNetForClientID(clientID *uint) string {
	if clientID == nil || *clientID == 0 {
		return store.ClientDockerNetwork(store.LegacyClientSlug)
	}
	var c store.Client
	if err := a.Store.DB.Select("slug").First(&c, *clientID).Error; err != nil {
		return store.ClientDockerNetwork(store.LegacyClientSlug)
	}
	return store.ClientDockerNetwork(c.Slug)
}

func (a *App) collectXContainerHTTPPorts() ([]int, error) {
	var rows []store.XContainer
	if err := a.Store.DB.Find(&rows).Error; err != nil {
		return nil, err
	}
	used := make([]int, 0, len(rows)*2)
	for _, row := range rows {
		if row.HostPort > 0 {
			used = append(used, row.HostPort)
		}
		for _, ep := range row.ExtraPorts {
			if ep.HostPort > 0 {
				used = append(used, ep.HostPort)
			}
		}
	}
	return used, nil
}

func (a *App) collectXContainerTtydPorts() ([]int, error) {
	var ports []int
	if err := a.Store.DB.Model(&store.XContainer{}).Where("ttyd_port > 0").Pluck("ttyd_port", &ports).Error; err != nil {
		return nil, err
	}
	return ports, nil
}

func (a *App) applyXContainer(ctx context.Context, action string, row store.XContainer) error {
	if a.UserProvisioner == nil {
		return userprovision.ErrBinaryMissing
	}
	extras := make([]provision.XcExtraPort, 0, len(row.ExtraPorts))
	for _, ep := range row.ExtraPorts {
		extras = append(extras, provision.XcExtraPort{
			ContainerPort: uint16(ep.ContainerPort),
			HostPort:      uint16(ep.HostPort),
		})
	}
	spec := provision.XcSpec{
		Action: action, Name: row.Name, Image: row.Image,
		HostPort: uint16(row.HostPort), ExtraPorts: extras, TtydPort: uint16(row.TtydPort),
		CPULimit: row.CPULimit, MemLimit: row.MemLimit,
		Container:     row.Container,
		MountWWW:      row.DeployMode == store.XContainerDeployStatic,
		Env:           row.Env,
		DockerNetwork: a.dockerNetForClientID(row.ClientID),
		Exposure:      row.Network,
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	return a.UserProvisioner.ApplyXContainer(ctx, string(raw))
}

func (a *App) applyXContainerDeploy(ctx context.Context, row store.XContainer, bare string) error {
	if a.UserProvisioner == nil {
		return userprovision.ErrBinaryMissing
	}
	extras := make([]provision.XcExtraPort, 0, len(row.ExtraPorts))
	for _, ep := range row.ExtraPorts {
		extras = append(extras, provision.XcExtraPort{
			ContainerPort: uint16(ep.ContainerPort),
			HostPort:      uint16(ep.HostPort),
		})
	}
	spec := provision.XcSpec{
		Action: "deploy", Name: row.Name, Image: row.Image,
		HostPort: uint16(row.HostPort), ExtraPorts: extras, TtydPort: uint16(row.TtydPort),
		CPULimit: row.CPULimit, MemLimit: row.MemLimit,
		Container:     row.Container,
		DeployMode:    row.DeployMode,
		BarePath:      bare,
		DeployRef:     row.DeployRef,
		MountWWW:      row.DeployMode == store.XContainerDeployStatic,
		Env:           row.Env,
		DockerNetwork: a.dockerNetForClientID(row.ClientID),
		Exposure:      row.Network,
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	return a.UserProvisioner.ApplyXContainer(ctx, string(raw))
}
