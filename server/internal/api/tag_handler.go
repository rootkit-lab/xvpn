package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/rootkit-lab/xvpn/server/internal/forge"
)

type createProjectTagRequest struct {
	Name string `json:"name"`
	Ref  string `json:"ref"`
}

func (a *App) handleCreateProjectTag(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para criar tag"})
		return
	}
	var req createProjectTagRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	name := strings.TrimSpace(req.Name)
	ref := strings.TrimSpace(req.Ref)
	if name == "" || ref == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name e ref são obrigatórios"})
		return
	}
	sha, err := forge.RevParse(a.gitDir(), a.projectRepo(proj), ref)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ref não encontrada"})
		return
	}
	if err := forge.CreateTag(a.gitDir(), a.projectRepo(proj), name, sha); err != nil {
		switch {
		case errors.Is(err, forge.ErrTagExists):
			c.JSON(http.StatusConflict, gin.H{"error": "tag já existe"})
		case errors.Is(err, forge.ErrInvalidBranch), errors.Is(err, forge.ErrBranchMissing):
			c.JSON(http.StatusBadRequest, gin.H{"error": "tag ou commit inválido"})
		default:
			c.JSON(http.StatusBadGateway, gin.H{"error": "falha ao criar tag"})
		}
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.tag.create", proj.Slug+" "+name)
	c.JSON(http.StatusCreated, gin.H{"name": name, "sha": sha})
}
