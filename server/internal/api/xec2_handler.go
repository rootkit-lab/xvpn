package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// createXEC2InstanceRequest is the body for POST /api/v1/xec2/instances.
type createXEC2InstanceRequest struct {
	Name            string            `json:"name"`
	PlanName        string            `json:"plan_name"`
	OSType          string            `json:"os_type"`
	Hostname        string            `json:"hostname"`
	ImageID         string            `json:"image_id"`
	UserData        string            `json:"user_data"`
	SSHKeyID        *uint             `json:"ssh_key_id"`
	SecurityGroupID *uint             `json:"security_group_id"`
	DiskGB          *int              `json:"disk_gb"`
	Tags            map[string]string `json:"tags"`
}

func xec2InstanceJSON(inst store.XEC2Instance) gin.H {
	out := gin.H{
		"id":                inst.ID,
		"client_id":         inst.ClientID,
		"name":              inst.Name,
		"hostname":          inst.Hostname,
		"plan_name":         inst.PlanName,
		"vcpu":              inst.VCPU,
		"memory_mb":         inst.MemoryMB,
		"disk_gb":           inst.DiskGB,
		"os_type":           inst.OSType,
		"image_id":          inst.ImageID,
		"status":            inst.Status,
		"status_message":    inst.StatusMessage,
		"private_ip":        inst.PrivateIP,
		"public_domain":     inst.PublicDomain,
		"vpn_domain":        inst.VPNDomain,
		"ssh_key_id":        inst.SSHKeyID,
		"security_group_id": inst.SecurityGroupID,
		"user_data":         inst.UserData,
		"created_at":        inst.CreatedAt,
		"updated_at":        inst.UpdatedAt,
		"terminated_at":     inst.TerminatedAt,
	}
	if tags := decodeXEC2TagsJSON(inst.TagsJSON); len(tags) > 0 {
		out["tags"] = tags
	}
	return out
}

func decodeXEC2TagsJSON(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var tags map[string]string
	if err := json.Unmarshal([]byte(raw), &tags); err != nil || len(tags) == 0 {
		return nil
	}
	return tags
}

