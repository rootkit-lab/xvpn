package api

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

const maxDeployKeysPerProject = 20

type deployKeyJSON struct {
	ID          uint    `json:"id"`
	Title       string  `json:"title"`
	Fingerprint string  `json:"fingerprint"`
	ReadOnly    bool    `json:"read_only"`
	LastUsedAt  *string `json:"last_used_at,omitempty"`
	CreatedAt   string  `json:"created_at"`
}

type createDeployKeyRequest struct {
	Title     string `json:"title"`
	PublicKey string `json:"public_key"`
	ReadOnly  *bool  `json:"read_only"`
}

func toDeployKeyJSON(k store.ProjectDeployKey) deployKeyJSON {
	out := deployKeyJSON{
		ID:          k.ID,
		Title:       k.Title,
		Fingerprint: k.Fingerprint,
		ReadOnly:    k.ReadOnly,
		CreatedAt:   k.CreatedAt.UTC().Format(time.RFC3339),
	}
	if k.LastUsedAt != nil {
		s := k.LastUsedAt.UTC().Format(time.RFC3339)
		out.LastUsedAt = &s
	}
	return out
}

func (a *App) requireDeployKeyMaintainer(c *gin.Context) (store.Project, store.User, bool) {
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

func (a *App) handleListProjectDeployKeys(c *gin.Context) {
	proj, _, ok := a.requireDeployKeyMaintainer(c)
	if !ok {
		return
	}
	var rows []store.ProjectDeployKey
	if err := a.Store.DB.Where("project_id = ?", proj.ID).Order("id asc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]deployKeyJSON, 0, len(rows))
	for _, k := range rows {
		items = append(items, toDeployKeyJSON(k))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleCreateProjectDeployKey(c *gin.Context) {
	proj, user, ok := a.requireDeployKeyMaintainer(c)
	if !ok {
		return
	}
	var req createDeployKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || len(title) > 255 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "título inválido"})
		return
	}
	key, err := normalizeSingleSSHPublicKey(req.PublicKey)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	readOnly := true
	if req.ReadOnly != nil {
		readOnly = *req.ReadOnly
	}
	var count int64
	_ = a.Store.DB.Model(&store.ProjectDeployKey{}).Where("project_id = ?", proj.ID).Count(&count).Error
	if count >= maxDeployKeysPerProject {
		c.JSON(http.StatusBadRequest, gin.H{"error": "limite de deploy keys atingido"})
		return
	}
	fp := sshKeyFingerprint(key)
	var clash store.ProjectDeployKey
	if err := a.Store.DB.Where("project_id = ? AND fingerprint = ?", proj.ID, fp).First(&clash).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "chave já cadastrada neste repositório"})
		return
	}
	row := store.ProjectDeployKey{
		ProjectID:   proj.ID,
		Title:       title,
		PublicKey:   key,
		Fingerprint: fp,
		ReadOnly:    readOnly,
	}
	if err := a.Store.DB.Create(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if err := a.applyForgeAuthorizedKeys(c.Request.Context()); err != nil {
		_ = a.Store.DB.Delete(&row)
		c.JSON(http.StatusBadGateway, gin.H{"error": "falha ao aplicar authorized_keys: " + provisionerErrMsg(err)})
		return
	}
	_ = a.Store.LogAudit(user.Username, "project.deploy_key.create",
		fmt.Sprintf("%s fp=%s read_only=%v", a.projectRepo(proj), fp, readOnly))
	c.JSON(http.StatusCreated, toDeployKeyJSON(row))
}

func (a *App) handleDeleteProjectDeployKey(c *gin.Context) {
	proj, user, ok := a.requireDeployKeyMaintainer(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}
	var row store.ProjectDeployKey
	if err := a.Store.DB.Where("id = ? AND project_id = ?", id, proj.ID).First(&row).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "deploy key não encontrada"})
		return
	}
	if err := a.Store.DB.Delete(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if err := a.applyForgeAuthorizedKeys(c.Request.Context()); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "chave removida, mas falha ao aplicar: " + provisionerErrMsg(err)})
		return
	}
	_ = a.Store.LogAudit(user.Username, "project.deploy_key.delete",
		fmt.Sprintf("%s fp=%s", a.projectRepo(proj), row.Fingerprint))
	c.Status(http.StatusNoContent)
}
