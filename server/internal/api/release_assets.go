package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/marketplace"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// mountGitHubCompatReleaseAssets registra upload/download de assets no
// subset REST v3 (gh release upload / marketplace sync via XGIT).
func (a *App) mountGitHubCompatReleaseAssets(g *gin.RouterGroup) {
	// Rotas literais antes de :id para não engolir "download" / "tags" / "assets".
	g.GET("/repos/:owner/:repo/releases/download/:tag/:name", a.ghDownloadReleaseAssetByTag)
	g.GET("/repos/:owner/:repo/releases/tags/:tag", a.ghGetReleaseByTag)
	g.POST("/repos/:owner/:repo/releases/:id/assets", a.ghUploadReleaseAsset)
	g.GET("/repos/:owner/:repo/releases/assets/:asset_id", a.ghGetOrDownloadReleaseAssetByID)
	g.GET("/repos/:owner/:repo/releases/:id", a.ghGetReleaseByID)
}

func (a *App) releaseBlobStore() *marketplace.Store {
	if a.Marketplace != nil {
		return a.Marketplace
	}
	return a.Packages
}

func (a *App) ghBrowserDownloadURL(proj store.Project, tag, name string) string {
	return fmt.Sprintf("%s/api/v3/repos/%s/releases/download/%s/%s",
		gitCloneHost, a.ghFullName(proj), url.PathEscape(tag), url.PathEscape(name))
}

func (a *App) ghReleaseAssetAPIURL(proj store.Project, assetID uint) string {
	return fmt.Sprintf("%s/api/v3/repos/%s/releases/assets/%d",
		gitCloneHost, a.ghFullName(proj), assetID)
}

func (a *App) ghReleaseAssetJSON(proj store.Project, tag string, asset store.ProjectReleaseAsset) gin.H {
	ct := strings.TrimSpace(asset.ContentType)
	if ct == "" {
		ct = "application/octet-stream"
	}
	return gin.H{
		"url":                  a.ghReleaseAssetAPIURL(proj, asset.ID),
		"id":                   asset.ID,
		"node_id":              "",
		"name":                 asset.Name,
		"label":                "",
		"content_type":         ct,
		"state":                "uploaded",
		"size":                 asset.SizeBytes,
		"digest":               "",
		"browser_download_url": a.ghBrowserDownloadURL(proj, tag, asset.Name),
		"created_at":           asset.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		"updated_at":           asset.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
	}
}

func (a *App) listReleaseAssets(releaseID uint) []store.ProjectReleaseAsset {
	var rows []store.ProjectReleaseAsset
	_ = a.Store.DB.Where("release_id = ?", releaseID).Order("id").Find(&rows).Error
	return rows
}

func (a *App) ghReleaseAssetsJSON(proj store.Project, rel store.ProjectRelease) []gin.H {
	rows := a.listReleaseAssets(rel.ID)
	out := make([]gin.H, 0, len(rows))
	for _, asset := range rows {
		out = append(out, a.ghReleaseAssetJSON(proj, rel.TagName, asset))
	}
	return out
}

func (a *App) ghReleaseJSON(proj store.Project, user store.User, rel store.ProjectRelease) gin.H {
	now := rel.CreatedAt.UTC().Format("2006-01-02T15:04:05Z")
	publishedAt := interface{}(nil)
	if !rel.Draft && rel.PublishedAt != nil {
		publishedAt = rel.PublishedAt.UTC().Format("2006-01-02T15:04:05Z")
	} else if !rel.Draft {
		publishedAt = now
	}
	login := ""
	var author store.User
	if a.Store.DB.First(&author, rel.AuthorID).Error == nil {
		login = author.Username
	} else if user.Username != "" {
		login = user.Username
	}
	return gin.H{
		"html_url":         a.ghHTMLURL(proj, "releases/tag/"+rel.TagName),
		"id":               rel.ID,
		"tag_name":         rel.TagName,
		"target_commitish": rel.Target,
		"name":             rel.Name,
		"body":             rel.Body,
		"draft":            rel.Draft,
		"prerelease":       rel.Prerelease,
		"created_at":       now,
		"published_at":     publishedAt,
		"author":           gin.H{"login": login},
		"assets":           a.ghReleaseAssetsJSON(proj, rel),
	}
}

