package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"golang.zx2c4.com/wireguard/wgctrl/wgtypes"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/auth"
	"github.com/rootkit-lab/xvpn/server/internal/store"
	"github.com/rootkit-lab/xvpn/server/internal/wireguard"
)

type enrollRequest struct {
	InviteToken string `json:"invite_token" binding:"required"`
	PublicKey   string `json:"public_key" binding:"required"`
	DeviceName  string `json:"device_name" binding:"required"`
}

type enrollResponse struct {
	AssignedIP      string `json:"assigned_ip"`
	ServerPublicKey string `json:"server_public_key"`
	Endpoint        string `json:"endpoint"`
	AllowedIPs      string `json:"allowed_ips"`
	// Username é o dono do convite consumido. Sem ele o cliente não sabe
	// quem é a pessoa e não consegue montar o nome do share pessoal
	// (`home-<username>`) — é o caminho rápido da Fase 14 para
	// enrollments novos; os já existentes descobrem via GET /api/me.
	Username            string `json:"username"`
	PersistentKeepalive int    `json:"persistent_keepalive"`
	APIVersion          int    `json:"api_version"`
	// DNS interno (Fase 23): o cliente aplica 10.66.66.1 no túnel para
	// resolver *.corp.ihuull.com. Sem isso o full-tunnel usa o resolver
	// doméstico e a intranet não existe.
	DNS []string `json:"dns"`
	// IntranetHosts alimenta o /etc/hosts do helper (Chrome DoH ignora
	// o systemd-resolved). Fonte: /admin/dns.
	IntranetHosts []dnsHostJSON `json:"intranet_hosts"`
}

// handleDeviceEnroll is the only write endpoint without JWT — the client has
// only a short-lived invite. The public key never includes the private key
// (AGENTS.md). IP and AllowedIPs come from XHUB (HomeNetworkForUser /
// ClientAllowedIPs / allocateInNetwork); this handler does not invent CIDRs.
// POST /api/devices/enroll
func (a *App) handleDeviceEnroll(c *gin.Context) {
	var req enrollRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invite_token, public_key e device_name são obrigatórios"})
		return
	}

	if _, err := wgtypes.ParseKey(req.PublicKey); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "public_key inválida"})
		return
	}

	a.enrollMu.Lock()
	defer a.enrollMu.Unlock()

	var invite store.InviteToken
	err := a.Store.DB.Where("token = ?", req.InviteToken).First(&invite).Error
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "código de convite inválido"})
		return
	}
	if invite.UsedAt != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "código de convite já utilizado"})
		return
	}
	if time.Now().After(invite.ExpiresAt) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "código de convite expirado"})
		return
	}

	var existing store.Device
	err = a.Store.DB.Where("public_key = ?", req.PublicKey).First(&existing).Error
	if err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "esta chave pública já está registrada em outro dispositivo"})
		return
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}

	usersNet, err := store.HomeNetworkForUser(a.Store.DB, invite.UserID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "rede de enrollment ausente"})
		return
	}
	assignedIP, err := a.allocateInNetwork(usersNet)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "nenhum IP disponível na rede do cliente"})
		return
	}

	device := store.Device{
		UserID:    invite.UserID,
		Name:      req.DeviceName,
		PublicKey: req.PublicKey,
		NetworkID: usersNet.ID,
		AllowedIP: assignedIP,
	}

	err = a.Store.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&device).Error; err != nil {
			return err
		}
		if err := store.EnsureDeviceMember(tx, usersNet.ID, device.ID, invite.UserID); err != nil {
			return err
		}
		now := time.Now()
		invite.UsedAt = &now
		return tx.Save(&invite).Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}

	if err := a.WG.AddPeer(devicePeerSpec(device)); err != nil {
		// Reverte tanto o dispositivo quanto o consumo do convite — sem
		// isso, o convite ficava "queimado" (used_at preenchido) mesmo
		// com o enrollment tendo falhado, impedindo o cliente de tentar
		// de novo com o mesmo código (ver ROADMAP.md Fase 9).
		if rbErr := a.Store.DB.Transaction(func(tx *gorm.DB) error {
			if err := tx.Delete(&device).Error; err != nil {
				return err
			}
			return tx.Model(&store.InviteToken{}).Where("id = ?", invite.ID).Update("used_at", nil).Error
		}); rbErr != nil {
			slog.Error("falha ao reverter enrollment após erro de WireGuard", "device_id", device.ID, "err", rbErr)
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao registrar peer na interface WireGuard"})
		return
	}

	_ = a.Store.LogAudit("enrollment", "device.enroll", "device_id="+strconv.FormatUint(uint64(device.ID), 10))

	// Falha em carregar o dono não invalida o enrollment (que já foi
	// concluído): o cliente só fica sem o caminho rápido do username e
	// resolve depois via GET /api/me, dentro do túnel.
	var owner store.User
	if err := a.Store.DB.First(&owner, device.UserID).Error; err != nil {
		slog.Warn("enrollment concluído mas dono não encontrado para devolver username",
			"device_id", device.ID, "user_id", device.UserID, "err", err)
	}

	allowed, err := store.ClientAllowedIPs(a.Store.DB, device)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusCreated, enrollResponse{
		AssignedIP:          device.AllowedIP,
		ServerPublicKey:     a.ServerPublicKey,
		Endpoint:            a.Config.WireGuardEndpoint,
		AllowedIPs:          allowed,
		Username:            owner.Username,
		PersistentKeepalive: 25,
		APIVersion:          APIVersion,
		DNS:                 []string{store.ControlPlaneIP},
		IntranetHosts:       a.enabledIntranetHosts(),
	})
}