func encodeXEC2Tags(tags map[string]string) (string, error) {
	if len(tags) == 0 {
		return "", nil
	}
	clean := make(map[string]string, len(tags))
	for k, v := range tags {
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k == "" {
			continue
		}
		clean[k] = v
	}
	if len(clean) == 0 {
		return "", nil
	}
	b, err := json.Marshal(clean)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// ensureXEC2Networking backfills private_ip / vpn_domain for legacy rows.
func (a *App) ensureXEC2Networking(inst *store.XEC2Instance) {
	if a == nil || a.Store == nil || inst == nil || inst.ID == 0 {
		return
	}
	if strings.TrimSpace(inst.PrivateIP) != "" && strings.TrimSpace(inst.VPNDomain) != "" {
		return
	}
	updated, err := a.Store.EnsureXEC2InstanceNetworking(inst.ID)
	if err != nil || updated == nil {
		return
	}
	*inst = *updated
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
	case errors.Is(err, store.ErrXEC2IPExhausted):
		c.JSON(http.StatusConflict, gin.H{"error": "pool de IPs privados XEC2 esgotado", "code": "xec2_ip_exhausted"})
	case errors.Is(err, store.ErrXEC2UnknownPlan):
		c.JSON(http.StatusBadRequest, gin.H{"error": "plano desconhecido", "code": "xec2_unknown_plan"})
	case errors.Is(err, store.ErrXEC2UnknownImage):
		c.JSON(http.StatusBadRequest, gin.H{"error": "imagem desconhecida", "code": "xec2_unknown_image"})
	case errors.Is(err, store.ErrXEC2ImagePlanTooSmall):
		c.JSON(http.StatusBadRequest, gin.H{"error": "plano insuficiente para a imagem (Windows ≥ ec2.small)", "code": "xec2_image_plan_too_small"})
	case errors.Is(err, store.ErrXEC2InvalidName):
		c.JSON(http.StatusBadRequest, gin.H{"error": "nome inválido (ex.: my-vm)", "code": "xec2_invalid_name"})
	case errors.Is(err, store.ErrXEC2InvalidOS):
		c.JSON(http.StatusBadRequest, gin.H{"error": "SO não permitido para o plano", "code": "xec2_invalid_os"})
	case errors.Is(err, store.ErrXEC2InvalidDisk):
		c.JSON(http.StatusBadRequest, gin.H{"error": "disco root inválido para o plano/imagem", "code": "xec2_invalid_disk"})
	case errors.Is(err, store.ErrXEC2InvalidTransition):
		c.JSON(http.StatusBadRequest, gin.H{"error": "transição de estado inválida", "code": "xec2_invalid_transition"})
	case errors.Is(err, store.ErrXEC2InvalidSecurityRule):
		c.JSON(http.StatusBadRequest, gin.H{"error": "regra de security group inválida", "code": "xec2_invalid_security_rule"})
	case errors.Is(err, store.ErrXEC2RDPPublicDenied):
		c.JSON(http.StatusBadRequest, gin.H{"error": "RDP não pode abrir 0.0.0.0/0; use CIDR VPN", "code": "xec2_rdp_public_denied"})
	case errors.Is(err, store.ErrXEC2InvalidKeyPair):
		c.JSON(http.StatusBadRequest, gin.H{"error": "chave SSH inválida", "code": "xec2_invalid_key_pair"})
	case errors.Is(err, store.ErrXEC2InvalidDomain):
		c.JSON(http.StatusBadRequest, gin.H{"error": "domínio inválido", "code": "xec2_invalid_domain"})
	case errors.Is(err, store.ErrXEC2DomainForbidden):
		c.JSON(http.StatusBadRequest, gin.H{"error": "domínio incompatível com visibility", "code": "xec2_domain_forbidden"})
	case errors.Is(err, store.ErrXEC2DomainInUse):
		c.JSON(http.StatusConflict, gin.H{"error": "domínio já em uso", "code": "xec2_domain_in_use"})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "recurso não encontrado"})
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
	items := make([]gin.H, 0, len(rows))
	for i := range rows {
		a.ensureXEC2Networking(&rows[i])
		items = append(items, xec2InstanceJSON(rows[i]))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// handleCreateXEC2Instance creates a pending instance then provisions KVM
// (pending→running, or pending→error with status_message).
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
	if req.SecurityGroupID != nil && *req.SecurityGroupID > 0 {
		sg, err := a.Store.GetXEC2SecurityGroup(*req.SecurityGroupID)
		if err != nil {
			writeXEC2StoreError(c, err)
			return
		}
		if sg.ClientID != clientID {
			var user store.User
			_ = a.Store.DB.First(&user, callerUserID(c)).Error
			if !consoleSeesAllResources(user) {
				c.JSON(http.StatusNotFound, gin.H{"error": "security group não encontrado"})
				return
			}
		}
	}
	tagsJSON, err := encodeXEC2Tags(req.Tags)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "tags inválidas"})
		return
	}
	inst := &store.XEC2Instance{
		ClientID:        clientID,
		Name:            req.Name,
		PlanName:        req.PlanName,
		OSType:          req.OSType,
		Hostname:        req.Hostname,
		ImageID:         strings.TrimSpace(req.ImageID),
		UserData:        req.UserData,
		SSHKeyID:        req.SSHKeyID,
		SecurityGroupID: req.SecurityGroupID,
		TagsJSON:        tagsJSON,
		Status:          store.XEC2StatusPending,
	}
	if req.DiskGB != nil && *req.DiskGB > 0 {
		inst.DiskGB = *req.DiskGB
	}
	if err := a.Store.CreateXEC2Instance(inst); err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	updated, provErr := a.provisionXEC2ToRunning(inst)
	if updated == nil {
		writeXEC2StoreError(c, provErr)
		return
	}
	_ = a.logV1Audit(c, "xec2.create", "id="+strconv.FormatUint(uint64(inst.ID), 10)+" name="+inst.Name+" status="+updated.Status, &clientID)
	c.JSON(http.StatusCreated, xec2InstanceJSON(*updated))
}

