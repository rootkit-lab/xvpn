package api

import (
	"errors"
	"io"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/rootkit-lab/xvpn/server/internal/auth"
	"github.com/rootkit-lab/xvpn/server/internal/objectstore"
	"github.com/rootkit-lab/xvpn/server/internal/store"
	"gorm.io/gorm"
)

// objectResponse is the JSON envelope for upload / meta.
type objectResponse struct {
	SHA256      string    `json:"sha256"`
	Size        int64     `json:"size"`
	Prefix      string    `json:"prefix"`
	ContentType string    `json:"content_type"`
	URL         string    `json:"url"`
	RelPath     string    `json:"rel_path"`
	HubID       string    `json:"hub_id,omitempty"`
	ClientID    string    `json:"client_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	Deduped     bool      `json:"deduped,omitempty"`
}

func objectURL(sha string) string {
	return path.Join("/api/v1/objects", sha)
}

func objectToResp(m *store.ObjectMeta) objectResponse {
	return objectResponse{
		SHA256: m.SHA256, Size: m.Size, Prefix: m.Prefix,
		ContentType: m.ContentType, URL: objectURL(m.SHA256),
		RelPath: m.RelPath, HubID: m.HubID, ClientID: m.ClientTag,
		CreatedAt: m.CreatedAt,
	}
}

// requireV1ObjectsRead: JWE viewer+ or ApiKey objects|*.
func requireV1ObjectsRead() gin.HandlerFunc {
	return func(c *gin.Context) {
		if auth.AuthKindFromContext(c) == auth.AuthKindAPIKey {
			auth.RequireAPIKeyAnyScope("objects")(c)
			return
		}
		auth.RequireRole(store.ViewerUpRoles...)(c)
	}
}

// requireV1ObjectsWrite: JWE viewer+ or ApiKey objects|* (collectors upload).
func requireV1ObjectsWrite() gin.HandlerFunc {
	return func(c *gin.Context) {
		if auth.AuthKindFromContext(c) == auth.AuthKindAPIKey {
			auth.RequireAPIKeyAnyScope("objects")(c)
			return
		}
		auth.RequireRole(store.ViewerUpRoles...)(c)
	}
}

// requireV1ObjectsDelete: JWE admin+ or ApiKey objects|*.
func requireV1ObjectsDelete() gin.HandlerFunc {
	return func(c *gin.Context) {
		if auth.AuthKindFromContext(c) == auth.AuthKindAPIKey {
			auth.RequireAPIKeyAnyScope("objects")(c)
			return
		}
		auth.RequireRole(store.AdminRoles...)(c)
	}
}

func (a *App) handleUploadObject(c *gin.Context) {
	if a.Objects == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "object store não configurado"})
		return
	}
	prefix, err := store.NormalizeObjectPrefix(firstNonEmpty(
		c.Query("prefix"),
		c.GetHeader("X-Object-Prefix"),
		c.PostForm("prefix"),
	))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "code": "invalid_prefix"})
		return
	}

	hubID := strings.TrimSpace(firstNonEmpty(c.Query("hub_id"), c.PostForm("hub_id"), c.GetHeader("X-Hub-Id")))
	clientTag := strings.TrimSpace(firstNonEmpty(c.Query("client_id"), c.PostForm("client_id"), c.GetHeader("X-Client-Id")))
	contentType := strings.TrimSpace(c.GetHeader("Content-Type"))
	if contentType == "" || strings.HasPrefix(contentType, "multipart/") {
		contentType = "application/octet-stream"
	}

	var body io.Reader = c.Request.Body
	if strings.HasPrefix(c.GetHeader("Content-Type"), "multipart/form-data") {
		fh, err := c.FormFile("file")
		if err != nil {
			fh, err = c.FormFile("blob")
		}
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "multipart: campo file ou blob obrigatório"})
			return
		}
		f, err := fh.Open()
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "não foi possível ler o ficheiro"})
			return
		}
		defer f.Close()
		body = f
		if fh.Header.Get("Content-Type") != "" {
			contentType = fh.Header.Get("Content-Type")
		}
	}

	// Soft quota before writing when Content-Length is trustworthy.
	quota := a.objectsPrefixQuota()
	if c.Request.ContentLength > 0 {
		add := c.Request.ContentLength
		if add > objectstore.MaxObjectSize {
			add = objectstore.MaxObjectSize + 1 // will fail Put as too large; still signal quota intent
		}
		if err := store.AssertObjectPrefixQuota(a.Store.DB, prefix, add, quota); err != nil {
			if errors.Is(err, store.ErrObjectQuotaExceeded) {
				c.JSON(http.StatusRequestEntityTooLarge, gin.H{
					"error":  "cota do prefixo excedida",
					"code":   "quota_exceeded",
					"prefix": prefix,
				})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro verificando cota"})
			return
		}
	}

	put, err := a.Objects.Put(body)
	if err != nil {
		if errors.Is(err, objectstore.ErrObjectTooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{
				"error": "objecto excede o tamanho máximo (64 MiB)",
				"code":  "too_large",
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro gravando objecto"})
		return
	}

	if existing, err := store.FindObjectMetaBySHA(a.Store.DB, put.SHA256); err == nil {
		resp := objectToResp(existing)
		resp.Deduped = true
		c.JSON(http.StatusOK, resp)
		return
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro lendo metadados"})
		return
	}

	// Precise quota with real size (new blob only).
	if err := store.AssertObjectPrefixQuota(a.Store.DB, prefix, put.Size, quota); err != nil {
		_ = a.Objects.Remove(put.SHA256)
		if errors.Is(err, store.ErrObjectQuotaExceeded) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{
				"error":  "cota do prefixo excedida",
				"code":   "quota_exceeded",
				"prefix": prefix,
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro verificando cota"})
		return
	}

	meta := &store.ObjectMeta{
		SHA256:      put.SHA256,
		Prefix:      prefix,
		ContentType: contentType,
		Size:        put.Size,
		RelPath:     put.RelPath,
		HubID:       hubID,
		ClientTag:   clientTag,
	}
	if err := a.Store.DB.Create(meta).Error; err != nil {
		// Race: another writer inserted the same sha — return existing.
		if existing, findErr := store.FindObjectMetaBySHA(a.Store.DB, put.SHA256); findErr == nil {
			resp := objectToResp(existing)
			resp.Deduped = true
			c.JSON(http.StatusOK, resp)
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro gravando metadados"})
		return
	}

	status := http.StatusCreated
	if put.Existed {
		status = http.StatusOK
	}
	_ = a.logV1Audit(c, "object.upload", "sha="+put.SHA256+" prefix="+prefix, nil)
	c.JSON(status, objectToResp(meta))
}

func (a *App) handleGetObject(c *gin.Context) {
	if a.Objects == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "object store não configurado"})
		return
	}
	sha := strings.ToLower(strings.TrimSpace(c.Param("sha256")))
	meta, err := store.FindObjectMetaBySHA(a.Store.DB, sha)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "objecto não encontrado"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro lendo metadados"})
		return
	}
	// Default: stream bytes. ?meta=1 returns JSON metadata only.
	if c.Query("meta") == "1" {
		c.JSON(http.StatusOK, objectToResp(meta))
		return
	}

	f, err := a.Objects.Open(sha)
	if err != nil {
		if errors.Is(err, objectstore.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "blob em falta no disco"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro abrindo blob"})
		return
	}
	defer f.Close()
	ct := meta.ContentType
	if ct == "" {
		ct = "application/octet-stream"
	}
	c.Header("X-Content-SHA256", meta.SHA256)
	c.Header("X-Object-Prefix", meta.Prefix)
	c.DataFromReader(http.StatusOK, meta.Size, ct, f, nil)
}

func (a *App) handleDeleteObject(c *gin.Context) {
	if a.Objects == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "object store não configurado"})
		return
	}
	sha := strings.ToLower(strings.TrimSpace(c.Param("sha256")))
	meta, err := store.FindObjectMetaBySHA(a.Store.DB, sha)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			// Still try disk remove (orphan blob) then 404 if nothing known.
			_ = a.Objects.Remove(sha)
			c.JSON(http.StatusNotFound, gin.H{"error": "objecto não encontrado"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro lendo metadados"})
		return
	}
	if err := a.Store.DB.Delete(meta).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro apagando metadados"})
		return
	}
	if err := a.Objects.Remove(sha); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro apagando blob"})
		return
	}
	_ = a.logV1Audit(c, "object.delete", "sha="+sha+" prefix="+meta.Prefix, nil)
	c.JSON(http.StatusOK, gin.H{"ok": true, "sha256": sha})
}

func (a *App) objectsPrefixQuota() int64 {
	if a.Config == nil || a.Config.ObjectsPrefixQuotaBytes <= 0 {
		return 10 << 30 // 10 GiB default soft quota per prefix
	}
	return a.Config.ObjectsPrefixQuotaBytes
}