func (a *App) loadGHReleaseByID(c *gin.Context) (store.Project, store.User, store.ProjectRelease, bool) {
	proj, user, ok := a.loadGHRepo(c)
	if !ok {
		return store.Project{}, store.User{}, store.ProjectRelease{}, false
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return proj, user, store.ProjectRelease{}, false
	}
	var rel store.ProjectRelease
	if err := a.Store.DB.Where("project_id = ? AND id = ?", proj.ID, uint(id)).First(&rel).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return proj, user, store.ProjectRelease{}, false
	}
	return proj, user, rel, true
}

func (a *App) ghGetReleaseByID(c *gin.Context) {
	proj, user, rel, ok := a.loadGHReleaseByID(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, a.ghReleaseJSON(proj, user, rel))
}

func (a *App) ghGetReleaseByTag(c *gin.Context) {
	proj, user, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	tag := strings.TrimSpace(c.Param("tag"))
	if decoded, err := url.PathUnescape(tag); err == nil {
		tag = strings.TrimSpace(decoded)
	}
	if tag == "" {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	var rel store.ProjectRelease
	if err := a.Store.DB.Where("project_id = ? AND tag_name = ?", proj.ID, tag).First(&rel).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	c.JSON(http.StatusOK, a.ghReleaseJSON(proj, user, rel))
}

func sanitizeReleaseAssetName(name string) string {
	name = path.Base(strings.TrimSpace(name))
	name = strings.ReplaceAll(name, "\x00", "")
	if name == "" || name == "." || name == ".." {
		return ""
	}
	if len(name) > 255 {
		name = name[:255]
	}
	return name
}

func guessReleaseContentType(name, header string) string {
	ct := strings.TrimSpace(header)
	if ct != "" && !strings.HasPrefix(strings.ToLower(ct), "multipart/") {
		return ct
	}
	if ext := filepath.Ext(name); ext != "" {
		if byExt := mime.TypeByExtension(ext); byExt != "" {
			return byExt
		}
	}
	return "application/octet-stream"
}

func (a *App) ghUploadReleaseAsset(c *gin.Context) {
	proj, user, rel, ok := a.loadGHReleaseByID(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Resource not accessible by integration"})
		return
	}
	blobStore := a.releaseBlobStore()
	if blobStore == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "Asset storage unavailable"})
		return
	}
	name := sanitizeReleaseAssetName(c.Query("name"))
	if name == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "name is required"})
		return
	}

	var body io.Reader = c.Request.Body
	ctHeader := c.GetHeader("Content-Type")
	if strings.HasPrefix(strings.ToLower(ctHeader), "multipart/") {
		file, header, err := c.Request.FormFile("file")
		if err != nil {
			file, header, err = c.Request.FormFile("asset")
		}
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"message": "Expected multipart file or raw body"})
			return
		}
		defer file.Close()
		body = file
		if name == "" && header != nil {
			name = sanitizeReleaseAssetName(header.Filename)
		}
		if header != nil && header.Header.Get("Content-Type") != "" {
			ctHeader = header.Header.Get("Content-Type")
		}
	}
	if name == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "name is required"})
		return
	}

	result, err := blobStore.Put(body)
	if err != nil {
		if errors.Is(err, marketplace.ErrAssetTooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"message": "Asset too large"})
			return
		}
		c.JSON(http.StatusBadGateway, gin.H{"message": "Failed to store asset"})
		return
	}

	ct := guessReleaseContentType(name, ctHeader)
	var existing store.ProjectReleaseAsset
	err = a.Store.DB.Where("release_id = ? AND name = ?", rel.ID, name).First(&existing).Error
	if err == nil {
		oldPath := existing.StoragePath
		existing.ContentType = ct
		existing.SizeBytes = result.Size
		existing.SHA256 = result.SHA256
		existing.StoragePath = result.RelPath
		if err := a.Store.DB.Save(&existing).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"message": "Server Error"})
			return
		}
		if oldPath != "" && oldPath != result.RelPath {
			a.maybeRemoveReleaseBlob(oldPath)
		}
		_ = a.Store.LogAudit(callerUsername(c), "github.compat.release.asset.upload",
			fmt.Sprintf("%s %s %s", a.ghFullName(proj), rel.TagName, name))
		c.JSON(http.StatusCreated, a.ghReleaseAssetJSON(proj, rel.TagName, existing))
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Server Error"})
		return
	}

	asset := store.ProjectReleaseAsset{
		ReleaseID:   rel.ID,
		Name:        name,
		ContentType: ct,
		SizeBytes:   result.Size,
		SHA256:      result.SHA256,
		StoragePath: result.RelPath,
	}
	if err := a.Store.DB.Create(&asset).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Server Error"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "github.compat.release.asset.upload",
		fmt.Sprintf("%s %s %s", a.ghFullName(proj), rel.TagName, name))
	c.JSON(http.StatusCreated, a.ghReleaseAssetJSON(proj, rel.TagName, asset))
}