type deviceResponse struct {
	ID            uint       `json:"id"`
	UserID        uint       `json:"user_id"`
	Name          string     `json:"name"`
	PublicKey     string     `json:"public_key"`
	AllowedIP     string     `json:"allowed_ip"`
	CreatedAt     time.Time  `json:"created_at"`
	LastHandshake *time.Time `json:"last_handshake,omitempty"`
	ReceiveBytes  int64      `json:"receive_bytes"`
	TransmitBytes int64      `json:"transmit_bytes"`
	Endpoint      string     `json:"endpoint,omitempty"`
}

// handleListDevices lista os dispositivos registrados, combinando os dados
// persistidos (nome, dono) com o estado ao vivo lido do kernel (handshake,
// tráfego, endpoint atual).
// GET /api/devices?page=&per_page=&q=
func (a *App) handleListDevices(c *gin.Context) {
	p := parsePage(c)
	q := a.Store.DB.Model(&store.Device{})
	if p.Q != "" {
		like := p.like()
		q = q.Where("name LIKE ? OR allowed_ip LIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	var devices []store.Device
	if err := p.apply(q.Order("id")).Find(&devices).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}

	resp, err := a.mergeDevicesWithLiveState(devices)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro consultando estado da interface WireGuard"})
		return
	}
	writePage(c, resp, total, p)
}

// mergeDevicesWithLiveState combina os registros persistidos com o estado
// ao vivo do kernel (handshake, tráfego, endpoint) — usado tanto por
// handleListDevices (todos os devices) quanto handleListMyDevices (só os
// do usuário autenticado), para não duplicar o merge entre os dois.
func (a *App) mergeDevicesWithLiveState(devices []store.Device) ([]deviceResponse, error) {
	live, err := a.WG.ListPeers()
	if err != nil {
		return nil, err
	}
	liveByKey := make(map[string]wireguard.PeerStatus, len(live))
	for _, p := range live {
		liveByKey[p.PublicKey] = p
	}

	resp := make([]deviceResponse, 0, len(devices))
	for _, d := range devices {
		dr := deviceResponse{
			ID:        d.ID,
			UserID:    d.UserID,
			Name:      d.Name,
			PublicKey: d.PublicKey,
			AllowedIP: d.AllowedIP,
			CreatedAt: d.CreatedAt,
		}
		if p, ok := liveByKey[d.PublicKey]; ok {
			dr.LastHandshake = p.LastHandshake
			dr.ReceiveBytes = p.ReceiveBytes
			dr.TransmitBytes = p.TransmitBytes
			dr.Endpoint = p.Endpoint
		}
		resp = append(resp, dr)
	}
	return resp, nil
}

// handleDeleteDevice revoga um dispositivo imediatamente (qualquer usuário
// dono, papel administrativo — ver handleDeleteMyDevice para o autosserviço
// do próprio dono).
// DELETE /api/devices/:id
func (a *App) handleDeleteDevice(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}

	var device store.Device
	if err := a.Store.DB.First(&device, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "dispositivo não encontrado"})
		return
	}

	actor, _ := c.Get(auth.ContextUsernameKey)
	if !a.revokeDevice(c, device, actorString(actor)) {
		return
	}
	c.Status(http.StatusNoContent)
}

// handleListMyDevices lista só os dispositivos do próprio usuário
// autenticado — o "portal do membro" mínimo da Fase 10 (PLAN.md §6.7):
// qualquer papel pode ter dispositivos VPN pessoais, não só member.
// GET /api/me/devices
func (a *App) handleListMyDevices(c *gin.Context) {
	var devices []store.Device
	if err := a.Store.DB.Where("user_id = ?", callerUserID(c)).Order("id").Find(&devices).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}

	resp, err := a.mergeDevicesWithLiveState(devices)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro consultando estado da interface WireGuard"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// deviceConfigResponse rebuilds the enroll payload for an existing device
// (AllowedIPs / endpoint / DNS). Private key never appears here.
func (a *App) deviceConfigResponse(device store.Device) (enrollResponse, error) {
	var owner store.User
	_ = a.Store.DB.First(&owner, device.UserID)
	allowed, err := store.ClientAllowedIPs(a.Store.DB, device)
	if err != nil {
		return enrollResponse{}, err
	}
	return enrollResponse{
		AssignedIP:          device.AllowedIP,
		ServerPublicKey:     a.ServerPublicKey,
		Endpoint:            a.Config.WireGuardEndpoint,
		AllowedIPs:          allowed,
		Username:            owner.Username,
		PersistentKeepalive: 25,
		APIVersion:          APIVersion,
		DNS:                 []string{store.ControlPlaneIP},
		IntranetHosts:       a.enabledIntranetHosts(),
	}, nil
}

