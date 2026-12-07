package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

type entitlementResponse struct {
	Product store.EntitlementProduct `json:"product"`
	Limit   int                      `json:"limit"`
}

type planResponse struct {
	ID           uint                  `json:"id"`
	Slug         string                `json:"slug"`
	Name         string                `json:"name"`
	Entitlements []entitlementResponse `json:"entitlements"`
	Active       bool                  `json:"active"`
	CreatedAt    time.Time             `json:"created_at"`
	UpdatedAt    time.Time             `json:"updated_at"`
}

func toPlanResponse(p store.Plan) planResponse {
	ents := make([]entitlementResponse, 0, len(p.Entitlements))
	for _, e := range p.Entitlements {
		ents = append(ents, entitlementResponse{Product: e.Product, Limit: e.Limit})
	}
	return planResponse{
		ID: p.ID, Slug: p.Slug, Name: p.Name, Entitlements: ents,
		Active: p.Active, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	}
}

type subscriptionResponse struct {
	ID          uint                     `json:"id"`
	PlanID      uint                     `json:"plan_id"`
	Status      store.SubscriptionStatus `json:"status"`
	StartedAt   time.Time                `json:"started_at"`
	EndsAt      *time.Time               `json:"ends_at,omitempty"`
	TrialEndsAt *time.Time               `json:"trial_ends_at,omitempty"`
	Plan        *planResponse            `json:"plan,omitempty"`
}

func toSubscriptionResponse(s *store.Subscription) *subscriptionResponse {
	if s == nil {
		return nil
	}
	out := &subscriptionResponse{
		ID: s.ID, PlanID: s.PlanID, Status: s.Status,
		StartedAt: s.StartedAt, EndsAt: s.EndsAt, TrialEndsAt: s.TrialEndsAt,
	}
	if s.Plan.ID != 0 {
		pr := toPlanResponse(s.Plan)
		out.Plan = &pr
	}
	return out
}

type clientMemberResponse struct {
	ID        uint                   `json:"id"`
	UserID    uint                   `json:"user_id"`
	Username  string                 `json:"username,omitempty"`
	Role      store.ClientMemberRole `json:"role"`
	CreatedAt time.Time              `json:"created_at"`
}

type clientResponse struct {
	ID           uint                   `json:"id"`
	Slug         string                 `json:"slug"`
	DisplayName  string                 `json:"display_name"`
	Status       store.ClientStatus     `json:"status"`
	NetworkID    *uint                  `json:"network_id,omitempty"`
	CreatedAt    time.Time              `json:"created_at"`
	UpdatedAt    time.Time              `json:"updated_at"`
	Subscription *subscriptionResponse  `json:"subscription,omitempty"`
	Members      []clientMemberResponse `json:"members,omitempty"`
	MemberRole   store.ClientMemberRole `json:"member_role,omitempty"`
}

func toClientResponse(c store.Client) clientResponse {
	return clientResponse{
		ID: c.ID, Slug: c.Slug, DisplayName: c.DisplayName, Status: c.Status,
		NetworkID: c.NetworkID, CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
	}
}

func loadClientDetail(db *gorm.DB, c store.Client, withMembers bool) (clientResponse, error) {
	out := toClientResponse(c)
	if sub, err := store.ActiveSubscription(db, c.ID); err == nil {
		out.Subscription = toSubscriptionResponse(sub)
	} else if !errors.Is(err, store.ErrNoActiveSubscription) {
		return out, err
	}
	if withMembers {
		var rows []store.ClientMember
		if err := db.Preload("User").Where("client_id = ?", c.ID).Order("id").Find(&rows).Error; err != nil {
			return out, err
		}
		out.Members = make([]clientMemberResponse, 0, len(rows))
		for _, m := range rows {
			out.Members = append(out.Members, clientMemberResponse{
				ID: m.ID, UserID: m.UserID, Username: m.User.Username,
				Role: m.Role, CreatedAt: m.CreatedAt,
			})
		}
	}
	return out, nil
}

