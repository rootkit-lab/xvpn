package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/auth"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// XVDI control plane (issue #175 · epic #173) — managed cloud desktops.
// A workspace is an XEC2 instance from a `ami-xvdi-*` golden image bound to an
// IAM user. Lifecycle delegates to the XEC2 driver; XVDI only orchestrates.

// xvdiEnrollInviteTTL is the fallback window for the first-boot enroll token
// when the panel has no invite TTL configured. Short on purpose: the token is
// single-use and only has to survive one boot.
const xvdiEnrollInviteTTL = 30 * time.Minute

type createXVDIWorkspaceRequest struct {
	Name     string `json:"name"`
	ImageID  string `json:"image_id"`
	PlanName string `json:"plan_name"`
	// OwnerUserID lets an operator provision a workspace for another user.
	// Ignored for non-operators (always the caller).
	OwnerUserID uint `json:"owner_user_id"`
}

func xvdiWorkspaceJSON(ws store.XVDIWorkspace, inst *store.XEC2Instance) gin.H {
	out := gin.H{
		"id":            ws.ID,
		"client_id":     ws.ClientID,
		"owner_user_id": ws.OwnerUserID,
		"name":          ws.Name,
		"instance_id":   ws.InstanceID,
		"image_id":      ws.ImageID,
		"plan_name":     ws.PlanName,
		"created_at":    ws.CreatedAt,
		"updated_at":    ws.UpdatedAt,
		"terminated_at": ws.TerminatedAt,
	}
	if inst != nil {
		out["status"] = inst.Status
		out["status_message"] = inst.StatusMessage
		out["private_ip"] = inst.PrivateIP
		out["vpn_domain"] = inst.VPNDomain
		out["os_type"] = inst.OSType
	}
	return out
}

func writeXVDIStoreError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, store.ErrXVDIInvalidName):
		c.JSON(http.StatusBadRequest, gin.H{"error": "nome inválido (ex.: ws-ana)", "code": "xvdi_invalid_name"})
	case errors.Is(err, store.ErrXVDIInvalidImage):
		c.JSON(http.StatusBadRequest, gin.H{"error": "imagem não é uma golden image XVDI (ami-xvdi-*)", "code": "xvdi_invalid_image"})
	case errors.Is(err, store.ErrXVDIWorkspaceNotFound), errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "estação não encontrada", "code": "xvdi_workspace_not_found"})
	default:
		writeXEC2StoreError(c, err)
	}
}

// xvdiCaller resolves the caller's user row + client, enforcing the XVDI gate:
// super_admin/admin always pass; everyone else needs the `xvdi` entitlement.
func (a *App) xvdiCaller(c *gin.Context) (store.User, uint, bool) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return store.User{}, 0, false
	}
	clientID, ok := a.resolveXEC2ClientID(c)
	if !ok {
		return store.User{}, 0, false
	}
	if !store.XVDIEntitled(a.Store.DB, user.Role, clientID) {
		c.JSON(http.StatusForbidden, gin.H{
			"error": "sem acesso ao XVDI — requer papel de operador ou entitlement xvdi no plano",
			"code":  "xvdi_not_entitled",
		})
		return store.User{}, 0, false
	}
	return user, clientID, true
}

// loadXVDIWorkspace loads a workspace visible to the caller: its owner, or an
// operator (consoleSeesAllResources). Co-members never see another user's
// station — a station is personal.
func (a *App) loadXVDIWorkspace(c *gin.Context) (store.XVDIWorkspace, store.User, bool) {
	user, _, ok := a.xvdiCaller(c)
	if !ok {
		return store.XVDIWorkspace{}, store.User{}, false
	}
	id, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return store.XVDIWorkspace{}, user, false
	}
	ws, err := a.Store.GetXVDIWorkspace(uint(id))
	if err != nil {
		writeXVDIStoreError(c, err)
		return store.XVDIWorkspace{}, user, false
	}
	if ws.OwnerUserID != user.ID && !consoleSeesAllResources(user) {
		c.JSON(http.StatusNotFound, gin.H{"error": "estação não encontrada", "code": "xvdi_workspace_not_found"})
		return store.XVDIWorkspace{}, user, false
	}
	return *ws, user, true
}

