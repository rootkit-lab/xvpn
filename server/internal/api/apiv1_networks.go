package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/rootkit-lab/xvpn/server/internal/auth"
	"github.com/rootkit-lab/xvpn/server/internal/store"
	"gorm.io/gorm"
)

type v1NetworkResponse struct {
	ID       string `json:"id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	CIDR     string `json:"cidr"`
	System   bool   `json:"system"`
	Exit     bool   `json:"exit"`
	ClientID *uint  `json:"client_id,omitempty"`
}

type createV1NetworkRequest struct {
	Slug       string `json:"slug"`
	Name       string `json:"name"`
	CIDR       string `json:"cidr"`
	Exit       bool   `json:"exit"`
	CorpAccess bool   `json:"corp_access"`
	ClientID   *uint  `json:"client_id"`
}

func v1NetworkResp(n store.OverlayNetwork) v1NetworkResponse {
	return v1NetworkResponse{
		ID: n.PublicID, Slug: n.Slug, Name: n.Name, Kind: n.Kind,
		CIDR: n.CIDR, System: n.System, Exit: n.Exit, ClientID: n.ClientID,
	}
}

// requireV1NetworksRead: JWE viewer+ or ApiKey with networks|hub|*.
func requireV1NetworksRead() gin.HandlerFunc {
	return func(c *gin.Context) {
		if auth.AuthKindFromContext(c) == auth.AuthKindAPIKey {
			auth.RequireAPIKeyAnyScope("networks", "hub")(c)
			return
		}
		auth.RequireRole(store.ViewerUpRoles...)(c)
	}
}

// requireV1NetworksWrite: JWE admin+ or ApiKey with networks|hub|*.
func requireV1NetworksWrite() gin.HandlerFunc {
	return func(c *gin.Context) {
		if auth.AuthKindFromContext(c) == auth.AuthKindAPIKey {
			auth.RequireAPIKeyAnyScope("networks", "hub")(c)
			return
		}
		auth.RequireRole(store.AdminRoles...)(c)
	}
}

func (a *App) handleV1ListNetworks(c *gin.Context) {
	p := parsePage(c)
	q := a.Store.DB.Model(&store.OverlayNetwork{})
	if p.Q != "" {
		q = q.Where("slug LIKE ? OR name LIKE ? OR public_id LIKE ?", p.like(), p.like(), p.like())
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro listando networks"})
		return
	}
	var list []store.OverlayNetwork
	if err := p.apply(q.Order("id desc")).Find(&list).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro listando networks"})
		return
	}
	out := make([]v1NetworkResponse, 0, len(list))
	for _, n := range list {
		if n.PublicID == "" {
			_ = store.EnsureOverlayPublicIDs(a.Store.DB)
			_ = a.Store.DB.First(&n, n.ID).Error
		}
		out = append(out, v1NetworkResp(n))
	}
	writePage(c, out, total, p)
}

func (a *App) handleV1GetNetwork(c *gin.Context) {
	n, err := a.findNetworkByPublicID(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "network não encontrada"})
		return
	}
	c.JSON(http.StatusOK, v1NetworkResp(*n))
}

func (a *App) handleV1CreateNetwork(c *gin.Context) {
	var req createV1NetworkRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if !store.ValidProjectSlug(slug) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slug inválido"})
		return
	}
	if slug == "infra" || slug == "users" {
		c.JSON(http.StatusConflict, gin.H{"error": "slug reservado"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = slug
	}
	clientID := req.ClientID
	if auth.AuthKindFromContext(c) == auth.AuthKindAPIKey {
		if v, ok := c.Get(auth.ContextServiceAccountPID); ok {
			if pid, ok := v.(string); ok && pid != "" {
				var sa store.ServiceAccount
				if err := a.Store.DB.Where("public_id = ?", pid).First(&sa).Error; err == nil && sa.ClientID != nil {
					clientID = sa.ClientID
				}
			}
		}
	}
	var existing []store.OverlayNetwork
	if err := a.Store.DB.Find(&existing).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	cidr := strings.TrimSpace(req.CIDR)
	if cidr == "" {
		next, err := store.NextCustomCIDR(existing)
		if err != nil {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		cidr = next
	}
	if err := store.ValidateOverlayCIDR(store.NetworkKindCustom, cidr, existing); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	pid, err := store.NewPublicID(store.PrefixNetwork)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	row := store.OverlayNetwork{
		PublicID: pid, ClientID: clientID,
		Slug: slug, Name: name, Kind: store.NetworkKindCustom,
		CIDR: cidr, System: false, Exit: req.Exit,
	}
	if err := a.Store.DB.Create(&row).Error; err != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "rede já existe"})
		return
	}
	if req.CorpAccess {
		if err := a.addCorpRulesFrom(row.ID); err != nil {
			_ = a.Store.DB.Where("src_network_id = ?", row.ID).Delete(&store.NetworkRule{}).Error
			_ = a.Store.DB.Delete(&row).Error
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
			return
		}
	}
	if err := a.applyOverlayOrRollback(c.Request.Context(), func() {
		_ = a.Store.DB.Where("src_network_id = ?", row.ID).Delete(&store.NetworkRule{}).Error
		_ = a.Store.DB.Delete(&row).Error
	}); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	_ = a.logV1Audit(c, "network.create", "id="+row.PublicID+" slug="+slug, clientID)
	c.JSON(http.StatusCreated, v1NetworkResp(row))
}

func (a *App) findNetworkByPublicID(id string) (*store.OverlayNetwork, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return nil, gorm.ErrRecordNotFound
	}
	var n store.OverlayNetwork
	if err := a.Store.DB.Where("public_id = ?", id).First(&n).Error; err != nil {
		return nil, err
	}
	return &n, nil
}