// handleGetXEC2Instance returns one instance owned by the caller's client.
func (a *App) handleGetXEC2Instance(c *gin.Context) {
	inst, _, ok := a.loadXEC2Instance(c)
	if !ok {
		return
	}
	a.ensureXEC2Networking(&inst)
	c.JSON(http.StatusOK, xec2InstanceJSON(inst))
}

// xec2MetadataResponse is the instance metadata document for guests / operators.
type xec2MetadataResponse struct {
	InstanceID   string `json:"instance_id"`
	Hostname     string `json:"hostname"`
	Plan         string `json:"plan"`
	VCPU         int    `json:"vcpu"`
	MemoryMB     int    `json:"memory_mb"`
	DiskGB       int    `json:"disk_gb"`
	OSType       string `json:"os_type"`
	PrivateIP    string `json:"private_ip"`
	PublicDomain string `json:"public_domain"`
	VPNDomain    string `json:"vpn_domain"`
	Status       string `json:"status"`
	CreatedAt    string `json:"created_at"`
}

// handleGetXEC2Metadata returns a stable metadata object for an instance (issue #127).
func (a *App) handleGetXEC2Metadata(c *gin.Context) {
	inst, _, ok := a.loadXEC2Instance(c)
	if !ok {
		return
	}
	a.ensureXEC2Networking(&inst)
	c.JSON(http.StatusOK, xec2MetadataResponse{
		InstanceID:   strconv.FormatUint(uint64(inst.ID), 10),
		Hostname:     inst.Hostname,
		Plan:         inst.PlanName,
		VCPU:         inst.VCPU,
		MemoryMB:     inst.MemoryMB,
		DiskGB:       inst.DiskGB,
		OSType:       inst.OSType,
		PrivateIP:    inst.PrivateIP,
		PublicDomain: inst.PublicDomain,
		VPNDomain:    inst.VPNDomain,
		Status:       inst.Status,
		CreatedAt:    inst.CreatedAt.UTC().Format(time.RFC3339),
	})
}

// handleGetXEC2UserData returns the stored user-data string (raw) for an instance.
// XVDI stations are redacted: their user-data carries the single-use enroll
// token of one specific owner, and this route is visible to the whole client
// (co-members, viewers). The seed is machine-only (#175).
func (a *App) handleGetXEC2UserData(c *gin.Context) {
	inst, _, ok := a.loadXEC2Instance(c)
	if !ok {
		return
	}
	if store.IsXVDIImageID(inst.ImageID) {
		c.JSON(http.StatusOK, gin.H{
			"user_data": "",
			"encoding":  "redacted",
			"note":      "user-data de estação XVDI contém token de enroll de uso único — não é exposto",
		})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"user_data": inst.UserData,
		"encoding":  "plain",
	})
}

// handleStartXEC2Instance: stopped|pending|error → provision → running (or error).
func (a *App) handleStartXEC2Instance(c *gin.Context) {
	inst, clientID, ok := a.loadXEC2Instance(c)
	if !ok {
		return
	}
	switch inst.Status {
	case store.XEC2StatusStopped, store.XEC2StatusError:
		if err := a.Store.UpdateXEC2InstanceStatus(inst.ID, store.XEC2StatusPending); err != nil {
			writeXEC2StoreError(c, err)
			return
		}
		inst.Status = store.XEC2StatusPending
	case store.XEC2StatusPending:
		// already pending — attempt provision
	default:
		c.JSON(http.StatusBadRequest, gin.H{
			"error":  "só é possível iniciar instância pending, stopped ou error",
			"code":   "xec2_invalid_transition",
			"status": inst.Status,
		})
		return
	}
	updated, _ := a.provisionXEC2ToRunning(&inst)
	if updated == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	a.ensureXEC2Networking(updated)
	_ = a.logV1Audit(c, "xec2.start", "id="+strconv.FormatUint(uint64(inst.ID), 10)+" status="+updated.Status, &clientID)
	c.JSON(http.StatusOK, xec2InstanceJSON(*updated))
}