// xvdiConsoleAllowed restringe a consola de uma estação XVDI ao seu dono (ou a
// um operador). As consolas do XEC2 são escopadas ao cliente, mas uma estação é
// pessoal — sem isto, um co-membro do mesmo cliente podia abrir o VNC do
// desktop de outro utilizador enumerando ids de instância (#175).
//
// Instância de imagem XVDI sem workspace associado (criada directamente pela
// API do XEC2) mantém o escopo de cliente do XEC2 — não há dono a proteger.
func (a *App) xvdiConsoleAllowed(user store.User, inst *store.XEC2Instance) bool {
	if inst == nil || !store.IsXVDIImageID(inst.ImageID) {
		return true
	}
	if consoleSeesAllResources(user) {
		return true
	}
	ws, err := a.Store.GetXVDIWorkspaceByInstance(inst.ID)
	if err != nil || ws == nil {
		return true
	}
	return ws.OwnerUserID == user.ID
}

func (a *App) xvdiInstance(ws store.XVDIWorkspace) *store.XEC2Instance {
	inst, err := a.Store.GetXEC2Instance(ws.InstanceID)
	if err != nil {
		return nil
	}
	a.ensureXEC2Networking(inst)
	return inst
}

// handleListXVDIWorkspaces lists the caller's stations (operators: ?scope=all).
func (a *App) handleListXVDIWorkspaces(c *gin.Context) {
	user, _, ok := a.xvdiCaller(c)
	if !ok {
		return
	}
	var rows []store.XVDIWorkspace
	var err error
	if c.Query("scope") == "all" && consoleSeesAllResources(user) {
		rows, err = a.Store.ListAllXVDIWorkspaces()
	} else {
		rows, err = a.Store.ListXVDIWorkspacesForOwner(user.ID)
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]gin.H, 0, len(rows))
	for i := range rows {
		items = append(items, xvdiWorkspaceJSON(rows[i], a.xvdiInstance(rows[i])))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// handleGetXVDIWorkspace returns one station.
func (a *App) handleGetXVDIWorkspace(c *gin.Context) {
	ws, _, ok := a.loadXVDIWorkspace(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, xvdiWorkspaceJSON(ws, a.xvdiInstance(ws)))
}

// handleCreateXVDIWorkspace provisions a station from a golden image: mints a
// single-use enroll invite for the owner, seeds it via cloud-init user-data and
// boots the guest. The WireGuard private key is generated inside the guest.
func (a *App) handleCreateXVDIWorkspace(c *gin.Context) {
	user, clientID, ok := a.xvdiCaller(c)
	if !ok {
		return
	}
	var req createXVDIWorkspaceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "JSON inválido"})
		return
	}
	ownerID := user.ID
	if req.OwnerUserID != 0 && req.OwnerUserID != user.ID {
		if !consoleSeesAllResources(user) {
			c.JSON(http.StatusForbidden, gin.H{"error": "só operadores criam estação para outro utilizador", "code": "xvdi_forbidden_owner"})
			return
		}
		var owner store.User
		if err := a.Store.DB.First(&owner, req.OwnerUserID).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "utilizador dono não encontrado"})
			return
		}
		ownerID = owner.ID
	}

	img, err := store.ValidateXVDIImage(req.ImageID)
	if err != nil {
		writeXVDIStoreError(c, err)
		return
	}
	planName := strings.TrimSpace(req.PlanName)
	if planName == "" {
		planName = store.XVDIDefaultPlan
	}

	lim, entitled := store.PlanLimitForClient(a.Store.DB, user.Role, clientID, store.EntitlementXVDI)
	used, qErr := store.CountActiveXVDIWorkspaces(a.Store.DB, clientID)
	if qErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if err := store.AssertQuota(lim, entitled, used); err != nil {
		payload := store.QuotaExceededJSON(store.EntitlementXVDI)
		payload["used"] = used
		payload["limit"] = lim
		c.JSON(http.StatusConflict, payload)
		return
	}

	// Single-use enroll token for the owner — consumed by xvdi-enroll.service.
	invite, err := a.createXVDIEnrollInvite(ownerID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro gerando convite de enroll"})
		return
	}
	userData, err := xvdiEnrollUserData(auth.PanelOrigin, invite.Token)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro compondo cloud-init"})
		return
	}

	inst := &store.XEC2Instance{
		ClientID: clientID,
		Name:     req.Name,
		PlanName: planName,
		OSType:   img.OSType,
		ImageID:  img.ImageID,
		UserData: userData,
		Status:   store.XEC2StatusPending,
	}
	if err := a.Store.CreateXEC2Instance(inst); err != nil {
		writeXVDIStoreError(c, err)
		return
	}
	ws := &store.XVDIWorkspace{
		ClientID:    clientID,
		OwnerUserID: ownerID,
		Name:        inst.Name,
		InstanceID:  inst.ID,
		ImageID:     img.ImageID,
		PlanName:    inst.PlanName,
	}
	if err := a.Store.CreateXVDIWorkspace(ws); err != nil {
		writeXVDIStoreError(c, err)
		return
	}
	updated, provErr := a.provisionXEC2ToRunning(inst)
	if updated == nil {
		writeXVDIStoreError(c, provErr)
		return
	}
	// Never log the invite token (go-backend.mdc) — only that one was issued.
	_ = a.logV1Audit(c, "xvdi.workspace.create",
		fmt.Sprintf("id=%d name=%s owner=%d instance=%d status=%s", ws.ID, ws.Name, ownerID, inst.ID, updated.Status),
		&clientID)
	c.JSON(http.StatusCreated, xvdiWorkspaceJSON(*ws, updated))
}