// GET /api/me/client — own commercial account only.
func (a *App) handleMeClient(c *gin.Context) {
	client, membership, err := store.EnsureLegacyMembership(a.Store.DB, callerUserID(c))
	if err != nil {
		if errors.Is(err, store.ErrNoClientMembership) {
			c.JSON(http.StatusNotFound, gin.H{"error": "sem conta de cliente"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	out, err := loadClientDetail(a.Store.DB, *client, false)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	out.MemberRole = membership.Role
	c.JSON(http.StatusOK, out)
}

type portalUsageCounter struct {
	Product  string `json:"product"`
	Used     int64  `json:"used"`
	Limit    int    `json:"limit"`
	Entitled bool   `json:"entitled"`
	Href     string `json:"href,omitempty"`
}

type portalResponse struct {
	Client       clientResponse        `json:"client"`
	Plan         *planResponse         `json:"plan,omitempty"`
	Entitlements []entitlementResponse `json:"entitlements"`
	Usage        []portalUsageCounter  `json:"usage"`
}

// GET /api/me/portal — XPORTAL dashboard payload (own client only).
func (a *App) handleMePortal(c *gin.Context) {
	uid := callerUserID(c)
	client, membership, err := store.EnsureLegacyMembership(a.Store.DB, uid)
	if err != nil {
		if errors.Is(err, store.ErrNoClientMembership) {
			c.JSON(http.StatusNotFound, gin.H{"error": "sem conta de cliente"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	detail, err := loadClientDetail(a.Store.DB, *client, false)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	detail.MemberRole = membership.Role

	var plan *planResponse
	ents := []entitlementResponse{}
	var planModel *store.Plan
	if detail.Subscription != nil && detail.Subscription.Plan != nil {
		plan = detail.Subscription.Plan
		ents = plan.Entitlements
		sub, subErr := store.ActiveSubscription(a.Store.DB, client.ID)
		if subErr == nil {
			planModel = &sub.Plan
		}
	}

	role := callerRole(c)
	usage := make([]portalUsageCounter, 0, len(store.AllEntitlementProducts))
	for _, product := range store.AllEntitlementProducts {
		lim, entitled := store.EffectiveLimit(role, planModel, product)
		var used int64
		href := ""
		switch product {
		case store.EntitlementXVPN:
			_ = a.Store.DB.Model(&store.Device{}).Where("user_id = ?", uid).Count(&used).Error
			href = "/devices"
		case store.EntitlementXGIT:
			_ = a.Store.DB.Model(&store.ProjectMember{}).Where("user_id = ?", uid).Count(&used).Error
			href = "https://xgit.corp.ihuull.com"
		case store.EntitlementXContainers:
			_ = a.Store.DB.Model(&store.XContainer{}).Where("client_id = ?", client.ID).Count(&used).Error
			href = "/xcontainers"
		case store.EntitlementXMongoDB:
			_ = a.Store.DB.Model(&store.ServiceInstance{}).Where("client_id = ? AND kind = ?", client.ID, store.ServiceKindMongo).Count(&used).Error
			href = "/services?kind=mongo"
		case store.EntitlementXRedis:
			_ = a.Store.DB.Model(&store.ServiceInstance{}).Where("client_id = ? AND kind = ?", client.ID, store.ServiceKindRedis).Count(&used).Error
			href = "/services?kind=redis"
		case store.EntitlementXPostgres:
			_ = a.Store.DB.Model(&store.ServiceInstance{}).Where("client_id = ? AND kind = ?", client.ID, store.ServiceKindPostgres).Count(&used).Error
			href = "/services?kind=postgres"
		case store.EntitlementXMQ:
			_ = a.Store.DB.Model(&store.ServiceInstance{}).Where("client_id = ? AND kind = ?", client.ID, store.ServiceKindRabbit).Count(&used).Error
			href = "/services?kind=rabbitmq"
		case store.EntitlementXLB:
			_ = a.Store.DB.Model(&store.ServiceInstance{}).Where("client_id = ? AND kind = ?", client.ID, store.ServiceKindLB).Count(&used).Error
			href = "/services?kind=lb"
		case store.EntitlementServiceAccounts:
			cid := client.ID
			_ = a.Store.DB.Model(&store.ServiceAccount{}).Where("client_id = ? AND disabled = ?", cid, false).Count(&used).Error
			href = "/admin" // IAM surface TBD
		case store.EntitlementXVDI:
			used, _ = store.CountActiveXVDIWorkspaces(a.Store.DB, client.ID)
			href = "/xvdi"
		}
		if !entitled {
			lim = 0
			href = "/billing"
		}
		usage = append(usage, portalUsageCounter{
			Product: string(product), Used: used, Limit: lim, Entitled: entitled, Href: href,
		})
	}

	c.JSON(http.StatusOK, portalResponse{
		Client:       detail,
		Plan:         plan,
		Entitlements: ents,
		Usage:        usage,
	})
}

// GET /api/admin/clients
func (a *App) handleListClients(c *gin.Context) {
	p := parsePage(c)
	q := a.Store.DB.Model(&store.Client{})
	if p.Q != "" {
		q = q.Where("slug LIKE ? OR display_name LIKE ?", p.like(), p.like())
	}
	if st := strings.TrimSpace(c.Query("status")); st != "" {
		q = q.Where("status = ?", st)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	var rows []store.Client
	if err := p.apply(q.Order("id DESC")).Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]clientResponse, 0, len(rows))
	for _, row := range rows {
		item, err := loadClientDetail(a.Store.DB, row, false)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
			return
		}
		items = append(items, item)
	}
	writePage(c, items, total, p)
}

// GET /api/admin/clients/:id
func (a *App) handleGetClient(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}
	var row store.Client
	if err := a.Store.DB.First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "cliente não encontrado"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	out, err := loadClientDetail(a.Store.DB, row, true)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, out)
}

type createClientRequest struct {
	Slug        string             `json:"slug" binding:"required"`
	DisplayName string             `json:"display_name" binding:"required"`
	Status      store.ClientStatus `json:"status"`
	PlanID      *uint              `json:"plan_id"`
}

// POST /api/admin/clients
func (a *App) handleCreateClient(c *gin.Context) {
	var req createClientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slug e display_name são obrigatórios"})
		return
	}
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	name := strings.TrimSpace(req.DisplayName)
	if !store.ValidProjectSlug(slug) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slug inválido"})
		return
	}
	if name == "" || len(name) > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "display_name inválido"})
		return
	}
	status := req.Status
	if status == "" {
		status = store.ClientStatusProspect
	}
	if !status.Valid() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "status inválido"})
		return
	}
	row := store.Client{Slug: slug, DisplayName: name, Status: status}
	if err := a.Store.DB.Create(&row).Error; err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			c.JSON(http.StatusConflict, gin.H{"error": "slug já existe"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	net, err := store.EnsureClientOverlayNetwork(a.Store.DB, &row)
	if err != nil {
		_ = a.Store.DB.Delete(&row).Error
		c.JSON(http.StatusConflict, gin.H{"error": "falha ao alocar rede: " + err.Error()})
		return
	}
	if a.UserProvisioner != nil {
		if err := a.applyOverlayOrRollback(c.Request.Context(), func() {
			_ = a.Store.DB.Where("src_network_id = ? OR dst_network_id = ?", net.ID, net.ID).Delete(&store.NetworkRule{}).Error
			_ = a.Store.DB.Delete(net).Error
			_ = a.Store.DB.Model(&row).Update("network_id", nil).Error
			_ = a.Store.DB.Delete(&row).Error
		}); err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
			return
		}
	}
	if req.PlanID != nil && *req.PlanID > 0 {
		var plan store.Plan
		if err := a.Store.DB.First(&plan, *req.PlanID).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "plano inválido"})
			return
		}
		sub := store.Subscription{
			ClientID: row.ID, PlanID: plan.ID,
			Status: store.SubscriptionActive, StartedAt: time.Now().UTC(),
		}
		if err := a.Store.DB.Create(&sub).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro ao assinar plano"})
			return
		}
	}
	_ = a.Store.LogAudit(callerUsername(c), "client.create", slug)
	out, err := loadClientDetail(a.Store.DB, row, true)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusCreated, out)
}

