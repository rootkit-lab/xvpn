package api

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/pkgexamples"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

type forkProjectRequest struct {
	Org  string `json:"org"`
	Slug string `json:"slug"`
}

func (a *App) handleForkProject(c *gin.Context) {
	src, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	if src.ArchivedAt != nil {
		c.JSON(http.StatusConflict, gin.H{"error": "não é possível fazer fork de repositório arquivado"})
		return
	}
	var req forkProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	orgSlug := strings.ToLower(strings.TrimSpace(req.Org))
	if orgSlug == "" || !store.ValidOrgSlug(orgSlug) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "org obrigatória (2–20, a-z 0-9 hífen)"})
		return
	}
	if store.ReservedOrgSlug(orgSlug) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "org reservada (rota da home XGIT)"})
		return
	}
	org, okOrg := a.loadOrganization(orgSlug)
	if !okOrg {
		c.JSON(http.StatusBadRequest, gin.H{"error": "organização não encontrada"})
		return
	}
	if !a.canCreateInOrg(user, org.ID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "não é membro desta organização"})
		return
	}
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if slug == "" {
		slug = src.Slug
	}
	if !store.ValidProjectSlug(slug) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slug inválido (2–20, a-z 0-9 hífen)"})
		return
	}
	if store.ReservedProjectSlug(slug) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slug reservado (rota da home XGIT)"})
		return
	}
	if pkgexamples.IsExampleSlug(slug) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slug reservado para exemplos do XGIT"})
		return
	}
	if org.ID == src.OrganizationID && slug == src.Slug {
		c.JSON(http.StatusConflict, gin.H{"error": "destino igual ao repositório de origem"})
		return
	}
	var existing store.Project
	if err := a.Store.DB.Where("organization_id = ? AND slug = ?", org.ID, slug).First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "já existe um projeto com este slug nesta org"})
		return
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}

	root := a.gitDir()
	srcRepo := a.projectRepo(src)
	if root == "" || srcRepo == "" || !forge.Exists(root, srcRepo) {
		c.JSON(http.StatusBadGateway, gin.H{"error": "repositório bare de origem indisponível"})
		return
	}

	parentID := src.ID
	proj, err := a.createProject(user.ID, org, slug, src.Name, src.Description, src.Visibility, src.Network, nil, false, nil, src.DefaultBranch)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	dstRepo := a.projectRepo(proj)
	_ = forge.RemoveBare(root, dstRepo)
	if err := forge.CloneBare(root, srcRepo, dstRepo); err != nil {
		_ = a.Store.DB.Delete(&store.ProjectMember{}, "project_id = ?", proj.ID).Error
		_ = a.Store.DB.Delete(&proj).Error
		_ = forge.RemoveBare(root, dstRepo)
		if errors.Is(err, os.ErrExist) {
			c.JSON(http.StatusConflict, gin.H{"error": "bare já existe no destino"})
			return
		}
		c.JSON(http.StatusBadGateway, gin.H{"error": "falha ao clonar repositório bare"})
		return
	}
	proj.ParentID = &parentID
	if err := a.Store.DB.Model(&proj).Update("parent_id", parentID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if def := strings.TrimSpace(src.DefaultBranch); def != "" {
		_ = forge.SetDefaultBranch(root, dstRepo, def)
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.fork", a.projectRepo(src)+" -> "+dstRepo)
	c.JSON(http.StatusCreated, a.decorateProjectCardWithCounts(user, proj, false))
}