// createXVDIEnrollInvite mints a short-lived, single-use enroll token.
func (a *App) createXVDIEnrollInvite(ownerUserID uint) (store.InviteToken, error) {
	token, err := generateInviteToken()
	if err != nil {
		return store.InviteToken{}, err
	}
	ttl := xvdiEnrollInviteTTL
	if a.Config != nil && a.Config.InviteTokenTTLMinutes > 0 {
		ttl = time.Duration(a.Config.InviteTokenTTLMinutes) * time.Minute
	}
	invite := store.InviteToken{
		UserID:    ownerUserID,
		Token:     token,
		ExpiresAt: time.Now().Add(ttl),
	}
	if err := a.Store.DB.Create(&invite).Error; err != nil {
		return store.InviteToken{}, err
	}
	return invite, nil
}

// xvdiEnrollUserData renders the NoCloud user-data that seeds the first-boot
// enroll. The golden image (#174) ships xvdi-enroll.service, which reads these
// files and enrols the guest — generating the WireGuard key locally.
func xvdiEnrollUserData(portalURL, inviteToken string) (string, error) {
	if !isSafeYAMLScalar(portalURL) || !isSafeYAMLScalar(inviteToken) {
		return "", fmt.Errorf("xvdi: unsafe enroll seed value")
	}
	var b strings.Builder
	b.WriteString("#cloud-config\n")
	b.WriteString("write_files:\n")
	b.WriteString("  - path: /etc/xvpn-enroll/url\n")
	b.WriteString("    permissions: '0600'\n")
	b.WriteString("    content: \"" + portalURL + "\"\n")
	b.WriteString("  - path: /etc/xvpn-enroll/invite\n")
	b.WriteString("    permissions: '0600'\n")
	b.WriteString("    content: \"" + inviteToken + "\"\n")
	b.WriteString("runcmd:\n")
	b.WriteString("  - [ systemctl, start, xvdi-enroll.service ]\n")
	return b.String(), nil
}