func (a *App) maybeRemoveReleaseBlob(relPath string) {
	if relPath == "" || a.releaseBlobStore() == nil {
		return
	}
	var n int64
	_ = a.Store.DB.Model(&store.ProjectReleaseAsset{}).Where("storage_path = ?", relPath).Count(&n).Error
	if n > 0 {
		return
	}
	var nApp int64
	_ = a.Store.DB.Model(&store.AppAsset{}).Where("storage_path = ?", relPath).Count(&nApp).Error
	if nApp > 0 {
		return
	}
	_ = a.releaseBlobStore().Remove(relPath)
}

func (a *App) streamReleaseAsset(c *gin.Context, asset store.ProjectReleaseAsset) {
	blobStore := a.releaseBlobStore()
	if blobStore == nil || asset.StoragePath == "" {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	abs, err := blobStore.AbsPath(asset.StoragePath)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	ct := strings.TrimSpace(asset.ContentType)
	if ct == "" {
		ct = "application/octet-stream"
	}
	c.Header("Content-Type", ct)
	c.Header("Content-Length", strconv.FormatInt(asset.SizeBytes, 10))
	c.FileAttachment(abs, asset.Name)
}

func (a *App) ghDownloadReleaseAssetByTag(c *gin.Context) {
	proj, _, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	tag := strings.TrimSpace(c.Param("tag"))
	name := sanitizeReleaseAssetName(c.Param("name"))
	if decoded, err := url.PathUnescape(tag); err == nil {
		tag = strings.TrimSpace(decoded)
	}
	if decoded, err := url.PathUnescape(name); err == nil {
		name = sanitizeReleaseAssetName(decoded)
	}
	if tag == "" || name == "" {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	var rel store.ProjectRelease
	if err := a.Store.DB.Where("project_id = ? AND tag_name = ?", proj.ID, tag).First(&rel).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	var asset store.ProjectReleaseAsset
	if err := a.Store.DB.Where("release_id = ? AND name = ?", rel.ID, name).First(&asset).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	a.streamReleaseAsset(c, asset)
}

func (a *App) ghGetOrDownloadReleaseAssetByID(c *gin.Context) {
	proj, _, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(c.Param("asset_id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	var asset store.ProjectReleaseAsset
	if err := a.Store.DB.First(&asset, uint(id)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	var rel store.ProjectRelease
	if err := a.Store.DB.Where("id = ? AND project_id = ?", asset.ReleaseID, proj.ID).First(&rel).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	accept := strings.ToLower(c.GetHeader("Accept"))
	if strings.Contains(accept, "application/octet-stream") || c.Query("download") == "1" {
		a.streamReleaseAsset(c, asset)
		return
	}
	c.JSON(http.StatusOK, a.ghReleaseAssetJSON(proj, rel.TagName, asset))
}

// handleDownloadReleaseAsset — GET /api/projects/:org/:slug/releases/:tag/assets/:name/download
func (a *App) handleDownloadReleaseAsset(c *gin.Context) {
	proj, _, rel, ok := a.loadReleaseByTag(c)
	if !ok {
		return
	}
	name := sanitizeReleaseAssetName(c.Param("name"))
	if decoded, err := url.PathUnescape(name); err == nil {
		name = sanitizeReleaseAssetName(decoded)
	}
	if name == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "asset não encontrado"})
		return
	}
	var asset store.ProjectReleaseAsset
	if err := a.Store.DB.Where("release_id = ? AND name = ?", rel.ID, name).First(&asset).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "asset não encontrado"})
		return
	}
	_ = proj
	a.streamReleaseAsset(c, asset)
}

