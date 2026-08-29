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

type createPlanRequest struct {
	Slug         string              `json:"slug" binding:"required"`
	Name         string              `json:"name" binding:"required"`
	Entitlements []store.Entitlement `json:"entitlements"`
	Active       *bool               `json:"active"`
}

type patchPlanRequest struct {
	Name         *string              `json:"name"`
	Entitlements *[]store.Entitlement `json:"entitlements"`
	Active       *bool                `json:"active"`
}

func normalizeEntitlements(in []store.Entitlement) ([]store.Entitlement, error) {
	if in == nil {
		return []store.Entitlement{}, nil
	}
	seen := map[store.EntitlementProduct]struct{}{}
	out := make([]store.Entitlement, 0, len(in))
	for _, e := range in {
		if !e.Product.Valid() {
			return nil, errors.New("entitlement product inválido")
		}
		if e.Limit < 0 {
			return nil, errors.New("limit inválido")
		}
		if _, ok := seen[e.Product]; ok {
			continue
		}
		seen[e.Product] = struct{}{}
		out = append(out, e)
	}
	return out, nil
}

// GET /api/admin/plans
func (a *App) handleListPlans(c *gin.Context) {
	p := parsePage(c)
	q := a.Store.DB.Model(&store.Plan{})
	if p.Q != "" {
		q = q.Where("slug LIKE ? OR name LIKE ?", p.like(), p.like())
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	var rows []store.Plan
	if err := p.apply(q.Order("id")).Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]planResponse, 0, len(rows))
	for _, row := range rows {
		items = append(items, toPlanResponse(row))
	}
	writePage(c, items, total, p)
}

// GET /api/admin/plans/:id
func (a *App) handleGetPlan(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}
	var row store.Plan
	if err := a.Store.DB.First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "plano não encontrado"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, toPlanResponse(row))
}

// POST /api/admin/plans
func (a *App) handleCreatePlan(c *gin.Context) {
	var req createPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slug e name são obrigatórios"})
		return
	}
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	name := strings.TrimSpace(req.Name)
	if !store.ValidProjectSlug(slug) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slug inválido"})
		return
	}
	if name == "" || len(name) > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name inválido"})
		return
	}
	ents, err := normalizeEntitlements(req.Entitlements)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	active := true
	if req.Active != nil {
		active = *req.Active
	}
	row := store.Plan{Slug: slug, Name: name, Entitlements: ents, Active: active}
	if err := a.Store.DB.Create(&row).Error; err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			c.JSON(http.StatusConflict, gin.H{"error": "slug já existe"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "plan.create", slug)
	c.JSON(http.StatusCreated, toPlanResponse(row))
}

// PATCH /api/admin/plans/:id
func (a *App) handlePatchPlan(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}
	var row store.Plan
	if err := a.Store.DB.First(&row, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "plano não encontrado"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	var req patchPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" || len(name) > 200 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "name inválido"})
			return
		}
		row.Name = name
	}
	if req.Entitlements != nil {
		ents, err := normalizeEntitlements(*req.Entitlements)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		row.Entitlements = ents
	}
	if req.Active != nil {
		row.Active = *req.Active
	}
	if err := a.Store.DB.Save(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "plan.patch", row.Slug)
	c.JSON(http.StatusOK, toPlanResponse(row))
}