// isSafeYAMLScalar keeps injected values inside a double-quoted YAML scalar.
func isSafeYAMLScalar(s string) bool {
	if strings.TrimSpace(s) == "" || len(s) > 512 {
		return false
	}
	return !strings.ContainsAny(s, "\"\\\n\r\t")
}

// handleStartXVDIWorkspace boots a stopped station (delegates to XEC2).
func (a *App) handleStartXVDIWorkspace(c *gin.Context) {
	ws, _, ok := a.loadXVDIWorkspace(c)
	if !ok {
		return
	}
	inst := a.xvdiInstance(ws)
	if inst == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "instância da estação não encontrada"})
		return
	}
	switch inst.Status {
	case store.XEC2StatusStopped, store.XEC2StatusError:
		if err := a.Store.UpdateXEC2InstanceStatus(inst.ID, store.XEC2StatusPending); err != nil {
			writeXVDIStoreError(c, err)
			return
		}
		inst.Status = store.XEC2StatusPending
	case store.XEC2StatusPending:
		// already pending — attempt provision
	default:
		c.JSON(http.StatusBadRequest, gin.H{
			"error":  "só é possível iniciar estação pending, stopped ou error",
			"code":   "xec2_invalid_transition",
			"status": inst.Status,
		})
		return
	}
	updated, _ := a.provisionXEC2ToRunning(inst)
	if updated == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.logV1Audit(c, "xvdi.workspace.start", fmt.Sprintf("id=%d status=%s", ws.ID, updated.Status), &ws.ClientID)
	c.JSON(http.StatusOK, xvdiWorkspaceJSON(ws, updated))
}

// handleStopXVDIWorkspace shuts the station down (delegates to XEC2).
func (a *App) handleStopXVDIWorkspace(c *gin.Context) {
	ws, _, ok := a.loadXVDIWorkspace(c)
	if !ok {
		return
	}
	inst := a.xvdiInstance(ws)
	if inst == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "instância da estação não encontrada"})
		return
	}
	if inst.Status != store.XEC2StatusRunning {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":  "só é possível parar estação running",
			"code":   "xec2_invalid_transition",
			"status": inst.Status,
		})
		return
	}
	if err := a.Store.UpdateXEC2InstanceStatus(inst.ID, store.XEC2StatusStopping); err != nil {
		writeXVDIStoreError(c, err)
		return
	}
	_ = a.xec2Driver().Stop(inst.Name)
	if err := a.Store.UpdateXEC2InstanceStatus(inst.ID, store.XEC2StatusStopped); err != nil {
		writeXVDIStoreError(c, err)
		return
	}
	_ = a.logV1Audit(c, "xvdi.workspace.stop", fmt.Sprintf("id=%d", ws.ID), &ws.ClientID)
	c.JSON(http.StatusOK, xvdiWorkspaceJSON(ws, a.xvdiInstance(ws)))
}

// handleRebootXVDIWorkspace reboots a running station.
func (a *App) handleRebootXVDIWorkspace(c *gin.Context) {
	ws, _, ok := a.loadXVDIWorkspace(c)
	if !ok {
		return
	}
	inst := a.xvdiInstance(ws)
	if inst == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "instância da estação não encontrada"})
		return
	}
	if inst.Status != store.XEC2StatusRunning {
		c.JSON(http.StatusBadRequest, gin.H{
			"error":  "só é possível reiniciar estação running",
			"code":   "xec2_invalid_transition",
			"status": inst.Status,
		})
		return
	}
	if err := a.xec2Driver().Reboot(inst.Name); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "falha ao reiniciar guest no libvirt", "code": "xec2_reboot_failed"})
		return
	}
	_ = a.logV1Audit(c, "xvdi.workspace.reboot", fmt.Sprintf("id=%d", ws.ID), &ws.ClientID)
	c.JSON(http.StatusOK, xvdiWorkspaceJSON(ws, inst))
}

