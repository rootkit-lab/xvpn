package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// createXEC2InstanceRequest is the body for POST /api/v1/xec2/instances.
type createXEC2InstanceRequest struct {
	Name     string `json:"name"`
	PlanName string `json:"plan_name"`
	OSType   string `json:"os_type"`
	Hostname string `json:"hostname"`
	ImageID  string `json:"image_id"`
	UserData string `json:"user_data"`
	SSHKeyID *uint  `json:"ssh_key_id"`
}

func xec2InstanceJSON(inst store.XEC2Instance) store.XEC2Instance {
	return inst
}

func (a *App) resolveXEC2ClientID(c *gin.Context) (uint, bool) {
	client, err := store.ResolveClientForUser(a.Store.DB, callerUserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return 0, false
	}
	return client.ID, true
}

func (a *App) loadXEC2Instance(c *gin.Context) (store.XEC2Instance, uint, bool) {
	id, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return store.XEC2Instance{}, 0, false
	}
	clientID, ok := a.resolveXEC2ClientID(c)
	if !ok {
		return store.XEC2Instance{}, 0, false
	}
	inst, err := a.Store.GetXEC2Instance(uint(id))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "instância não encontrada"})
			return store.XEC2Instance{}, clientID, false
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return store.XEC2Instance{}, clientID, false
	}
	var user store.User
	_ = a.Store.DB.First(&user, callerUserID(c)).Error
	if inst.ClientID != clientID && !consoleSeesAllResources(user) {
		c.JSON(http.StatusNotFound, gin.H{"error": "instância não encontrada"})
		return store.XEC2Instance{}, clientID, false
	}
	return *inst, clientID, true
}

func writeXEC2StoreError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, store.ErrXEC2QuotaExceeded):
		c.JSON(http.StatusForbidden, gin.H{"error": "quota do host esgotada", "code": "xec2_quota_exceeded"})
	case errors.Is(err, store.ErrXEC2UnknownPlan):
		c.JSON(http.StatusBadRequest, gin.H{"error": "plano desconhecido", "code": "xec2_unknown_plan"})
	case errors.Is(err, store.ErrXEC2InvalidName):
		c.JSON(http.StatusBadRequest, gin.H{"error": "nome inválido (ex.: my-vm)", "code": "xec2_invalid_name"})
	case errors.Is(err, store.ErrXEC2InvalidOS):
		c.JSON(http.StatusBadRequest, gin.H{"error": "SO não permitido para o plano", "code": "xec2_invalid_os"})
	case errors.Is(err, store.ErrXEC2InvalidTransition):
		c.JSON(http.StatusBadRequest, gin.H{"error": "transição de estado inválida", "code": "xec2_invalid_transition"})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "instância não encontrada"})
	default:
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			c.JSON(http.StatusConflict, gin.H{"error": "nome já existe"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
	}
}

// handleListXEC2Plans returns the SKU catalog (ec2.nano … ec2.large).
func (a *App) handleListXEC2Plans(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"items":         store.ListXEC2Plans(),
		"host":          store.XEC2HostHostname,
		"max_vcpu":      store.XEC2HostMaxVCPU,
		"max_memory_mb": store.XEC2HostMaxMemoryMB,
		"max_disk_gb":   store.XEC2HostMaxDiskGB,
	})
}

// handleListXEC2Instances lists instances for the caller's client.
func (a *App) handleListXEC2Instances(c *gin.Context) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return
	}
	clientID, ok := a.resolveXEC2ClientID(c)
	if !ok {
		return
	}
	scopeAll := c.Query("scope") == "all" && consoleSeesAllResources(user)
	var rows []store.XEC2Instance
	var err error
	if scopeAll {
		err = a.Store.DB.Order("id DESC").Find(&rows).Error
	} else {
		rows, err = a.Store.ListXEC2Instances(clientID)
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]store.XEC2Instance, 0, len(rows))
	for _, row := range rows {
		items = append(items, xec2InstanceJSON(row))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// handleCreateXEC2Instance creates a pending instance (quota + plan/OS validated in store).
func (a *App) handleCreateXEC2Instance(c *gin.Context) {
	clientID, ok := a.resolveXEC2ClientID(c)
	if !ok {
		return
	}
	var req createXEC2InstanceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "JSON inválido"})
		return
	}
	inst := &store.XEC2Instance{
		ClientID: clientID,
		Name:     req.Name,
		PlanName: req.PlanName,
		OSType:   req.OSType,
		Hostname: req.Hostname,
		ImageID:  strings.TrimSpace(req.ImageID),
		UserData: req.UserData,
		SSHKeyID: req.SSHKeyID,
		Status:   store.XEC2StatusPending,
	}
	if err := a.Store.CreateXEC2Instance(inst); err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	_ = a.logV1Audit(c, "xec2.create", "id="+strconv.FormatUint(uint64(inst.ID), 10)+" name="+inst.Name, &clientID)
	c.JSON(http.StatusCreated, xec2InstanceJSON(*inst))
}

