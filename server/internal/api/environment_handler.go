package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

type environmentJSON struct {
	ID                uint     `json:"id"`
	Name              string   `json:"name"`
	RequiredReviewers []string `json:"required_reviewers"`
	CreatedAt         string   `json:"created_at"`
	UpdatedAt         string   `json:"updated_at"`
}

type createEnvironmentRequest struct {
	Name              string   `json:"name"`
	RequiredReviewers []string `json:"required_reviewers"`
}

type patchEnvironmentRequest struct {
	Name              *string  `json:"name"`
	RequiredReviewers []string `json:"required_reviewers"`
}

func (a *App) environmentToJSON(e store.ProjectEnvironment) environmentJSON {
	revs := e.RequiredReviewers
	if revs == nil {
		revs = []string{}
	}
	return environmentJSON{
		ID:                e.ID,
		Name:              e.Name,
		RequiredReviewers: revs,
		CreatedAt:         e.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		UpdatedAt:         e.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
}

func (a *App) requireEnvironmentMaintainer(c *gin.Context) (store.Project, store.User, bool) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return proj, user, false
	}
	if !a.canMaintainerWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return proj, user, false
	}
	return proj, user, true
}

func (a *App) loadProjectEnvironment(c *gin.Context, proj store.Project) (store.ProjectEnvironment, bool) {
	name := store.NormalizeEnvironmentName(c.Param("name"))
	if !store.ValidEnvironmentName(name) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nome inválido"})
		return store.ProjectEnvironment{}, false
	}
	var env store.ProjectEnvironment
	if err := a.Store.DB.Where("project_id = ? AND name = ?", proj.ID, name).First(&env).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "environment não encontrado"})
		return store.ProjectEnvironment{}, false
	}
	return env, true
}

func (a *App) handleListProjectEnvironments(c *gin.Context) {
	proj, _, ok := a.requireEnvironmentMaintainer(c)
	if !ok {
		return
	}
	var rows []store.ProjectEnvironment
	if err := a.Store.DB.Where("project_id = ?", proj.ID).Order("name asc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao listar environments"})
		return
	}
	out := make([]environmentJSON, 0, len(rows))
	for _, e := range rows {
		out = append(out, a.environmentToJSON(e))
	}
	c.JSON(http.StatusOK, gin.H{"items": out})
}

func (a *App) handleCreateProjectEnvironment(c *gin.Context) {
	proj, _, ok := a.requireEnvironmentMaintainer(c)
	if !ok {
		return
	}
	var req createEnvironmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payload inválido"})
		return
	}
	name := store.NormalizeEnvironmentName(req.Name)
	if !store.ValidEnvironmentName(name) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nome de environment inválido"})
		return
	}
	var n int64
	_ = a.Store.DB.Model(&store.ProjectEnvironment{}).Where("project_id = ?", proj.ID).Count(&n).Error
	if n >= store.MaxProjectEnvironments {
		c.JSON(http.StatusBadRequest, gin.H{"error": "limite de environments atingido"})
		return
	}
	var exists int64
	_ = a.Store.DB.Model(&store.ProjectEnvironment{}).Where("project_id = ? AND name = ?", proj.ID, name).Count(&exists).Error
	if exists > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "environment já existe"})
		return
	}
	revs := normalizeReviewers(req.RequiredReviewers)
	env := store.ProjectEnvironment{
		ProjectID:         proj.ID,
		Name:              name,
		RequiredReviewers: revs,
	}
	if err := a.Store.DB.Create(&env).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao criar environment"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.environment.create", a.projectRepo(proj))
	c.JSON(http.StatusCreated, a.environmentToJSON(env))
}

func (a *App) handleGetProjectEnvironment(c *gin.Context) {
	proj, _, ok := a.requireEnvironmentMaintainer(c)
	if !ok {
		return
	}
	env, ok := a.loadProjectEnvironment(c, proj)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, a.environmentToJSON(env))
}

func (a *App) handlePatchProjectEnvironment(c *gin.Context) {
	proj, _, ok := a.requireEnvironmentMaintainer(c)
	if !ok {
		return
	}
	env, ok := a.loadProjectEnvironment(c, proj)
	if !ok {
		return
	}
	var req patchEnvironmentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payload inválido"})
		return
	}
	changed := false
	if req.Name != nil {
		name := store.NormalizeEnvironmentName(*req.Name)
		if !store.ValidEnvironmentName(name) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "nome de environment inválido"})
			return
		}
		if name != env.Name {
			var exists int64
			_ = a.Store.DB.Model(&store.ProjectEnvironment{}).
				Where("project_id = ? AND name = ? AND id <> ?", proj.ID, name, env.ID).
				Count(&exists).Error
			if exists > 0 {
				c.JSON(http.StatusConflict, gin.H{"error": "environment já existe"})
				return
			}
			env.Name = name
			changed = true
		}
	}
	if req.RequiredReviewers != nil {
		env.RequiredReviewers = normalizeReviewers(req.RequiredReviewers)
		changed = true
	}
	if !changed {
		c.JSON(http.StatusOK, a.environmentToJSON(env))
		return
	}
	if err := a.Store.DB.Save(&env).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao atualizar environment"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.environment.update", a.projectRepo(proj))
	c.JSON(http.StatusOK, a.environmentToJSON(env))
}

func (a *App) handleDeleteProjectEnvironment(c *gin.Context) {
	proj, _, ok := a.requireEnvironmentMaintainer(c)
	if !ok {
		return
	}
	env, ok := a.loadProjectEnvironment(c, proj)
	if !ok {
		return
	}
	_ = a.Store.DB.Where("project_id = ? AND environment_id = ?", proj.ID, env.ID).Delete(&store.ProjectEnv{}).Error
	if err := a.Store.DB.Delete(&env).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao remover environment"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.environment.delete", a.projectRepo(proj))
	c.Status(http.StatusNoContent)
}

// handleGetEnvironmentSecrets / handlePutEnvironmentSecrets — aliases de
// /actions/envs?environment=NAME via path /environments/:name/secrets.
func (a *App) handleGetEnvironmentSecrets(c *gin.Context) {
	a.handleGetProjectCodespaceEnvs(c)
}

func (a *App) handlePutEnvironmentSecrets(c *gin.Context) {
	a.handlePutProjectCodespaceEnvs(c)
}

func normalizeReviewers(in []string) []string {
	if in == nil {
		return []string{}
	}
	out := make([]string, 0, len(in))
	seen := map[string]struct{}{}
	for _, r := range in {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		if _, ok := seen[r]; ok {
			continue
		}
		seen[r] = struct{}{}
		out = append(out, r)
	}
	return out
}