// handleTerminateXVDIWorkspace destroys the guest and closes the workspace.
func (a *App) handleTerminateXVDIWorkspace(c *gin.Context) {
	ws, _, ok := a.loadXVDIWorkspace(c)
	if !ok {
		return
	}
	inst := a.xvdiInstance(ws)
	if inst != nil {
		_ = a.xec2Driver().Destroy(inst.Name)
		if err := a.Store.TerminateXEC2Instance(inst.ID); err != nil {
			writeXVDIStoreError(c, err)
			return
		}
	}
	if err := a.Store.MarkXVDIWorkspaceTerminated(ws.ID); err != nil {
		writeXVDIStoreError(c, err)
		return
	}
	_ = a.logV1Audit(c, "xvdi.workspace.terminate", fmt.Sprintf("id=%d", ws.ID), &ws.ClientID)
	updated, _ := a.Store.GetXVDIWorkspace(ws.ID)
	if updated == nil {
		updated = &ws
	}
	c.JSON(http.StatusOK, xvdiWorkspaceJSON(*updated, a.xvdiInstance(*updated)))
}

// xvdiConnectInfo is the 1-click connect contract for the portal/console.
type xvdiConnectInfo struct {
	WorkspaceID uint   `json:"workspace_id"`
	InstanceID  uint   `json:"instance_id"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	Method      string `json:"method"` // vnc | rdp
	Available   bool   `json:"available"`
	VNCWSPath   string `json:"vnc_ws_path,omitempty"`
	RDPHost     string `json:"rdp_host,omitempty"`
	RDPPort     int    `json:"rdp_port,omitempty"`
	Note        string `json:"note"`
}

// handleXVDIWorkspaceConnect resolves how to reach the station. Always over the
// VPN: VNC is proxied by the authenticated WS (host bind stays on 127.0.0.1),
// RDP is reachable only from the VPN CIDR — never a public port.
func (a *App) handleXVDIWorkspaceConnect(c *gin.Context) {
	ws, _, ok := a.loadXVDIWorkspace(c)
	if !ok {
		return
	}
	inst := a.xvdiInstance(ws)
	if inst == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "instância da estação não encontrada"})
		return
	}
	info := xvdiConnectInfo{
		WorkspaceID: ws.ID,
		InstanceID:  inst.ID,
		Name:        ws.Name,
		Status:      inst.Status,
		Available:   inst.Status == store.XEC2StatusRunning,
	}
	if strings.EqualFold(inst.OSType, store.XEC2OSWindows) {
		host := strings.TrimSpace(inst.VPNDomain)
		if host == "" {
			host = strings.TrimSpace(inst.PrivateIP)
		}
		info.Method = "rdp"
		info.RDPHost = host
		info.RDPPort = 3389
		info.Note = "RDP só a partir da VPN (CIDR overlay) — nunca exposto na internet."
	} else {
		info.Method = "vnc"
		info.VNCWSPath = fmt.Sprintf("/api/v1/xec2/instances/%d/vnc/ws", inst.ID)
		// A consola só responde em host *.corp (isSerialConsoleHost): abrir a
		// partir do xportal.ihuull.com público devolve 403. Ver PLAN.md §5.
		info.Note = "Abra a consola por um host *.corp pela VPN — xportal.corp.ihuull.com ou xadmin.corp.ihuull.com. " +
			"No xportal.ihuull.com público o WebSocket responde 403. O guest escuta só em 127.0.0.1 no host."
	}
	if !info.Available {
		if inst.Status == store.XEC2StatusPending {
			info.Note = "Booting — abra a consola VNC; o desktop liga quando a estação estiver running."
		} else {
			info.Note = "Estação não está running — inicie antes de conectar."
		}
	}
	c.JSON(http.StatusOK, info)
}