// handleGetXEC2Instance returns one instance owned by the caller's client.
func (a *App) handleGetXEC2Instance(c *gin.Context) {
	inst, _, ok := a.loadXEC2Instance(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, xec2InstanceJSON(inst))
}

// handleStartXEC2Instance: stopped→pending→running (or pending→running).
func (a *App) handleStartXEC2Instance(c *gin.Context) {
	inst, clientID, ok := a.loadXEC2Instance(c)
	if !ok {
		return
	}
	switch inst.Status {
	case store.XEC2StatusStopped:
		if err := a.Store.UpdateXEC2InstanceStatus(inst.ID, store.XEC2StatusPending); err != nil {
			writeXEC2StoreError(c, err)
			return
		}
		if err := a.Store.UpdateXEC2InstanceStatus(inst.ID, store.XEC2StatusRunning); err != nil {
			writeXEC2StoreError(c, err)
			return
		}
	case store.XEC2StatusPending:
		if err := a.Store.UpdateXEC2InstanceStatus(inst.ID, store.XEC2StatusRunning); err != nil {
			writeXEC2StoreError(c, err)
			return
		}
	default:
		c.JSON(http.StatusBadRequest, gin.H{
			"error":  "só é possível iniciar instância pending ou stopped",
			"code":   "xec2_invalid_transition",
			"status": inst.Status,
		})
		return
	}
	updated, err := a.Store.GetXEC2Instance(inst.ID)
	if err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	_ = a.logV1Audit(c, "xec2.start", "id="+strconv.FormatUint(uint64(inst.ID), 10), &clientID)
	c.JSON(http.StatusOK, xec2InstanceJSON(*updated))
}

// handleStopXEC2Instance: running→stopping→stopped.
func (a *App) handleStopXEC2Instance(c *gin.Context) {
	inst, clientID, ok := a.loadXEC2Instance(c)
	if !ok {
		return
	}
	if inst.Status != store.XEC2StatusRunning {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":  "só é possível parar instância running",
			"code":   "xec2_invalid_transition",
			"status": inst.Status,
		})
		return
	}
	if err := a.Store.UpdateXEC2InstanceStatus(inst.ID, store.XEC2StatusStopping); err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	if err := a.Store.UpdateXEC2InstanceStatus(inst.ID, store.XEC2StatusStopped); err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	updated, err := a.Store.GetXEC2Instance(inst.ID)
	if err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	_ = a.logV1Audit(c, "xec2.stop", "id="+strconv.FormatUint(uint64(inst.ID), 10), &clientID)
	c.JSON(http.StatusOK, xec2InstanceJSON(*updated))
}

// handleRebootXEC2Instance acknowledges reboot when status is running (data-layer stub).
func (a *App) handleRebootXEC2Instance(c *gin.Context) {
	inst, clientID, ok := a.loadXEC2Instance(c)
	if !ok {
		return
	}
	if inst.Status != store.XEC2StatusRunning {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":  "só é possível reiniciar instância running",
			"code":   "xec2_invalid_transition",
			"status": inst.Status,
		})
		return
	}
	_ = a.logV1Audit(c, "xec2.reboot", "id="+strconv.FormatUint(uint64(inst.ID), 10), &clientID)
	c.JSON(http.StatusOK, xec2InstanceJSON(inst))
}

// handleTerminateXEC2Instance terminates via store.TerminateXEC2Instance.
func (a *App) handleTerminateXEC2Instance(c *gin.Context) {
	inst, clientID, ok := a.loadXEC2Instance(c)
	if !ok {
		return
	}
	if err := a.Store.TerminateXEC2Instance(inst.ID); err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	updated, err := a.Store.GetXEC2Instance(inst.ID)
	if err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	_ = a.logV1Audit(c, "xec2.terminate", "id="+strconv.FormatUint(uint64(inst.ID), 10), &clientID)
	c.JSON(http.StatusOK, xec2InstanceJSON(*updated))
}