// handleStopXEC2Instance: running→stopping→stopped (+ libvirt shutdown best-effort).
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
	_ = a.xec2Driver().Stop(inst.Name)
	if err := a.Store.UpdateXEC2InstanceStatus(inst.ID, store.XEC2StatusStopped); err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	a.applyXEC2SecurityGroupsBestEffort(c.Request.Context(), "instance-stop")
	updated, err := a.Store.GetXEC2Instance(inst.ID)
	if err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	_ = a.logV1Audit(c, "xec2.stop", "id="+strconv.FormatUint(uint64(inst.ID), 10), &clientID)
	c.JSON(http.StatusOK, xec2InstanceJSON(*updated))
}

// handleRebootXEC2Instance issues libvirt reboot when status is running.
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
	if err := a.xec2Driver().Reboot(inst.Name); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{
			"error": "falha ao reiniciar guest no libvirt",
			"code":  "xec2_reboot_failed",
		})
		return
	}
	_ = a.logV1Audit(c, "xec2.reboot", "id="+strconv.FormatUint(uint64(inst.ID), 10), &clientID)
	c.JSON(http.StatusOK, xec2InstanceJSON(inst))
}

type attachXEC2DomainRequest struct {
	Visibility string `json:"visibility"`
	Domain     string `json:"domain"`
}

type detachXEC2DomainRequest struct {
	Visibility string `json:"visibility"`
}

// handleAttachXEC2Domain attaches a public or vpn domain to an instance (issue #124).
func (a *App) handleAttachXEC2Domain(c *gin.Context) {
	inst, clientID, ok := a.loadXEC2Instance(c)
	if !ok {
		return
	}
	var req attachXEC2DomainRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "JSON inválido"})
		return
	}
	updated, err := a.Store.AttachXEC2Domain(inst.ID, clientID, req.Visibility, req.Domain)
	if err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	_ = a.logV1Audit(c, "xec2.domain.attach",
		"id="+strconv.FormatUint(uint64(inst.ID), 10)+" vis="+req.Visibility+" domain="+req.Domain,
		&clientID)
	c.JSON(http.StatusOK, xec2InstanceJSON(*updated))
}

// handleDetachXEC2Domain clears a public or vpn domain from an instance (issue #124).
func (a *App) handleDetachXEC2Domain(c *gin.Context) {
	inst, clientID, ok := a.loadXEC2Instance(c)
	if !ok {
		return
	}
	var req detachXEC2DomainRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "JSON inválido"})
		return
	}
	updated, err := a.Store.DetachXEC2Domain(inst.ID, clientID, req.Visibility)
	if err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	_ = a.logV1Audit(c, "xec2.domain.detach",
		"id="+strconv.FormatUint(uint64(inst.ID), 10)+" vis="+req.Visibility, &clientID)
	c.JSON(http.StatusOK, xec2InstanceJSON(*updated))
}

// handleTerminateXEC2Instance terminates via store + best-effort libvirt destroy.
func (a *App) handleTerminateXEC2Instance(c *gin.Context) {
	inst, clientID, ok := a.loadXEC2Instance(c)
	if !ok {
		return
	}
	_ = a.xec2Driver().Destroy(inst.Name)
	if err := a.Store.TerminateXEC2Instance(inst.ID); err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	a.applyXEC2SecurityGroupsBestEffort(c.Request.Context(), "instance-terminate")
	updated, err := a.Store.GetXEC2Instance(inst.ID)
	if err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	_ = a.logV1Audit(c, "xec2.terminate", "id="+strconv.FormatUint(uint64(inst.ID), 10), &clientID)
	c.JSON(http.StatusOK, xec2InstanceJSON(*updated))
}

