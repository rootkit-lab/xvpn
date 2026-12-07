package api

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/rootkit-lab/xvpn/server/internal/auth"
	"github.com/rootkit-lab/xvpn/server/internal/provision"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

type setXEC2WindowsPasswordRequest struct {
	Password      string `json:"password"`
	Generate      bool   `json:"generate"`
	StopIfRunning bool   `json:"stop_if_running"`
	StartAfter    bool   `json:"start_after"`
}

func (a *App) handleSetXEC2WindowsPassword(c *gin.Context) {
	inst, _, ok := a.loadXEC2Instance(c)
	if !ok {
		return
	}
	if !provision.IsWindowsOSType(inst.OSType) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "só instâncias Windows"})
		return
	}
	var req setXEC2WindowsPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "body inválido"})
		return
	}
	pw := strings.TrimSpace(req.Password)
	if pw == "" && req.Generate {
		gen, err := auth.GenerateRandomPassword()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao gerar password"})
			return
		}
		pw = gen
	}
	if pw == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "password obrigatório ou generate=true"})
		return
	}
	drv := a.xec2Driver()

	// Sync DB↔libvirt: UI may say Running while domain is already shut off.
	a.syncXEC2StatusFromLibvirt(&inst)

	stopped := false
	if inst.Status == store.XEC2StatusRunning {
		if !req.StopIfRunning {
			c.JSON(http.StatusConflict, gin.H{"error": "instância running — stop_if_running ou Stop antes"})
			return
		}
		if err := a.Store.UpdateXEC2InstanceStatus(inst.ID, store.XEC2StatusStopping); err != nil {
			writeXEC2StoreError(c, err)
			return
		}
		if err := drv.EnsureStopped(inst.Name); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao parar: " + err.Error()})
			return
		}
		if err := a.Store.UpdateXEC2InstanceStatusMsg(inst.ID, store.XEC2StatusStopped, ""); err != nil {
			writeXEC2StoreError(c, err)
			return
		}
		stopped = true
		inst.Status = store.XEC2StatusStopped
	} else if inst.Status == store.XEC2StatusError || inst.Status == store.XEC2StatusStopped {
		// Offline disk edit — ensure libvirt agrees (idempotent).
		_ = drv.EnsureStopped(inst.Name)
	}

	diskPath, err := a.ensureXEC2InstanceDiskForOfflineEdit(&inst)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "disco: " + err.Error()})
		return
	}
	if err := drv.ResetWindowsAdministratorPassword(diskPath, pw); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	started := false
	if req.StartAfter {
		if err := a.Store.UpdateXEC2InstanceStatus(inst.ID, store.XEC2StatusPending); err != nil {
			writeXEC2StoreError(c, err)
			return
		}
		if err := drv.Start(inst.Name); err != nil {
			a.markXEC2ProvisionError(inst.ID, err)
			c.JSON(http.StatusInternalServerError, gin.H{"error": "password ok mas start falhou: " + err.Error()})
			return
		}
		if err := a.markXEC2Running(inst.ID); err != nil {
			writeXEC2StoreError(c, err)
			return
		}
		started = true
		inst.Status = store.XEC2StatusRunning
	} else if !stopped {
		if err := a.Store.DB.Model(&inst).Update("status", inst.Status).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "db: " + err.Error()})
			return
		}
	}
	updated, err := a.Store.GetXEC2Instance(inst.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "db: " + err.Error()})
		return
	}
	a.ensureXEC2Networking(updated)
	c.JSON(http.StatusOK, gin.H{
		"instance":  xec2InstanceJSON(*updated),
		"password":  pw,
		"hint":      "Password mostrada uma vez — guarde antes de fechar.",
		"stopped":   stopped,
		"started":   started,
		"disk_path": diskPath,
	})
}

// syncXEC2StatusFromLibvirt aligns DB status with virsh domstate when they diverge
// (e.g. DB running + domain shut off). Best-effort — leaves status unchanged on error.
func (a *App) syncXEC2StatusFromLibvirt(inst *store.XEC2Instance) {
	if a == nil || inst == nil || a.Store == nil {
		return
	}
	drv := a.xec2Driver()
	state, err := drv.DomainState(inst.Name)
	if err != nil {
		return
	}
	shutOff := strings.EqualFold(strings.TrimSpace(state), "shut off") ||
		strings.EqualFold(strings.TrimSpace(state), "shutoff")
	running := strings.EqualFold(strings.TrimSpace(state), "running")
	switch {
	case inst.Status == store.XEC2StatusRunning && shutOff:
		if err := a.Store.UpdateXEC2InstanceStatusMsg(inst.ID, store.XEC2StatusStopped, ""); err == nil {
			inst.Status = store.XEC2StatusStopped
		}
	case (inst.Status == store.XEC2StatusStopped || inst.Status == store.XEC2StatusError) && running:
		// Do not auto-promote to running here — password/inject paths need offline disk.
	}
}

// ensureXEC2InstanceDiskForOfflineEdit returns a per-instance qcow2 path suitable
// for virt-customize. Clones from catalog AMI and redefines the domain when needed.
func (a *App) ensureXEC2InstanceDiskForOfflineEdit(inst *store.XEC2Instance) (string, error) {
	if inst == nil {
		return "", fmt.Errorf("xec2 instance nil")
	}
	drv := a.xec2Driver()
	instDisk := provision.InstanceDiskPath(inst.Name)
	if drv.Runner.FileExists(instDisk) {
		return instDisk, nil
	}
	img, err := resolveXEC2Image(*inst)
	if err != nil {
		return "", err
	}
	catalog := img.Path
	if cur, err := drv.DomainDiskPath(inst.Name); err == nil {
		if provision.IsInstanceDiskPath(cur) {
			return cur, nil
		}
		if provision.IsCatalogDiskPath(cur) {
			catalog = cur
		}
	}
	cloned, err := drv.CloneInstanceDisk(inst.Name, catalog)
	if err != nil {
		return "", err
	}
	spec, err := a.buildXEC2Spec(*inst, provision.XEC2ActionCreate)
	if err == nil {
		spec.DiskPath = cloned
		spec.VNCEnabled = true
		if err := drv.RedefineDomain(spec); err != nil {
			return "", fmt.Errorf("redefine after clone: %w", err)
		}
	}
	return cloned, nil
}