// handleRefreshMyDeviceConfig re-emits WireGuard AllowedIPs + endpoint
// after a network rehome (tenancy /26). Client must apply locally; private
// key never leaves the device. JWT path for the portal.
// POST /api/me/devices/:id/config
func (a *App) handleRefreshMyDeviceConfig(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}
	var device store.Device
	if err := a.Store.DB.First(&device, id).Error; err != nil || device.UserID != callerUserID(c) {
		c.JSON(http.StatusNotFound, gin.H{"error": "dispositivo não encontrado"})
		return
	}
	resp, err := a.deviceConfigResponse(device)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// handleDeleteMyDevice revoga um dispositivo do próprio usuário autenticado
// — 404 (não 403) se o device existe mas pertence a outro usuário, para não
// confirmar a um usuário comum que aquele ID existe.
// DELETE /api/me/devices/:id
func (a *App) handleDeleteMyDevice(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}

	var device store.Device
	if err := a.Store.DB.First(&device, id).Error; err != nil || device.UserID != callerUserID(c) {
		c.JSON(http.StatusNotFound, gin.H{"error": "dispositivo não encontrado"})
		return
	}

	actor, _ := c.Get(auth.ContextUsernameKey)
	if !a.revokeDevice(c, device, actorString(actor)) {
		return
	}
	c.Status(http.StatusNoContent)
}

// revokeDevice remove o peer do WireGuard, o registro do banco e a chave
// SSH que aquele dispositivo tinha auto-registrado, compensando
// (re-adicionando o peer) se o passo do banco falhar depois do peer já ter
// saído do kernel (ver ROADMAP.md Fase 9). Em caso de erro, já escreve a
// resposta HTTP e retorna false — o chamador só precisa parar.
//
// É o ponto único de revogação dos dois caminhos que removem dispositivo
// (DELETE /api/devices/:id e DELETE /api/me/devices/:id). A
// re-renderização do authorized_keys mora aqui, e não em cada handler,
// justamente porque em um só deles sobraria chave viva de dispositivo
// revogado (ver ROADMAP.md Fase 14.2). O terceiro caminho,
// handleDeleteUser, revoga o acesso a arquivos inteiro antes de apagar o
// usuário, então não depende desta função.
func (a *App) revokeDevice(c *gin.Context, device store.Device, actor string) bool {
	if err := a.WG.RemovePeer(device.PublicKey); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao revogar peer na interface WireGuard"})
		return false
	}

	if err := a.Store.DB.Delete(&device).Error; err != nil {
		// Compensa: o peer já saiu do kernel, mas o registro continua no
		// banco — sem re-adicionar, um restart do servidor chamaria
		// ReconcilePeers só com o que sobrou no banco (que ainda inclui
		// este device) e o peer "ressuscitaria" sozinho, sem que o
		// admin tenha pedido isso (ver ROADMAP.md Fase 9).
		if addErr := a.WG.AddPeer(devicePeerSpec(device)); addErr != nil {
			slog.Error("falha ao compensar remoção de peer após erro de banco", "device_id", device.ID, "err", addErr)
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return false
	}

	// A linha do dispositivo já saiu do banco, então a união recalculada
	// aqui não inclui mais a chave dele. Best-effort de propósito: o
	// dispositivo já perdeu o peer WireGuard e portanto não alcança mais o
	// SFTP (que só responde na porta 22 do servidor, atingível pelo túnel
	// ou pela internet — e é por isso que não é *só* best-effort: logamos
	// alto e o reconcile do boot converge). Falhar a requisição aqui seria
	// pior: o admin veria erro numa revogação que de fato aconteceu.
	if device.SSHPublicKey != "" {
		var owner store.User
		if err := a.Store.DB.First(&owner, device.UserID).Error; err != nil {
			slog.Error("falha ao carregar dono para re-renderizar authorized_keys após revogar dispositivo",
				"device_id", device.ID, "err", err)
		} else if err := a.applyAuthorizedKeys(c.Request.Context(), owner); err != nil {
			slog.Error("falha ao remover chave SSH de dispositivo revogado do authorized_keys",
				"device_id", device.ID, "username", owner.Username, "err", err)
		}
	}

	_ = a.Store.LogAudit(actor, "device.revoke", "device_id="+strconv.FormatUint(uint64(device.ID), 10))
	return true
}

func devicePeerSpec(d store.Device) wireguard.PeerSpec {
	return wireguard.PeerSpec{
		PublicKey:       d.PublicKey,
		AllowedIP:       d.AllowedIP,
		ExtraAllowedIPs: store.DeviceExtraTunnelIPs(d),
	}
}