// handleListXEC2Images returns the built-in AMI catalog (Ubuntu/Kali/Win/CHR/…).
func (a *App) handleListXEC2Images(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"items": store.ListXEC2Images()})
}

type createXEC2SecurityGroupRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type addXEC2SecurityRuleRequest struct {
	Direction    string `json:"direction"`
	Protocol     string `json:"protocol"`
	PortRangeMin int    `json:"port_range_min"`
	PortRangeMax int    `json:"port_range_max"`
	CIDR         string `json:"cidr"`
	Description  string `json:"description"`
}

type createXEC2KeyPairRequest struct {
	Name      string `json:"name"`
	PublicKey string `json:"public_key,omitempty"`
	KeyType   string `json:"key_type,omitempty"`
	Format    string `json:"format,omitempty"`
}

// handleListXEC2SecurityGroups lists SGs for the caller's client (default-deny empty rules).
func (a *App) handleListXEC2SecurityGroups(c *gin.Context) {
	clientID, ok := a.resolveXEC2ClientID(c)
	if !ok {
		return
	}
	rows, err := a.Store.ListXEC2SecurityGroups(clientID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": rows})
}

// handleCreateXEC2SecurityGroup creates an empty (default-deny) security group.
func (a *App) handleCreateXEC2SecurityGroup(c *gin.Context) {
	clientID, ok := a.resolveXEC2ClientID(c)
	if !ok {
		return
	}
	var req createXEC2SecurityGroupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "JSON inválido"})
		return
	}
	sg := &store.XEC2SecurityGroup{
		ClientID:    clientID,
		Name:        req.Name,
		Description: req.Description,
	}
	if err := a.Store.CreateXEC2SecurityGroup(sg); err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	_ = a.logV1Audit(c, "xec2.sg.create", "id="+strconv.FormatUint(uint64(sg.ID), 10)+" name="+sg.Name, &clientID)
	c.JSON(http.StatusCreated, sg)
}

// handleAddXEC2SecurityRule appends a rule to a security group owned by the client.
func (a *App) handleAddXEC2SecurityRule(c *gin.Context) {
	clientID, ok := a.resolveXEC2ClientID(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}
	sg, err := a.Store.GetXEC2SecurityGroup(uint(id))
	if err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	var user store.User
	_ = a.Store.DB.First(&user, callerUserID(c)).Error
	if sg.ClientID != clientID && !consoleSeesAllResources(user) {
		c.JSON(http.StatusNotFound, gin.H{"error": "security group não encontrado"})
		return
	}
	var req addXEC2SecurityRuleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "JSON inválido"})
		return
	}
	rule := &store.XEC2SecurityRule{
		SecurityGroupID: sg.ID,
		Direction:       req.Direction,
		Protocol:        req.Protocol,
		PortRangeMin:    req.PortRangeMin,
		PortRangeMax:    req.PortRangeMax,
		CIDR:            req.CIDR,
		Description:     req.Description,
	}
	if err := a.Store.AddXEC2SecurityRule(rule); err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	a.applyXEC2SecurityGroupsBestEffort(c.Request.Context(), "sg-rule-add")
	_ = a.logV1Audit(c, "xec2.sg.rule.add",
		"sg="+strconv.FormatUint(uint64(sg.ID), 10)+" rule="+strconv.FormatUint(uint64(rule.ID), 10), &clientID)
	c.JSON(http.StatusCreated, rule)
}

type attachXEC2SecurityGroupRequest struct {
	SecurityGroupID *uint `json:"security_group_id"`
}

