package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/creack/pty"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/auth"
	"github.com/rootkit-lab/xvpn/server/internal/provision"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

type xec2ConsoleInfo struct {
	InstanceID   uint   `json:"instance_id"`
	Name         string `json:"name"`
	Status       string `json:"status"`
	ConnectMode  string `json:"connect_mode"`
	Serial       bool   `json:"serial"`
	SerialWSPath string `json:"serial_ws_path"`
	HasKeyPair   bool   `json:"has_key_pair"`
	SSHUser      string `json:"ssh_user,omitempty"`
	VNC          *struct {
		Available bool   `json:"available"`
		Listen    string `json:"listen,omitempty"`
		Display   string `json:"display,omitempty"`
		Note      string `json:"note,omitempty"`
	} `json:"vnc,omitempty"`
	Hint string `json:"hint,omitempty"`
}

// handleGetXEC2Console returns serial/VNC connect metadata (VPN/corp only).
func (a *App) handleGetXEC2Console(c *gin.Context) {
	inst, _, ok := a.loadXEC2Instance(c)
	if !ok {
		return
	}
	a.ensureXEC2Networking(&inst)
	routeros := provision.IsRouterOSImage(inst.OSType, inst.ImageID)
	connectMode := "linux"
	if strings.EqualFold(inst.OSType, store.XEC2OSWindows) {
		connectMode = "windows"
	} else if routeros {
		connectMode = "routeros"
	}
	user := provision.LinuxSSHUser(inst.OSType, inst.ImageID)
	info := xec2ConsoleInfo{
		InstanceID:   inst.ID,
		Name:         inst.Name,
		Status:       inst.Status,
		ConnectMode:  connectMode,
		Serial:       inst.Status == store.XEC2StatusRunning,
		SerialWSPath: fmt.Sprintf("/api/v1/xec2/instances/%d/console/ws", inst.ID),
		HasKeyPair:   inst.SSHKeyID != nil && *inst.SSHKeyID != 0,
		SSHUser:      user,
	}
	if !info.HasKeyPair && !routeros {
		info.Hint = "Sem key pair — use Serial console ou Replace key (inject). SSH client requer private key."
	}
	if routeros {
		winboxHost := strings.TrimSpace(inst.VPNDomain)
		if winboxHost == "" {
			winboxHost = strings.TrimSpace(inst.PrivateIP)
		}
		if winboxHost != "" {
			winboxHost += ":8291"
		}
		info.Hint = "RouterOS CHR — Winbox (porta 8291, só via VPN/overlay) ou consola serial. Login: admin / password vazia no primeiro boot. Inject SSH não se aplica."
		if winboxHost != "" {
			info.Hint += " Winbox: " + winboxHost + "."
		}
		info.SSHUser = ""
	}
	if inst.Status == store.XEC2StatusRunning && !routeros {
		drv := a.xec2Driver()
		if disp, err := drv.VNCDisplay(inst.Name); err == nil && disp != "" {
			info.VNC = &struct {
				Available bool   `json:"available"`
				Listen    string `json:"listen,omitempty"`
				Display   string `json:"display,omitempty"`
				Note      string `json:"note,omitempty"`
			}{
				Available: true,
				Listen:    "127.0.0.1",
				Display:   disp,
				Note:      "VNC só em 127.0.0.1 no host — aceda via Serial WS no portal ou túnel SSH/VPN; nunca eth0.",
			}
		} else {
			info.VNC = &struct {
				Available bool   `json:"available"`
				Listen    string `json:"listen,omitempty"`
				Display   string `json:"display,omitempty"`
				Note      string `json:"note,omitempty"`
			}{
				Available: false,
				Listen:    "127.0.0.1",
				Note:      "VNC indisponível nesta sessão (domínio antigo sem graphics). Serial console continua disponível. Novas instâncias ligam VNC no create.",
			}
		}
	}
	c.JSON(http.StatusOK, info)
}

type replaceXEC2KeyRequest struct {
	SSHKeyID uint `json:"ssh_key_id"`
	// StopIfRunning stops the guest before inject (required for virt-customize).
	StopIfRunning bool `json:"stop_if_running"`
}

