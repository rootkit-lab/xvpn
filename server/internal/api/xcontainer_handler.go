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
	"github.com/rootkit-lab/xvpn/server/internal/userprovision"
)

type xcontainerJSON struct {
	ID        uint      `json:"id"`
	Name      string    `json:"name"`
	Image     string    `json:"image"`
	Status    string    `json:"status"`
	HostPort  int       `json:"host_port"`
	Network   string    `json:"network"`
	CPULimit  string    `json:"cpu_limit"`
	MemLimit  string    `json:"mem_limit"`
	URL       string    `json:"url"`
	FQDN      string    `json:"fqdn"`
	Owner     string    `json:"owner,omitempty"`
	Error     string    `json:"error,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type createXContainerRequest struct {
	Name     string `json:"name"`
	Image    string `json:"image"`
	Network  string `json:"network"`
	CPULimit string `json:"cpu_limit"`
	MemLimit string `json:"mem_limit"`
}

func (a *App) xcontainerJSON(row store.XContainer, owner string) xcontainerJSON {
	out := xcontainerJSON{
		ID: row.ID, Name: row.Name, Image: row.Image, Status: row.Status,
		HostPort: row.HostPort, Network: row.Network, CPULimit: row.CPULimit,
		MemLimit: row.MemLimit, Owner: owner, Error: row.Error,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		FQDN: store.XContainerFQDN(row.Name),
		URL:  store.XContainerURL(row.Name),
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
	adminAll := store.HasProduct(user.Role, user.Products, store.ProductContainers) ||
		user.Role == store.RoleSuperAdmin ||
		(user.Role == store.RoleAdmin && len(user.Products) == 0)
	viewer := user.Role == store.RoleViewer || user.Role == store.RoleAdmin || user.Role == store.RoleSuperAdmin
	if row.UserID != user.ID && !(adminAll || viewer) {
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
	canAll := user.Role == store.RoleSuperAdmin ||
		user.Role == store.RoleViewer ||
		(user.Role == store.RoleAdmin && (len(user.Products) == 0 || store.HasProduct(user.Role, user.Products, store.ProductContainers)))
	if !(scopeAll && canAll) {
		q = q.Where("user_id = ?", user.ID)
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
		items = append(items, a.xcontainerJSON(row, owner))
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
	c.JSON(http.StatusOK, a.xcontainerJSON(row, owner))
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

	var userCount int64
	if err := a.Store.DB.Model(&store.XContainer{}).Where("user_id = ?", user.ID).Count(&userCount).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if userCount >= store.MaxXContainersPerUser {
		c.JSON(http.StatusConflict, gin.H{"error": "teto por usuário atingido"})
		return
	}
	var total int64
	if err := a.Store.DB.Model(&store.XContainer{}).Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if total >= store.MaxXContainersTotal {
		c.JSON(http.StatusConflict, gin.H{"error": "teto global atingido"})
		return
	}

	var usedPorts []int
	if err := a.Store.DB.Model(&store.XContainer{}).Where("host_port > 0").Pluck("host_port", &usedPorts).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	port, err := provision.AllocateXContainerPort(usedPorts)
	if err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}

	row := store.XContainer{
		Name: name, UserID: user.ID, Image: image, Status: store.XContainerStarting,
		HostPort: port, Network: network, CPULimit: cpu, MemLimit: mem,
		Container: "xvpn-xc-" + name,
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
	c.JSON(http.StatusCreated, a.xcontainerJSON(row, user.Username))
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
	c.JSON(http.StatusOK, a.xcontainerJSON(row, user.Username))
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
	c.JSON(http.StatusOK, a.xcontainerJSON(row, user.Username))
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

func (a *App) applyXContainer(ctx context.Context, action string, row store.XContainer) error {
	if a.UserProvisioner == nil {
		return userprovision.ErrBinaryMissing
	}
	spec := provision.XcSpec{
		Action: action, Name: row.Name, Image: row.Image,
		HostPort: uint16(row.HostPort), CPULimit: row.CPULimit, MemLimit: row.MemLimit,
		Container: row.Container,
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	return a.UserProvisioner.ApplyXContainer(ctx, string(raw))
}
