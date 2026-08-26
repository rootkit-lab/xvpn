package api

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

type releaseJSON struct {
	ID          uint       `json:"id"`
	TagName     string     `json:"tag_name"`
	Name        string     `json:"name"`
	Body        string     `json:"body"`
	Draft       bool       `json:"draft"`
	Prerelease  bool       `json:"prerelease"`
	Target      string     `json:"target"`
	SHA         string     `json:"sha"`
	AuthorID    uint       `json:"author_id"`
	Author      string     `json:"author"`
	PublishedAt *time.Time `json:"published_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	CanWrite    bool       `json:"can_write,omitempty"`
}

type createReleaseRequest struct {
	TagName    string `json:"tag_name"`
	Target     string `json:"target"`
	Name       string `json:"name"`
	Body       string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

type patchReleaseRequest struct {
	Name       *string `json:"name"`
	Body       *string `json:"body"`
	Draft      *bool   `json:"draft"`
	Prerelease *bool   `json:"prerelease"`
}

type projectTagJSON struct {
	Name       string `json:"name"`
	SHA        string `json:"sha,omitempty"`
	HasRelease bool   `json:"has_release"`
}

func releaseTagParam(c *gin.Context) string {
	raw := strings.TrimSpace(c.Param("tag"))
	if raw == "" {
		return ""
	}
	if decoded, err := url.PathUnescape(raw); err == nil {
		return strings.TrimSpace(decoded)
	}
	return raw
}

func (a *App) releaseJSON(proj store.Project, user store.User, rel store.ProjectRelease) releaseJSON {
	out := releaseJSON{
		ID:          rel.ID,
		TagName:     rel.TagName,
		Name:        rel.Name,
		Body:        rel.Body,
		Draft:       rel.Draft,
		Prerelease:  rel.Prerelease,
		Target:      rel.Target,
		SHA:         rel.SHA,
		AuthorID:    rel.AuthorID,
		PublishedAt: rel.PublishedAt,
		CreatedAt:   rel.CreatedAt,
		UpdatedAt:   rel.UpdatedAt,
		CanWrite:    a.canGitPush(user, proj),
	}
	var author store.User
	if a.Store.DB.First(&author, rel.AuthorID).Error == nil {
		out.Author = author.Username
	}
	return out
}

func (a *App) loadReleaseByTag(c *gin.Context) (store.Project, store.User, store.ProjectRelease, bool) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return store.Project{}, store.User{}, store.ProjectRelease{}, false
	}
	tag := releaseTagParam(c)
	if tag == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "tag inválida"})
		return proj, user, store.ProjectRelease{}, false
	}
	var rel store.ProjectRelease
	if err := a.Store.DB.Where("project_id = ? AND tag_name = ?", proj.ID, tag).First(&rel).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "release não encontrada"})
		return proj, user, store.ProjectRelease{}, false
	}
	if rel.Draft && !a.canMaintainerWrite(user, proj) && user.ID != rel.AuthorID {
		c.JSON(http.StatusNotFound, gin.H{"error": "release não encontrada"})
		return proj, user, store.ProjectRelease{}, false
	}
	return proj, user, rel, true
}

func (a *App) persistProjectRelease(
	proj store.Project,
	user store.User,
	tag, target, sha, name, body string,
	draft, prerelease bool,
) (store.ProjectRelease, error) {
	if name == "" {
		name = tag
	}
	var publishedAt *time.Time
	if !draft {
		now := time.Now().UTC()
		publishedAt = &now
	}
	rel := store.ProjectRelease{
		ProjectID:   proj.ID,
		TagName:     tag,
		Name:        name,
		Body:        body,
		Draft:       draft,
		Prerelease:  prerelease,
		Target:      target,
		SHA:         sha,
		AuthorID:    user.ID,
		PublishedAt: publishedAt,
	}
	if err := a.Store.DB.Create(&rel).Error; err != nil {
		return store.ProjectRelease{}, err
	}
	return rel, nil
}

func (a *App) handleListReleases(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	q := a.Store.DB.Where("project_id = ?", proj.ID)
	if !a.canMaintainerWrite(user, proj) {
		q = q.Where("draft = ? OR author_id = ?", false, user.ID)
	}
	var rows []store.ProjectRelease
	if err := q.Order("draft asc, id desc").Limit(100).Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]releaseJSON, 0, len(rows))
	for _, rel := range rows {
		items = append(items, a.releaseJSON(proj, user, rel))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleGetRelease(c *gin.Context) {
	proj, user, rel, ok := a.loadReleaseByTag(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, a.releaseJSON(proj, user, rel))
}

func (a *App) handleCreateRelease(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para criar release"})
		return
	}
	var req createReleaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	tag := strings.TrimSpace(req.TagName)
	if tag == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "tag_name é obrigatório"})
		return
	}
	var existing store.ProjectRelease
	err := a.Store.DB.Where("project_id = ? AND tag_name = ?", proj.ID, tag).First(&existing).Error
	if err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "release já existe para esta tag"})
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}

	target := strings.TrimSpace(req.Target)
	repo := a.projectRepo(proj)
	var sha string
	if target == "" {
		existingSHA, tagErr := forge.RevParseTag(a.gitDir(), repo, tag)
		if tagErr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "target é obrigatório quando a tag ainda não existe"})
			return
		}
		sha = existingSHA
		target = tag
	} else {
		var revErr error
		sha, revErr = forge.RevParse(a.gitDir(), repo, target)
		if revErr != nil {
			sha, revErr = forge.RevParseRaw(a.gitDir(), repo, target)
			if revErr != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "target não encontrado"})
				return
			}
		}
		if createErr := forge.CreateTag(a.gitDir(), repo, tag, sha); createErr != nil && !errors.Is(createErr, forge.ErrTagExists) {
			switch {
			case errors.Is(createErr, forge.ErrInvalidBranch), errors.Is(createErr, forge.ErrBranchMissing):
				c.JSON(http.StatusBadRequest, gin.H{"error": "tag ou commit inválido"})
			default:
				c.JSON(http.StatusBadGateway, gin.H{"error": "falha ao criar tag"})
			}
			return
		}
		if tagSHA, tagErr := forge.RevParseTag(a.gitDir(), repo, tag); tagErr == nil {
			sha = tagSHA
		}
	}

	rel, err := a.persistProjectRelease(proj, user, tag, target, sha, strings.TrimSpace(req.Name), req.Body, req.Draft, req.Prerelease)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao gravar release"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.release.create", proj.Slug+" "+tag)
	action := "published"
	if rel.Draft {
		action = "created"
	}
	a.dispatchWebhooks(proj, store.WebhookEventRelease, map[string]any{
		"action": action,
		"release": map[string]any{
			"tag_name":   rel.TagName,
			"name":       rel.Name,
			"body":       rel.Body,
			"draft":      rel.Draft,
			"prerelease": rel.Prerelease,
			"target":     rel.Target,
			"html_url":   "/" + a.projectRepo(proj) + "/releases/" + url.PathEscape(rel.TagName),
		},
	})
	c.JSON(http.StatusCreated, a.releaseJSON(proj, user, rel))
}

func (a *App) handlePatchRelease(c *gin.Context) {
	proj, user, rel, ok := a.loadReleaseByTag(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para editar release"})
		return
	}
	var req patchReleaseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	wasDraft := rel.Draft
	if req.Name != nil {
		rel.Name = strings.TrimSpace(*req.Name)
		if rel.Name == "" {
			rel.Name = rel.TagName
		}
	}
	if req.Body != nil {
		rel.Body = *req.Body
	}
	if req.Draft != nil {
		rel.Draft = *req.Draft
	}
	if req.Prerelease != nil {
		rel.Prerelease = *req.Prerelease
	}
	if wasDraft && !rel.Draft && rel.PublishedAt == nil {
		now := time.Now().UTC()
		rel.PublishedAt = &now
	}
	if rel.Draft {
		rel.PublishedAt = nil
	}
	if err := a.Store.DB.Save(&rel).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao atualizar release"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.release.patch", proj.Slug+" "+rel.TagName)
	c.JSON(http.StatusOK, a.releaseJSON(proj, user, rel))
}

func (a *App) handleDeleteRelease(c *gin.Context) {
	proj, user, rel, ok := a.loadReleaseByTag(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para apagar release"})
		return
	}
	if err := a.Store.DB.Delete(&rel).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao apagar release"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.release.delete", proj.Slug+" "+rel.TagName+" (tag git preservada)")
	c.Status(http.StatusNoContent)
}

func (a *App) handleListProjectTags(c *gin.Context) {
	proj, _, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	names, err := forge.ListTags(a.gitDir(), a.projectRepo(proj))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "falha ao listar tags"})
		return
	}
	var releases []store.ProjectRelease
	_ = a.Store.DB.Where("project_id = ?", proj.ID).Find(&releases).Error
	hasRelease := make(map[string]bool, len(releases))
	for _, r := range releases {
		hasRelease[r.TagName] = true
	}
	items := make([]projectTagJSON, 0, len(names))
	for _, name := range names {
		item := projectTagJSON{Name: name, HasRelease: hasRelease[name]}
		if sha, err := forge.RevParseTag(a.gitDir(), a.projectRepo(proj), name); err == nil {
			item.SHA = sha
		}
		items = append(items, item)
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}
