package api

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/rootkit-lab/xvpn/server/internal/marketplace"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

const (
	maxDiscussionAttachmentBytes = 8 << 20
	maxDiscussionAttachments     = 10
)

type discussionAttachmentJSON struct {
	ID          uint      `json:"id"`
	Name        string    `json:"name"`
	URL         string    `json:"url"`
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
	CreatedAt   time.Time `json:"created_at"`
}

func discussionAttachmentURL(org, slug string, discussionNumber, id uint) string {
	return fmt.Sprintf("/api/projects/%s/%s/discussions/%d/attachments/%d", org, slug, discussionNumber, id)
}

func toDiscussionAttachmentJSON(org, slug string, att store.DiscussionAttachment) discussionAttachmentJSON {
	return discussionAttachmentJSON{
		ID:          att.ID,
		Name:        att.Filename,
		URL:         discussionAttachmentURL(org, slug, att.DiscussionNumber, att.ID),
		ContentType: att.Mime,
		SizeBytes:   att.SizeBytes,
		CreatedAt:   att.CreatedAt,
	}
}

func (a *App) handleListDiscussionAttachments(c *gin.Context) {
	proj, _, disc, ok := a.loadDiscussion(c)
	if !ok {
		return
	}
	var rows []store.DiscussionAttachment
	if err := a.Store.DB.Where("project_id = ? AND discussion_number = ?", proj.ID, disc.Number).
		Order("id asc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]discussionAttachmentJSON, 0, len(rows))
	org := a.projectOrgSlug(proj)
	for _, row := range rows {
		items = append(items, toDiscussionAttachmentJSON(org, proj.Slug, row))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleUploadDiscussionAttachment(c *gin.Context) {
	if a.IssueAttachments == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "armazenamento de anexos indisponível"})
		return
	}
	proj, user, disc, ok := a.loadDiscussion(c)
	if !ok {
		return
	}
	if disc.Locked {
		c.JSON(http.StatusForbidden, gin.H{"error": "discussion bloqueada"})
		return
	}
	if !a.canReporterWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para anexar"})
		return
	}
	var n int64
	if err := a.Store.DB.Model(&store.DiscussionAttachment{}).
		Where("project_id = ? AND discussion_number = ?", proj.ID, disc.Number).
		Count(&n).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if n >= maxDiscussionAttachments {
		c.JSON(http.StatusBadRequest, gin.H{"error": "quota de anexos atingida"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxDiscussionAttachmentBytes+1<<20)
	fh, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "arquivo é obrigatório"})
		return
	}
	if fh.Size > maxDiscussionAttachmentBytes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "arquivo excede 8 MB"})
		return
	}
	src, err := fh.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "não foi possível ler o arquivo"})
		return
	}
	defer src.Close()

	mime := normalizeSocialMIME(fh.Header.Get("Content-Type"))
	if mime == "" {
		mime = sniffIssueAttachmentMIME(fh.Filename)
	}
	if !allowedIssueAttachmentMIME[mime] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "tipo de arquivo não permitido"})
		return
	}
	result, err := a.IssueAttachments.Put(io.LimitReader(src, maxDiscussionAttachmentBytes+1))
	if err != nil {
		if err == marketplace.ErrAssetTooLarge {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "arquivo excede 8 MB"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if result.Size > maxDiscussionAttachmentBytes {
		_ = a.IssueAttachments.Remove(result.RelPath)
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "arquivo excede 8 MB"})
		return
	}
	att := store.DiscussionAttachment{
		ProjectID:        proj.ID,
		DiscussionNumber: disc.Number,
		UploaderID:       user.ID,
		StoragePath:      result.RelPath,
		Filename:         sanitizeFilename(fh.Filename),
		Mime:             mime,
		SizeBytes:        result.Size,
		SHA256:           result.SHA256,
	}
	if err := a.Store.DB.Create(&att).Error; err != nil {
		_ = a.IssueAttachments.Remove(result.RelPath)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.discussion.attachment", fmt.Sprintf("%s#%d/%d", proj.Slug, disc.Number, att.ID))
	c.JSON(http.StatusCreated, toDiscussionAttachmentJSON(a.projectOrgSlug(proj), proj.Slug, att))
}

func (a *App) handleDownloadDiscussionAttachment(c *gin.Context) {
	if a.IssueAttachments == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "armazenamento de anexos indisponível"})
		return
	}
	proj, _, disc, ok := a.loadDiscussion(c)
	if !ok {
		return
	}
	var id uint
	if _, err := parseUintParam(c, "id", &id); err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "anexo inválido"})
		return
	}
	var att store.DiscussionAttachment
	if err := a.Store.DB.Where("id = ? AND project_id = ? AND discussion_number = ?", id, proj.ID, disc.Number).
		First(&att).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "anexo não encontrado"})
		return
	}
	abs, err := a.IssueAttachments.AbsPath(att.StoragePath)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	if att.Mime != "" {
		c.Header("Content-Type", att.Mime)
	}
	c.Header("Content-Disposition", `inline; filename="`+sanitizeFilename(att.Filename)+`"`)
	c.File(abs)
}

func sniffDiscussionAttachmentMIME(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	default:
		return ""
	}
}