// handleReplaceXEC2Key associates a key pair and injects the pubkey into the
// dedicated instance disk (cloning from catalog AMI when needed).
func (a *App) handleReplaceXEC2Key(c *gin.Context) {
	inst, clientID, ok := a.loadXEC2Instance(c)
	if !ok {
		return
	}
	var req replaceXEC2KeyRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.SSHKeyID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ssh_key_id obrigatório"})
		return
	}
	kp, err := a.Store.GetXEC2KeyPair(req.SSHKeyID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "key pair não encontrada"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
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
	if strings.EqualFold(inst.OSType, store.XEC2OSWindows) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "inject SSH não aplica a Windows — use RDP / Serial", "code": "xec2_windows_no_ssh_inject"})
		return
	}
	if provision.IsRouterOSImage(inst.OSType, inst.ImageID) {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "inject SSH não aplica a RouterOS — use Winbox (porta 8291 via VPN) ou consola serial",
			"code":  "xec2_routeros_no_ssh_inject",
		})
		return
	}

	drv := a.xec2Driver()
	wasRunning := inst.Status == store.XEC2StatusRunning
	if wasRunning {
		if !req.StopIfRunning {
			c.JSON(http.StatusConflict, gin.H{
				"error": "instância running — passe stop_if_running=true para inject (stop→inject→start)",
				"code":  "xec2_inject_requires_stop",
			})
			return
		}
		if err := a.Store.UpdateXEC2InstanceStatus(inst.ID, store.XEC2StatusStopping); err != nil {
			writeXEC2StoreError(c, err)
			return
		}
		_ = drv.Stop(inst.Name)
		// Force shutoff (ACPI may hang) — ASAP recovery path.
		_ = drv.Runner.Virsh("destroy", inst.Name)
		if err := a.Store.UpdateXEC2InstanceStatusMsg(inst.ID, store.XEC2StatusStopped, ""); err != nil {
			writeXEC2StoreError(c, err)
			return
		}
		inst.Status = store.XEC2StatusStopped
	} else if inst.Status == store.XEC2StatusError {
		// Allow recover inject from error without full lifecycle dance.
		_ = drv.Runner.Virsh("destroy", inst.Name)
		if err := a.Store.UpdateXEC2InstanceStatusMsg(inst.ID, store.XEC2StatusStopped, ""); err == nil {
			inst.Status = store.XEC2StatusStopped
		}
	}
	if inst.Status != store.XEC2StatusStopped && inst.Status != store.XEC2StatusPending {
		c.JSON(http.StatusBadRequest, gin.H{"error": "inject requer instância stopped/pending (ou running com stop_if_running)", "code": "xec2_inject_bad_state"})
		return
	}

	img, err := resolveXEC2Image(inst)
	if err != nil {
		writeXEC2StoreError(c, err)
		return
	}
	diskPath := provision.InstanceDiskPath(inst.Name)
	if !drv.Runner.FileExists(diskPath) {
		cloned, err := drv.CloneInstanceDisk(inst.Name, img.Path)
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": "falha ao clonar disco da instância: " + err.Error()})
			return
		}
		diskPath = cloned
		// Redefine domain XML to point at dedicated disk + VNC when domain exists.
		spec, err := a.buildXEC2Spec(inst, provision.XEC2ActionCreate)
		if err == nil {
			spec.DiskPath = diskPath
			spec.VNCEnabled = true
			spec.KeyPairPublic = kp.PublicKey
			if xmlBody, err := provision.RenderDomainXML(spec); err == nil {
				dir := drv.XMLDir
				if dir == "" {
					dir = "/var/lib/libvirt/xec2"
				}
				_ = drv.Runner.MkdirAll(dir, 0o750)
				xmlPath := dir + "/" + inst.Name + ".xml"
				_ = drv.Runner.WriteFile(xmlPath, xmlBody, 0o640)
				_ = drv.Runner.Virsh("define", xmlPath)
			}
		}
	}

	linuxUser := provision.LinuxSSHUser(inst.OSType, inst.ImageID)
	if err := drv.InjectSSHAuthorizedKey(diskPath, linuxUser, kp.PublicKey); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": provision.FormatXEC2InjectError(err), "code": "xec2_inject_failed"})
		return
	}
	keyID := kp.ID
	if err := a.Store.UpdateXEC2InstanceSSHKeyID(inst.ID, &keyID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}

	started := false
	if wasRunning || req.StopIfRunning {
		if err := a.Store.UpdateXEC2InstanceStatus(inst.ID, store.XEC2StatusPending); err == nil {
			if err := drv.Start(inst.Name); err != nil {
				a.markXEC2ProvisionError(inst.ID, err)
			} else {
				_ = a.markXEC2Running(inst.ID)
				started = true
			}
		}
	}

	updated, _ := a.Store.GetXEC2Instance(inst.ID)
	if updated == nil {
		updated = &inst
	}
	_ = a.logV1Audit(c, "xec2.replace_key",
		fmt.Sprintf("id=%d key=%d inject=1 started=%v", inst.ID, kp.ID, started), &clientID)
	c.JSON(http.StatusOK, gin.H{
		"instance":  xec2InstanceJSON(*updated),
		"ssh_user":  linuxUser,
		"injected":  true,
		"disk_path": diskPath,
		"started":   started,
	})
}