func (a *App) authenticateXEC2ConsoleWS(conn *websocket.Conn, c *gin.Context, instanceID uint) (*store.XEC2Instance, error) {
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	_, raw, err := conn.ReadMessage()
	if err != nil {
		return nil, err
	}
	var frame wsAuthFrame
	if err := json.Unmarshal(raw, &frame); err != nil || frame.Type != "auth" {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "auth inválido"})
		return nil, fmt.Errorf("auth inválido")
	}
	token := strings.TrimSpace(frame.Token)
	if token == "" {
		token = auth.TokenFromRequest(c)
	}
	if token == "" {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "auth inválido"})
		return nil, fmt.Errorf("auth inválido")
	}
	claims, err := a.Tokens.Parse(token)
	if err != nil {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "token inválido"})
		return nil, err
	}
	if auth.IsPackagesScoped(claims) {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "token só vale no registry de packages"})
		return nil, fmt.Errorf("packages token")
	}
	var user store.User
	if err := a.Store.DB.First(&user, claims.UserID).Error; err != nil {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "utilizador inválido"})
		return nil, err
	}
	inst, err := a.Store.GetXEC2Instance(instanceID)
	if err != nil {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "instância não encontrada"})
		return nil, err
	}
	client, err := store.ResolveClientForUser(a.Store.DB, user.ID)
	if err != nil || (inst.ClientID != client.ID && !consoleSeesAllResources(user)) {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "instância não encontrada"})
		return nil, fmt.Errorf("forbidden")
	}
	if !a.xvdiConsoleAllowed(user, inst) {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "instância não encontrada"})
		return nil, fmt.Errorf("forbidden")
	}
	return inst, nil
}

// vncWsUpgrader uses larger buffers for framebuffer traffic. Shared social/serial
// upgrader stays smaller; VNC frames are already Tight/JPEG-compressed.
var vncWsUpgrader = websocket.Upgrader{
	ReadBufferSize:  32 * 1024,
	WriteBufferSize: 32 * 1024,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

func dialVNCTCP(tcpAddr string) (net.Conn, error) {
	d := net.Dialer{Timeout: 5 * time.Second}
	c, err := d.Dial("tcp", tcpAddr)
	if err != nil {
		return nil, err
	}
	if tc, ok := c.(*net.TCPConn); ok {
		_ = tc.SetNoDelay(true)
		_ = tc.SetKeepAlive(true)
		_ = tc.SetKeepAlivePeriod(30 * time.Second)
		_ = tc.SetReadBuffer(64 * 1024)
		_ = tc.SetWriteBuffer(64 * 1024)
	}
	return c, nil
}

func bridgeWebSocketTCP(conn *websocket.Conn, tcpAddr string) {
	tcp, err := dialVNCTCP(tcpAddr)
	if err != nil {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "falha ao ligar VNC: " + err.Error()})
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 64*1024)
		for {
			n, err := tcp.Read(buf)
			if n > 0 {
				if werr := conn.WriteMessage(websocket.BinaryMessage, buf[:n]); werr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()
	defer func() {
		_ = tcp.Close()
		<-done
	}()
	// VNC payload is already compressed — WS deflate adds CPU/latency.
	conn.EnableWriteCompression(false)
	for {
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if msgType == websocket.TextMessage {
			var goFrame struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(data, &goFrame) == nil && goFrame.Type == "go" {
				continue
			}
		}
		if msgType == websocket.TextMessage || msgType == websocket.BinaryMessage {
			if _, err := tcp.Write(data); err != nil {
				return
			}
		}
	}
}

func (a *App) handleXEC2VNCWS(c *gin.Context) {
	if !isXEC2ConsoleHost(c.Request.Host) {
		c.JSON(http.StatusForbidden, gin.H{"error": "VNC console só via VPN (*.corp.ihuull.com)"})
		return
	}
	if c.Query("token") != "" || c.Query("access_token") != "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "não envie o token na query string"})
		return
	}
	id, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}
	conn, err := vncWsUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	conn.EnableWriteCompression(false)
	inst, err := a.authenticateXEC2ConsoleWS(conn, c, uint(id))
	if err != nil {
		return
	}
	// Linux desktop + Windows: VNC when libvirt graphics listen on 127.0.0.1.
	// Headless guests without graphics get a clear error below (not OS gate).
	if inst.Status != store.XEC2StatusRunning {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "instância não está running"})
		return
	}
	drv := a.xec2Driver()
	disp, err := drv.VNCDisplay(inst.Name)
	if err != nil || strings.TrimSpace(disp) == "" {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "VNC indisponível — Stop/Start para adicionar graphics"})
		return
	}
	addr, err := provision.VNCLoopbackTCPAddr(disp)
	if err != nil {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": err.Error()})
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	_ = conn.WriteJSON(gin.H{"type": "ready", "payload": inst.Name})
	_, raw, err := conn.ReadMessage()
	if err != nil {
		return
	}
	var goFrame struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(raw, &goFrame) != nil || goFrame.Type != "go" {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "envie {\"type\":\"go\"} após ready"})
		return
	}
	bridgeWebSocketTCP(conn, addr)
}
