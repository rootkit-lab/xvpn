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
	maxIssueAttachmentBytes = 8 << 20 // 8 MiB
	maxIssueAttachments     = 10
)

var allowedIssueAttachmentMIME = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/gif":  true,
	"image/webp": true,
}

type issueAttachmentJSON struct {
	ID          uint      `json:"id"`
	Name        string    `json:"name"`
	URL         string    `json:"url"`
	ContentType string    `json:"content_type"`
	SizeBytes   int64     `json:"size_bytes"`
	CreatedAt   time.Time `json:"created_at"`
}

func issueAttachmentURL(org, slug string, issueNumber, id uint) string {
	return fmt.Sprintf("/api/projects/%s/%s/issues/%d/attachments/%d", org, slug, issueNumber, id)
}

func toIssueAttachmentJSON(org, slug string, att store.IssueAttachment) issueAttachmentJSON {
	return issueAttachmentJSON{
		ID:          att.ID,
		Name:        att.Filename,
		URL:         issueAttachmentURL(org, slug, att.IssueNumber, att.ID),
		ContentType: att.Mime,
		SizeBytes:   att.SizeBytes,
		CreatedAt:   att.CreatedAt,
	}
}

func sniffIssueAttachmentMIME(name string) string {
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

func (a *App) handleListIssueAttachments(c *gin.Context) {
	proj, _, issue, ok := a.loadIssue(c)
	if !ok {
		return
	}
	var rows []store.IssueAttachment
	if err := a.Store.DB.Where("project_id = ? AND issue_number = ?", proj.ID, issue.Number).
		Order("id asc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]issueAttachmentJSON, 0, len(rows))
	org := a.projectOrgSlug(proj)
	for _, row := range rows {
		items = append(items, toIssueAttachmentJSON(org, proj.Slug, row))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleUploadIssueAttachment(c *gin.Context) {
	if a.IssueAttachments == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "armazenamento de anexos indisponível"})
		return
	}
	proj, user, issue, ok := a.loadIssue(c)
	if !ok {
		return
	}
	if !a.canReporterWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para anexar"})
		return
	}

	var n int64
	if err := a.Store.DB.Model(&store.IssueAttachment{}).
		Where("project_id = ? AND issue_number = ?", proj.ID, issue.Number).
		Count(&n).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if n >= maxIssueAttachments {
		c.JSON(http.StatusBadRequest, gin.H{"error": "quota de anexos da issue atingida"})
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxIssueAttachmentBytes+1<<20)
	fh, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "arquivo é obrigatório"})
		return
	}
	if fh.Size > maxIssueAttachmentBytes {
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

	result, err := a.IssueAttachments.Put(io.LimitReader(src, maxIssueAttachmentBytes+1))
	if err != nil {
		if err == marketplace.ErrAssetTooLarge {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "arquivo excede 8 MB"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if result.Size > maxIssueAttachmentBytes {
		_ = a.IssueAttachments.Remove(result.RelPath)
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "arquivo excede 8 MB"})
		return
	}

	att := store.IssueAttachment{
		ProjectID:   proj.ID,
		IssueNumber: issue.Number,
		UploaderID:  user.ID,
		StoragePath: result.RelPath,
		Filename:    sanitizeFilename(fh.Filename),
		Mime:        mime,
		SizeBytes:   result.Size,
		SHA256:      result.SHA256,
	}
	if err := a.Store.DB.Create(&att).Error; err != nil {
		_ = a.IssueAttachments.Remove(result.RelPath)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.issue.attachment", fmt.Sprintf("%s#%d/%d", proj.Slug, issue.Number, att.ID))
	c.JSON(http.StatusCreated, toIssueAttachmentJSON(a.projectOrgSlug(proj), proj.Slug, att))
}

func (a *App) handleDownloadIssueAttachment(c *gin.Context) {
	if a.IssueAttachments == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "armazenamento de anexos indisponível"})
		return
	}
	proj, _, issue, ok := a.loadIssue(c)
	if !ok {
		return
	}
	var id uint
	if _, err := parseUintParam(c, "id", &id); err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "anexo inválido"})
		return
	}
	var att store.IssueAttachment
	if err := a.Store.DB.Where("id = ? AND project_id = ? AND issue_number = ?", id, proj.ID, issue.Number).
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