type patchClientRequest struct {
	DisplayName *string             `json:"display_name"`
	Status      *store.ClientStatus `json:"status"`
	PlanID      *uint               `json:"plan_id"`
}

// PATCH /api/admin/clients/:id
func (a *App) handlePatchClient(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}
	var row store.Client
	if err := a.Store.DB.First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "cliente não encontrado"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	var req patchClientRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	updates := map[string]any{}
	if req.DisplayName != nil {
		name := strings.TrimSpace(*req.DisplayName)
		if name == "" || len(name) > 200 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "display_name inválido"})
			return
		}
		updates["display_name"] = name
	}
	if req.Status != nil {
		if !req.Status.Valid() {
			c.JSON(http.StatusBadRequest, gin.H{"error": "status inválido"})
			return
		}
		updates["status"] = *req.Status
	}
	if len(updates) > 0 {
		if err := a.Store.DB.Model(&row).Updates(updates).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
			return
		}
		_ = a.Store.DB.First(&row, id)
	}
	if req.PlanID != nil {
		if *req.PlanID == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "plan_id inválido"})
			return
		}
		var plan store.Plan
		if err := a.Store.DB.First(&plan, *req.PlanID).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "plano inválido"})
			return
		}
		_ = a.Store.DB.Model(&store.Subscription{}).
			Where("client_id = ? AND status IN ?", row.ID, []store.SubscriptionStatus{store.SubscriptionActive, store.SubscriptionTrialing}).
			Update("status", store.SubscriptionCanceled)
		sub := store.Subscription{
			ClientID: row.ID, PlanID: plan.ID,
			Status: store.SubscriptionActive, StartedAt: time.Now().UTC(),
		}
		if err := a.Store.DB.Create(&sub).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro ao assinar plano"})
			return
		}
	}
	_ = a.Store.LogAudit(callerUsername(c), "client.patch", row.Slug)
	out, err := loadClientDetail(a.Store.DB, row, true)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, out)
}