// isSerialConsoleHost permite serial console só em *.corp (VPN) ou dev local.
func isSerialConsoleHost(host string) bool {
	h := strings.ToLower(host)
	if i := strings.Index(h, ":"); i >= 0 {
		h = h[:i]
	}
	if h == "localhost" || h == "127.0.0.1" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	return h == "corp.ihuull.com" || strings.HasSuffix(h, ".corp.ihuull.com")
}

func isXEC2ConsoleHost(host string) bool { return isSerialConsoleHost(host) }

// handleXEC2ConsoleWS upgrades to a virsh serial console (auth via first JSON frame).
// Mounted outside RequireJWE — same pattern as /api/ws social.
func (a *App) handleXEC2ConsoleWS(c *gin.Context) {
	if !isSerialConsoleHost(c.Request.Host) {
		c.JSON(http.StatusForbidden, gin.H{"error": "serial console só via VPN (*.corp.ihuull.com)"})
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

	conn, err := wsUpgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	_, raw, err := conn.ReadMessage()
	if err != nil {
		return
	}
	var frame wsAuthFrame
	if err := json.Unmarshal(raw, &frame); err != nil || frame.Type != "auth" {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "auth inválido"})
		return
	}
	token := strings.TrimSpace(frame.Token)
	if token == "" {
		token = auth.TokenFromRequest(c)
	}
	if token == "" {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "auth inválido"})
		return
	}
	claims, err := a.Tokens.Parse(token)
	if err != nil {
		// Bearer velho no frame não pode bloquear cookie SSO válido no upgrade.
		if ck := auth.TokenFromRequest(c); ck != "" && ck != token {
			claims, err = a.Tokens.Parse(ck)
		}
	}
	if err != nil {
		payload := "token inválido"
		if strings.Contains(err.Error(), "expirado") {
			payload = "sessão expirada — recarregue a página"
		}
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": payload})
		return
	}
	if auth.IsPackagesScoped(claims) {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "token só vale no registry de packages"})
		return
	}
	var user store.User
	if err := a.Store.DB.First(&user, claims.UserID).Error; err != nil {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "utilizador inválido"})
		return
	}
	inst, err := a.Store.GetXEC2Instance(uint(id))
	if err != nil {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "instância não encontrada"})
		return
	}
	client, err := store.ResolveClientForUser(a.Store.DB, user.ID)
	if err != nil || (inst.ClientID != client.ID && !consoleSeesAllResources(user)) {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "instância não encontrada"})
		return
	}
	if inst.Status != store.XEC2StatusRunning {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "instância não está running"})
		return
	}
	if !provision.ValidXEC2InstanceName(inst.Name) {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "nome de instância inválido"})
		return
	}

	_ = conn.SetReadDeadline(time.Time{})
	_ = conn.WriteJSON(gin.H{"type": "ready", "payload": inst.Name})

	bin, err := exec.LookPath("virsh")
	if err != nil {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "virsh indisponível no host"})
		return
	}
	cmd := exec.Command(bin, "console", inst.Name, "--force")
	ptmx, err := pty.Start(cmd)
	if err != nil {
		_ = conn.WriteJSON(gin.H{"type": "error", "payload": "falha ao abrir serial: " + err.Error()})
		return
	}
	defer func() {
		_ = ptmx.Close()
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}()

	var once sync.Once
	closeBoth := func() {
		once.Do(func() {
			_ = ptmx.Close()
			_ = conn.Close()
		})
	}

	go func() {
		defer closeBoth()
		buf := make([]byte, 4096)
		for {
			n, err := ptmx.Read(buf)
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

	for {
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			closeBoth()
			return
		}
		if msgType == websocket.TextMessage || msgType == websocket.BinaryMessage {
			if _, err := ptmx.Write(data); err != nil {
				closeBoth()
				return
			}
		}
	}
}