// tryLocalForgeReleaseAsset resolve URLs do próprio XGIT sem HTTP (anti-SSRF
// bloquearia 10.66.66.1). Usado no sync do marketplace quando o blob já
// está no marketplace.Store via upload da release.
func (a *App) tryLocalForgeReleaseAsset(_ context.Context, blobStore *marketplace.Store, rawURL, expectedSHA256 string) (marketplace.PutResult, string, error) {
	owner, repo, tag, name, ok := parseForgeReleaseDownloadURL(rawURL)
	if !ok {
		return marketplace.PutResult{}, "", errors.New("not a forge release URL")
	}
	proj, found := a.findProject(owner, repo)
	if !found {
		return marketplace.PutResult{}, "", fmt.Errorf("projeto %s/%s não encontrado", owner, repo)
	}
	var rel store.ProjectRelease
	if err := a.Store.DB.Where("project_id = ? AND tag_name = ?", proj.ID, tag).First(&rel).Error; err != nil {
		return marketplace.PutResult{}, "", err
	}
	var asset store.ProjectReleaseAsset
	if err := a.Store.DB.Where("release_id = ? AND name = ?", rel.ID, name).First(&asset).Error; err != nil {
		return marketplace.PutResult{}, "", err
	}
	expectedSHA256 = strings.ToLower(strings.TrimSpace(expectedSHA256))
	if asset.SHA256 != expectedSHA256 {
		return marketplace.PutResult{}, "", fmt.Errorf("%w: esperado %s, obtido %s", marketplace.ErrSHA256Mismatch, expectedSHA256, asset.SHA256)
	}
	if blobStore == nil {
		blobStore = a.releaseBlobStore()
	}
	if blobStore == nil || asset.StoragePath == "" {
		return marketplace.PutResult{}, "", errors.New("blob store indisponível")
	}
	if _, err := blobStore.AbsPath(asset.StoragePath); err != nil {
		return marketplace.PutResult{}, "", err
	}
	return marketplace.PutResult{
		SHA256:  asset.SHA256,
		Size:    asset.SizeBytes,
		RelPath: asset.StoragePath,
	}, asset.Name, nil
}

func parseForgeReleaseDownloadURL(rawURL string) (owner, repo, tag, name string, ok bool) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return "", "", "", "", false
	}
	host := strings.ToLower(u.Hostname())
	if host != "xgit.corp.ihuull.com" && host != "xgit.corp" {
		return "", "", "", "", false
	}
	// /api/v3/repos/{owner}/{repo}/releases/download/{tag}/{name}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) < 8 {
		return "", "", "", "", false
	}
	if parts[0] != "api" || parts[1] != "v3" || parts[2] != "repos" || parts[5] != "releases" || parts[6] != "download" {
		return "", "", "", "", false
	}
	owner = parts[3]
	repo = parts[4]
	tag, _ = url.PathUnescape(parts[7])
	name = sanitizeReleaseAssetName(strings.Join(parts[8:], "/"))
	if decoded, err := url.PathUnescape(name); err == nil {
		name = sanitizeReleaseAssetName(decoded)
	}
	if owner == "" || repo == "" || tag == "" || name == "" {
		return "", "", "", "", false
	}
	return owner, repo, tag, name, true
}