type addClientMemberRequest struct {
	UserID uint                   `json:"user_id" binding:"required"`
	Role   store.ClientMemberRole `json:"role"`
}

// POST /api/admin/clients/:id/members
func (a *App) handleAddClientMember(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}
	var client store.Client
	if err := a.Store.DB.First(&client, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "cliente não encontrado"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	var req addClientMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.UserID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id obrigatório"})
		return
	}
	role := req.Role
	if role == "" {
		role = store.ClientMemberMember
	}
	if !role.Valid() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "role inválido"})
		return
	}
	var user store.User
	if err := a.Store.DB.First(&user, req.UserID).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "usuário inválido"})
		return
	}
	row := store.ClientMember{ClientID: client.ID, UserID: user.ID, Role: role}
	if err := a.Store.DB.Where("client_id = ? AND user_id = ?", client.ID, user.ID).FirstOrCreate(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if row.Role != role {
		_ = a.Store.DB.Model(&row).Update("role", role)
		row.Role = role
	}
	_ = a.Store.LogAudit(callerUsername(c), "client.member.add", client.Slug+" "+user.Username)
	_ = store.RehomeDevices(a.Store.DB)
	c.JSON(http.StatusCreated, clientMemberResponse{
		ID: row.ID, UserID: user.ID, Username: user.Username, Role: row.Role, CreatedAt: row.CreatedAt,
	})
}

// DELETE /api/admin/clients/:id/members/:mid
func (a *App) handleDeleteClientMember(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}
	mid, err := strconv.ParseUint(c.Param("mid"), 10, 64)
	if err != nil || mid == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "member id inválido"})
		return
	}
	res := a.Store.DB.Where("id = ? AND client_id = ?", mid, id).Delete(&store.ClientMember{})
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "membro não encontrado"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "client.member.delete", strconv.FormatUint(id, 10)+"/"+strconv.FormatUint(mid, 10))
	c.Status(http.StatusNoContent)
}