// handleAttachXEC2SecurityGroup sets security_group_id on an instance and reapplies nft.
func (a *App) handleAttachXEC2SecurityGroup(c *gin.Context) {
	inst, clientID, ok := a.loadXEC2Instance(c)
	if !ok {
		return
	}
	var req attachXEC2SecurityGroupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "JSON inválido"})
		return
	}
	if req.SecurityGroupID != nil && *req.SecurityGroupID > 0 {
		sg, err := a.Store.GetXEC2SecurityGroup(*req.SecurityGroupID)
		if err != nil {
			writeXEC2StoreError(c, err)
			return
		}
		var user store.User
		_ = a.Store.DB.First(&user, callerUserID(c)).Error
		if sg.ClientID != clientID && !consoleSeesAllResources(user) {
			c.JSON(http.StatusNotFound, gin.H{"error": "security group não encontrado"})
			return
		}
	}
	if err := a.Store.UpdateXEC2InstanceSecurityGroupID(inst.ID, req.SecurityGroupID); err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	a.applyXEC2SecurityGroupsBestEffort(c.Request.Context(), "sg-attach")
	updated, err := a.Store.GetXEC2Instance(inst.ID)
	if err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	sgAudit := "nil"
	if req.SecurityGroupID != nil {
		sgAudit = strconv.FormatUint(uint64(*req.SecurityGroupID), 10)
	}
	_ = a.logV1Audit(c, "xec2.sg.attach",
		"id="+strconv.FormatUint(uint64(inst.ID), 10)+" sg="+sgAudit, &clientID)
	c.JSON(http.StatusOK, xec2InstanceJSON(*updated))
}

// handleListXEC2KeyPairs lists SSH key pairs for the caller's client.
func (a *App) handleListXEC2KeyPairs(c *gin.Context) {
	clientID, ok := a.resolveXEC2ClientID(c)
	if !ok {
		return
	}
	rows, err := a.Store.ListXEC2KeyPairs(clientID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": rows})
}

// handleCreateXEC2KeyPair registers an OpenSSH public key (import) or generates a new pair.
func (a *App) handleCreateXEC2KeyPair(c *gin.Context) {
	clientID, ok := a.resolveXEC2ClientID(c)
	if !ok {
		return
	}
	var req createXEC2KeyPairRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "JSON inválido"})
		return
	}
	pubKey := strings.TrimSpace(req.PublicKey)
	var privateKey []byte
	var privFormat, privExt string

	if pubKey == "" {
		gen, err := generateSSHKeyPair(req.KeyType, req.Name, req.Format)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		pubKey = gen.PublicKey
		privateKey = gen.PrivateKey
		privFormat = gen.PrivateKeyFormat
		privExt = gen.PrivateKeyFileExt
	}

	kp := &store.XEC2KeyPair{
		ClientID:  clientID,
		Name:      req.Name,
		PublicKey: pubKey,
	}
	if err := a.Store.CreateXEC2KeyPair(kp); err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	_ = a.logV1Audit(c, "xec2.keypair.create",
		"id="+strconv.FormatUint(uint64(kp.ID), 10)+" fp="+kp.Fingerprint+" generated="+strconv.FormatBool(len(privateKey) > 0), &clientID)

	resp := gin.H{
		"id":          kp.ID,
		"client_id":   kp.ClientID,
		"name":        kp.Name,
		"fingerprint": kp.Fingerprint,
		"public_key":  kp.PublicKey,
		"created_at":  kp.CreatedAt,
	}
	if len(privateKey) > 0 {
		resp["private_key"] = string(privateKey)
		resp["private_key_format"] = privFormat
		resp["private_key_file_ext"] = privExt
	}
	c.JSON(http.StatusCreated, resp)
}

func (a *App) handleDeleteXEC2KeyPair(c *gin.Context) {
	clientID, ok := a.resolveXEC2ClientID(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}
	kp, err := a.Store.GetXEC2KeyPair(uint(id))
	if err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	if kp.ClientID != clientID {
		var user store.User
		_ = a.Store.DB.First(&user, callerUserID(c)).Error
		if !consoleSeesAllResources(user) {
			c.JSON(http.StatusNotFound, gin.H{"error": "key pair não encontrada"})
			return
		}
	}
	if err := a.Store.DeleteXEC2KeyPair(kp.ID); err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	_ = a.logV1Audit(c, "xec2.keypair.delete", "id="+strconv.FormatUint(uint64(kp.ID), 10), &clientID)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
