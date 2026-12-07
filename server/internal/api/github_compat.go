package api

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// Compatibilidade mínima com a GitHub REST API v3 (Fase 69.4) para o
// release-please via GITHUB_API_URL apuntando a este host (/api/v3).
// GraphQL: ver github_graphql.go (GITHUB_GRAPHQL_URL).
// Assets de release: ver release_assets.go (gh release upload → XGIT).

func (a *App) mountGitHubCompat(g *gin.RouterGroup) {
	g.GET("/user", a.ghGetAuthenticatedUser)
	g.GET("/repos/:owner/:repo", a.ghGetRepo)
	g.PATCH("/repos/:owner/:repo", a.ghPatchRepo)
	g.GET("/repos/:owner/:repo/git/ref/*ref", a.ghGetRef)
	g.GET("/repos/:owner/:repo/git/refs/*ref", a.ghGetRef)
	g.GET("/repos/:owner/:repo/git/trees/*tree_sha", a.ghGetTree)
	g.GET("/repos/:owner/:repo/git/blobs/:file_sha", a.ghGetBlob)
	g.POST("/repos/:owner/:repo/git/blobs", a.ghCreateBlob)
	g.GET("/repos/:owner/:repo/git/commits/:commit_sha", a.ghGetGitCommit)
	g.POST("/repos/:owner/:repo/git/commits", a.ghCreateGitCommitObject)
	g.POST("/repos/:owner/:repo/git/trees", a.ghCreateTree)
	g.GET("/repos/:owner/:repo/commits/:ref", a.ghGetCommit)
	g.GET("/repos/:owner/:repo/branches/:branch", a.ghGetBranch)
	g.POST("/repos/:owner/:repo/git/refs", a.ghCreateRef)
	g.PATCH("/repos/:owner/:repo/git/refs/*ref", a.ghUpdateRef)
	g.GET("/repos/:owner/:repo/pulls", a.ghListPulls)
	g.GET("/repos/:owner/:repo/pulls/:number", a.ghGetPull)
	g.POST("/repos/:owner/:repo/pulls", a.ghCreatePull)
	g.PATCH("/repos/:owner/:repo/pulls/:number", a.ghPatchPull)
	g.GET("/repos/:owner/:repo/contents/*path", a.ghGetContents)
	g.PUT("/repos/:owner/:repo/contents/*path", a.ghPutContents)
	g.GET("/repos/:owner/:repo/tags", a.ghListTags)
	g.POST("/repos/:owner/:repo/git/tags", a.ghCreateGitTag)
	g.POST("/repos/:owner/:repo/releases", a.ghCreateRelease)
	a.mountGitHubCompatReleaseAssets(g)
	g.POST("/repos/:owner/:repo/issues/:number/labels", a.ghAddIssueLabels)
	g.DELETE("/repos/:owner/:repo/issues/:number/labels/:name", a.ghDeleteIssueLabel)
}

func (a *App) loadGHRepo(c *gin.Context) (store.Project, store.User, bool) {
	owner := forge.NormalizeSlug(c.Param("owner"))
	repo := forge.NormalizeSlug(c.Param("repo"))
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "Bad credentials"})
		return store.Project{}, user, false
	}
	if !store.ValidOrgSlug(owner) || !store.ValidProjectSlug(repo) {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return store.Project{}, user, false
	}
	proj, found := a.findProject(owner, repo)
	if !found || !a.canGitRead(user, proj) {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return store.Project{}, user, false
	}
	return proj, user, true
}

func (a *App) ghFullName(proj store.Project) string {
	return a.projectOrgSlug(proj) + "/" + proj.Slug
}

func (a *App) ghHTMLURL(proj store.Project, suffix string) string {
	base := gitCloneHost + "/" + a.ghFullName(proj)
	if suffix == "" {
		return base
	}
	return base + "/" + strings.TrimPrefix(suffix, "/")
}

func (a *App) ghDefaultBranch(proj store.Project) string {
	if def := strings.TrimSpace(proj.DefaultBranch); def != "" {
		if forge.ValidBranchName(def) {
			if !forge.Exists(a.gitDir(), a.projectRepo(proj)) || !forge.HasCommits(a.gitDir(), a.projectRepo(proj)) {
				return def
			}
			if forge.BranchExists(a.gitDir(), a.projectRepo(proj), def) {
				return def
			}
		}
	}
	if head, err := forge.ReadSymbolicHEAD(a.gitDir(), a.projectRepo(proj)); err == nil && head != "" {
		return head
	}
	heads, err := forge.ListBranches(a.gitDir(), a.projectRepo(proj))
	if err != nil || len(heads) == 0 {
		if def := strings.TrimSpace(proj.DefaultBranch); def != "" {
			return def
		}
		return "main"
	}
	return defaultHead(heads)
}

// setProjectDefaultBranch persiste o setting, atualiza HEAD do bare e garante proteção.
func (a *App) setProjectDefaultBranch(proj *store.Project, branch string) error {
	branch = strings.TrimSpace(branch)
	if !forge.ValidBranchName(branch) {
		return forge.ErrInvalidBranch
	}
	repo := a.projectRepo(*proj)
	root := a.gitDir()
	if root != "" && repo != "" && forge.Exists(root, repo) {
		if err := forge.SetDefaultBranch(root, repo, branch); err != nil {
			return err
		}
	}
	proj.DefaultBranch = branch
	if err := a.Store.DB.Model(proj).Update("default_branch", branch).Error; err != nil {
		return err
	}
	a.ensureProtectedPattern(proj.ID, branch)
	return nil
}

func (a *App) ensureProtectedPattern(projectID uint, pattern string) {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" || !forge.ValidBranchPattern(pattern) {
		return
	}
	var n int64
	_ = a.Store.DB.Model(&store.ProtectedBranch{}).
		Where("project_id = ? AND pattern = ?", projectID, pattern).Count(&n).Error
	if n > 0 {
		return
	}
	_ = a.Store.DB.Create(&store.ProtectedBranch{
		ProjectID: projectID, Pattern: pattern, MinPushRole: store.ProjectRoleMaintainer,
	}).Error
}

func normalizeGitRefParam(raw string) string {
	ref := strings.Trim(strings.TrimSpace(raw), "/")
	return strings.TrimPrefix(ref, "refs/")
}

func fullGitRef(ref string) string {
	ref = normalizeGitRefParam(ref)
	if strings.HasPrefix(ref, "heads/") || strings.HasPrefix(ref, "tags/") {
		return "refs/" + ref
	}
	return "refs/heads/" + ref
}

func (a *App) ghGetAuthenticatedUser(c *gin.Context) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"message": "Bad credentials"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"id":         user.ID,
		"login":      user.Username,
		"name":       user.Username,
		"type":       "User",
		"html_url":   gitCloneHost + "/" + user.Username,
		"avatar_url": "",
	})
}

func (a *App) ghGetRepo(c *gin.Context) {
	proj, _, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	full := a.ghFullName(proj)
	c.JSON(http.StatusOK, gin.H{
		"id":             proj.ID,
		"name":           proj.Slug,
		"full_name":      full,
		"private":        proj.Visibility == store.AppVisibilityRestricted,
		"description":    proj.Description,
		"default_branch": a.ghDefaultBranch(proj),
		"html_url":       a.ghHTMLURL(proj, ""),
		"clone_url":      a.projectCloneURL(proj),
		"owner": gin.H{
			"login": a.projectOrgSlug(proj),
		},
	})
}

// ghPatchRepo espelha PATCH /repos/{owner}/{repo} (subset: default_branch, description, name display).
func (a *App) ghPatchRepo(c *gin.Context) {
	proj, user, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	if !a.canMaintainerWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Forbidden"})
		return
	}
	var req struct {
		DefaultBranch *string `json:"default_branch"`
		Description   *string `json:"description"`
		Name          *string `json:"name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Invalid request"})
		return
	}
	if req.Description != nil {
		proj.Description = strings.TrimSpace(*req.Description)
		_ = a.Store.DB.Model(&proj).Update("description", proj.Description).Error
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name != "" {
			proj.Name = name
			_ = a.Store.DB.Model(&proj).Update("name", name).Error
		}
	}
	if req.DefaultBranch != nil {
		if err := a.setProjectDefaultBranch(&proj, *req.DefaultBranch); err != nil {
			switch {
			case errors.Is(err, forge.ErrInvalidBranch):
				c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Validation Failed", "errors": []gin.H{{"message": "default_branch invalid"}}})
			case errors.Is(err, forge.ErrBranchMissing):
				c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Validation Failed", "errors": []gin.H{{"message": "default_branch does not exist"}}})
			default:
				c.JSON(http.StatusUnprocessableEntity, gin.H{"message": err.Error()})
			}
			return
		}
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.gh.patch", proj.Slug)
	full := a.ghFullName(proj)
	c.JSON(http.StatusOK, gin.H{
		"id":             proj.ID,
		"name":           proj.Slug,
		"full_name":      full,
		"private":        proj.Visibility == store.AppVisibilityRestricted,
		"description":    proj.Description,
		"default_branch": a.ghDefaultBranch(proj),
		"html_url":       a.ghHTMLURL(proj, ""),
		"clone_url":      a.projectCloneURL(proj),
		"owner":          gin.H{"login": a.projectOrgSlug(proj)},
	})
}

func ghRefJSON(ref, sha string) gin.H {
	return gin.H{
		"ref": ref,
		"object": gin.H{
			"sha":  sha,
			"type": "commit",
		},
	}
}

func (a *App) ghGetRef(c *gin.Context) {
	proj, _, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	ref := fullGitRef(c.Param("ref"))
	sha, err := forge.RevParse(a.gitDir(), a.projectRepo(proj), ref)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	c.JSON(http.StatusOK, ghRefJSON(ref, sha))
}

func (a *App) ghGetTree(c *gin.Context) {
	proj, _, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	treeish := strings.Trim(strings.TrimSpace(c.Param("tree_sha")), "/")
	if treeish == "" {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	recursive := c.Query("recursive") != ""
	sha, ents, err := forge.ListGitTree(a.gitDir(), a.projectRepo(proj), treeish, recursive)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	tree := make([]gin.H, 0, len(ents))
	for _, e := range ents {
		item := gin.H{
			"path": e.Path,
			"mode": e.Mode,
			"type": e.Type,
			"sha":  e.SHA,
		}
		if e.Type == "blob" {
			item["size"] = e.Size
		}
		tree = append(tree, item)
	}
	c.JSON(http.StatusOK, gin.H{
		"sha":       sha,
		"url":       fmt.Sprintf("%s/api/v3/repos/%s/git/trees/%s", gitCloneHost, a.ghFullName(proj), sha),
		"tree":      tree,
		"truncated": false,
	})
}

func (a *App) ghGetBlob(c *gin.Context) {
	proj, _, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	fileSHA := strings.TrimSpace(c.Param("file_sha"))
	data, err := forge.ReadBlobBySHA(a.gitDir(), a.projectRepo(proj), fileSHA)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"sha":      fileSHA,
		"size":     len(data),
		"url":      fmt.Sprintf("%s/api/v3/repos/%s/git/blobs/%s", gitCloneHost, a.ghFullName(proj), fileSHA),
		"content":  base64.StdEncoding.EncodeToString(data),
		"encoding": "base64",
	})
}

func (a *App) ghCreateBlob(c *gin.Context) {
	proj, user, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Resource not accessible by integration"})
		return
	}
	var req struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request"})
		return
	}
	enc := strings.ToLower(strings.TrimSpace(req.Encoding))
	asB64 := enc == "base64"
	sha, err := forge.WriteBlob(a.gitDir(), a.projectRepo(proj), req.Content, asB64)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"sha": sha,
		"url": fmt.Sprintf("%s/api/v3/repos/%s/git/blobs/%s", gitCloneHost, a.ghFullName(proj), sha),
	})
}

func (a *App) ghCreateTree(c *gin.Context) {
	proj, user, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Resource not accessible by integration"})
		return
	}
	var req struct {
		BaseTree string `json:"base_tree"`
		Tree     []struct {
			Path    string `json:"path"`
			Mode    string `json:"mode"`
			Type    string `json:"type"`
			SHA     string `json:"sha"`
			Content string `json:"content"`
		} `json:"tree"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Tree) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request"})
		return
	}
	entries := make([]forge.GitTreeWrite, 0, len(req.Tree))
	for _, e := range req.Tree {
		entries = append(entries, forge.GitTreeWrite{Path: e.Path, Mode: e.Mode, Type: e.Type, SHA: e.SHA, Content: e.Content})
	}
	sha, err := forge.CreateGitTree(a.gitDir(), a.projectRepo(proj), req.BaseTree, entries)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"sha":       sha,
		"url":       fmt.Sprintf("%s/api/v3/repos/%s/git/trees/%s", gitCloneHost, a.ghFullName(proj), sha),
		"tree":      []gin.H{},
		"truncated": false,
	})
}

func (a *App) ghCreateGitCommitObject(c *gin.Context) {
	proj, user, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Resource not accessible by integration"})
		return
	}
	var req struct {
		Message string   `json:"message"`
		Tree    string   `json:"tree"`
		Parents []string `json:"parents"`
		Author  *struct {
			Name  string `json:"name"`
			Email string `json:"email"`
			Date  string `json:"date"`
		} `json:"author"`
		Committer *struct {
			Name  string `json:"name"`
			Email string `json:"email"`
			Date  string `json:"date"`
		} `json:"committer"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request"})
		return
	}
	opts := forge.CreateGitCommitOpts{
		Message: req.Message,
		Tree:    req.Tree,
		Parents: req.Parents,
	}
	if req.Author != nil {
		opts.AuthorName, opts.AuthorEmail, opts.AuthorDate = req.Author.Name, req.Author.Email, req.Author.Date
	}
	if req.Committer != nil {
		opts.CommitterName, opts.CommitterEmail, opts.CommitterDate = req.Committer.Name, req.Committer.Email, req.Committer.Date
	}
	sha, err := forge.CreateGitCommit(a.gitDir(), a.projectRepo(proj), opts)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": err.Error()})
		return
	}
	gc, err := forge.ReadGitCommit(a.gitDir(), a.projectRepo(proj), sha)
	if err != nil {
		c.JSON(http.StatusCreated, gin.H{"sha": sha})
		return
	}
	parents := make([]gin.H, 0, len(gc.Parents))
	for _, p := range gc.Parents {
		parents = append(parents, gin.H{"sha": p})
	}
	c.JSON(http.StatusCreated, gin.H{
		"sha":     sha,
		"message": gc.Message,
		"tree":    gin.H{"sha": gc.TreeSHA},
		"parents": parents,
	})
}

func (a *App) ghGetGitCommit(c *gin.Context) {
	proj, _, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	sha := strings.TrimSpace(c.Param("commit_sha"))
	gc, err := forge.ReadGitCommit(a.gitDir(), a.projectRepo(proj), sha)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	parents := make([]gin.H, 0, len(gc.Parents))
	for _, p := range gc.Parents {
		parents = append(parents, gin.H{
			"sha": p,
			"url": fmt.Sprintf("%s/api/v3/repos/%s/git/commits/%s", gitCloneHost, a.ghFullName(proj), p),
		})
	}
	c.JSON(http.StatusOK, gin.H{
		"sha":      gc.SHA,
		"url":      fmt.Sprintf("%s/api/v3/repos/%s/git/commits/%s", gitCloneHost, a.ghFullName(proj), gc.SHA),
		"html_url": a.ghHTMLURL(proj, "commit/"+gc.SHA),
		"message":  gc.Message,
		"tree": gin.H{
			"sha": gc.TreeSHA,
			"url": fmt.Sprintf("%s/api/v3/repos/%s/git/trees/%s", gitCloneHost, a.ghFullName(proj), gc.TreeSHA),
		},
		"parents": parents,
		"author": gin.H{
			"name":  gc.Author,
			"email": gc.Email,
			"date":  gc.Authored,
		},
		"committer": gin.H{
			"name":  gc.Committer,
			"email": gc.CEmail,
			"date":  gc.Committed,
		},
	})
}

func (a *App) ghGetCommit(c *gin.Context) {
	proj, _, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	ref := strings.TrimSpace(c.Param("ref"))
	if ref == "" {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	root := a.gitDir()
	repo := a.projectRepo(proj)
	sha, err := forge.RevParseRaw(root, repo, ref)
	if err != nil {
		// branch/tag name
		sha, err = forge.RevParse(root, repo, ref)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
			return
		}
	}
	files, err := forge.CommitChangedFiles(root, repo, sha, 300)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	fileObjs := make([]gin.H, 0, len(files))
	for _, f := range files {
		fileObjs = append(fileObjs, gin.H{"filename": f, "status": "modified"})
	}
	msg := ""
	author := gin.H{"name": "", "email": "", "date": ""}
	if hist, _, err := forge.ListCommitHistory(root, repo, sha, "", 1); err == nil && len(hist) > 0 {
		msg = hist[0].Message
		author = gin.H{"name": hist[0].AuthorName, "email": hist[0].AuthorEmail, "date": ""}
	}
	c.JSON(http.StatusOK, gin.H{
		"sha":      sha,
		"html_url": a.ghHTMLURL(proj, "commit/"+sha),
		"commit": gin.H{
			"message":   msg,
			"author":    author,
			"committer": author,
		},
		"files":   fileObjs,
		"parents": []gin.H{},
	})
}

func (a *App) ghGetBranch(c *gin.Context) {
	proj, _, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	branch := strings.TrimSpace(c.Param("branch"))
	if !forge.ValidBranchName(branch) {
		c.JSON(http.StatusNotFound, gin.H{"message": "Branch not found"})
		return
	}
	sha, err := forge.RevParse(a.gitDir(), a.projectRepo(proj), branch)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Branch not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"name": branch,
		"commit": gin.H{
			"sha": sha,
			"url": fmt.Sprintf("%s/api/v3/repos/%s/commits/%s", gitCloneHost, a.ghFullName(proj), sha),
		},
		"protected": false,
	})
}

func (a *App) ghCreateRef(c *gin.Context) {
	proj, user, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Resource not accessible by integration"})
		return
	}
	var req struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request"})
		return
	}
	ref := strings.TrimSpace(req.Ref)
	sha := strings.TrimSpace(req.SHA)
	if ref == "" || sha == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "ref and sha are required"})
		return
	}
	if !strings.HasPrefix(ref, "refs/") {
		ref = "refs/" + strings.TrimPrefix(ref, "/")
	}
	if _, err := forge.RevParseRaw(a.gitDir(), a.projectRepo(proj), sha); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Object does not exist"})
		return
	}
	if _, err := forge.RevParse(a.gitDir(), a.projectRepo(proj), ref); err == nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Reference already exists"})
		return
	}
	if strings.HasPrefix(ref, "refs/tags/") {
		name := strings.TrimPrefix(ref, "refs/tags/")
		if err := forge.CreateTag(a.gitDir(), a.projectRepo(proj), name, sha); err != nil {
			if errors.Is(err, forge.ErrTagExists) {
				c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Reference already exists"})
				return
			}
			c.JSON(http.StatusBadGateway, gin.H{"message": "Failed to create reference"})
			return
		}
	} else if err := forge.ResetRef(a.gitDir(), a.projectRepo(proj), ref, sha); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"message": "Failed to create reference"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "github.compat.ref.create", a.ghFullName(proj)+" "+ref)
	c.JSON(http.StatusCreated, ghRefJSON(ref, sha))
}

func (a *App) ghUpdateRef(c *gin.Context) {
	proj, user, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Resource not accessible by integration"})
		return
	}
	ref := fullGitRef(c.Param("ref"))
	var req struct {
		SHA   string `json:"sha"`
		Force bool   `json:"force"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request"})
		return
	}
	sha := strings.TrimSpace(req.SHA)
	if sha == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "sha is required"})
		return
	}
	if _, err := forge.RevParseRaw(a.gitDir(), a.projectRepo(proj), sha); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Object does not exist"})
		return
	}
	if _, err := forge.RevParse(a.gitDir(), a.projectRepo(proj), ref); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Reference does not exist"})
		return
	}
	_ = req.Force // update-ref sem oldvalue já sobrescreve
	if err := forge.ResetRef(a.gitDir(), a.projectRepo(proj), ref, sha); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"message": "Failed to update reference"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "github.compat.ref.update", a.ghFullName(proj)+" "+ref)
	c.JSON(http.StatusOK, ghRefJSON(ref, sha))
}

func ghPRState(st store.MergeRequestStatus) string {
	if st == store.MROpen {
		return "open"
	}
	return "closed"
}

func ghLabelObjects(names []string) []gin.H {
	if names == nil {
		return []gin.H{}
	}
	out := make([]gin.H, 0, len(names))
	for _, n := range names {
		out = append(out, gin.H{"name": n, "color": "ededed", "description": ""})
	}
	return out
}

func (a *App) ghPullJSON(proj store.Project, mr store.MergeRequest) gin.H {
	full := a.ghFullName(proj)
	out := gin.H{
		"id":       mr.ID,
		"number":   mr.Number,
		"state":    ghPRState(mr.Status),
		"locked":   false,
		"title":    mr.Title,
		"body":     mr.Description,
		"html_url": a.ghHTMLURL(proj, fmt.Sprintf("pulls/%d", mr.Number)),
		"user":     gin.H{"login": ""},
		"labels":   ghLabelObjects(mr.Labels),
		"head": gin.H{
			"ref":   mr.SourceBranch,
			"sha":   "",
			"label": full + ":" + mr.SourceBranch,
			"repo":  gin.H{"full_name": full},
		},
		"base": gin.H{
			"ref":   mr.TargetBranch,
			"sha":   "",
			"label": full + ":" + mr.TargetBranch,
			"repo":  gin.H{"full_name": full},
		},
		"created_at": mr.CreatedAt.UTC().Format(time.RFC3339),
		"updated_at": mr.UpdatedAt.UTC().Format(time.RFC3339),
		"closed_at":  nil,
		"merged_at":  nil,
		"draft":      false,
	}
	var author store.User
	if a.Store.DB.First(&author, mr.AuthorID).Error == nil {
		out["user"] = gin.H{"login": author.Username}
	}
	if sha, err := forge.RevParse(a.gitDir(), a.projectRepo(proj), mr.SourceBranch); err == nil {
		head := out["head"].(gin.H)
		head["sha"] = sha
		out["head"] = head
	}
	if sha, err := forge.RevParse(a.gitDir(), a.projectRepo(proj), mr.TargetBranch); err == nil {
		base := out["base"].(gin.H)
		base["sha"] = sha
		out["base"] = base
	}
	if mr.MergedAt != nil {
		ts := mr.MergedAt.UTC().Format(time.RFC3339)
		out["merged_at"] = ts
		out["closed_at"] = ts
	} else if mr.Status == store.MRClosed {
		out["closed_at"] = mr.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return out
}

func (a *App) ghListPulls(c *gin.Context) {
	proj, _, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	q := a.Store.DB.Where("project_id = ?", proj.ID)
	switch strings.ToLower(strings.TrimSpace(c.DefaultQuery("state", "open"))) {
	case "open":
		q = q.Where("status = ?", store.MROpen)
	case "closed":
		q = q.Where("status IN ?", []store.MergeRequestStatus{store.MRClosed, store.MRMerged})
	case "all":
	default:
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Invalid state"})
		return
	}
	var rows []store.MergeRequest
	if err := q.Order("number desc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Server Error"})
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, mr := range rows {
		items = append(items, a.ghPullJSON(proj, mr))
	}
	c.JSON(http.StatusOK, items)
}

func (a *App) loadGHPull(c *gin.Context) (store.Project, store.User, store.MergeRequest, bool) {
	proj, user, ok := a.loadGHRepo(c)
	if !ok {
		return store.Project{}, store.User{}, store.MergeRequest{}, false
	}
	n, err := strconv.ParseUint(c.Param("number"), 10, 64)
	if err != nil || n == 0 {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return proj, user, store.MergeRequest{}, false
	}
	var mr store.MergeRequest
	if err := a.Store.DB.Where("project_id = ? AND number = ?", proj.ID, uint(n)).First(&mr).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return proj, user, store.MergeRequest{}, false
	}
	return proj, user, mr, true
}

func (a *App) ghGetPull(c *gin.Context) {
	proj, _, mr, ok := a.loadGHPull(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, a.ghPullJSON(proj, mr))
}

func stripOwnerPrefix(ref, owner string) string {
	ref = strings.TrimSpace(ref)
	if i := strings.IndexByte(ref, ':'); i >= 0 {
		return ref[i+1:]
	}
	_ = owner
	return ref
}

func (a *App) ghCreatePull(c *gin.Context) {
	proj, user, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	if !a.canCreateMR(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Resource not accessible by integration"})
		return
	}
	var req struct {
		Title string `json:"title"`
		Head  string `json:"head"`
		Base  string `json:"base"`
		Body  string `json:"body"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request"})
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || utf8.RuneCountInString(title) > maxMRTitleRunes {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Invalid title"})
		return
	}
	desc := strings.TrimSpace(req.Body)
	if utf8.RuneCountInString(desc) > maxMRDescRunes {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Invalid body"})
		return
	}
	source := stripOwnerPrefix(req.Head, a.projectOrgSlug(proj))
	target := strings.TrimSpace(req.Base)
	if !forge.ValidBranchName(source) || !forge.ValidBranchName(target) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Invalid head or base"})
		return
	}
	if source == target {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "head and base cannot be the same"})
		return
	}
	root := a.gitDir()
	repo := a.projectRepo(proj)
	if root == "" || !forge.Exists(root, repo) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": "Repository unavailable"})
		return
	}
	if !forge.BranchExists(root, repo, source) || !forge.BranchExists(root, repo, target) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "head or base branch not found"})
		return
	}
	if existing, found := a.findOpenMR(proj, source, target); found {
		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"message": fmt.Sprintf("A pull request already exists for %s → %s (#%d)", source, target, existing.Number),
		})
		return
	}
	mr, err := a.insertMergeRequest(proj, user, title, desc, source, target)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Server Error"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "github.compat.pr.create", fmt.Sprintf("%s#%d", a.ghFullName(proj), mr.Number))
	a.enqueueCIForOpenPR(proj, user, mr)
	c.JSON(http.StatusCreated, a.ghPullJSON(proj, mr))
}

func (a *App) ghPatchPull(c *gin.Context) {
	proj, user, mr, ok := a.loadGHPull(c)
	if !ok {
		return
	}
	var req struct {
		Title *string `json:"title"`
		Body  *string `json:"body"`
		State *string `json:"state"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request"})
		return
	}
	if req.State != nil {
		switch strings.ToLower(strings.TrimSpace(*req.State)) {
		case "closed":
			if mr.Status == store.MROpen {
				if !a.canCloseMR(user, proj, mr) {
					c.JSON(http.StatusForbidden, gin.H{"message": "Resource not accessible by integration"})
					return
				}
				if err := a.Store.DB.Model(&mr).Update("status", store.MRClosed).Error; err != nil {
					c.JSON(http.StatusInternalServerError, gin.H{"message": "Server Error"})
					return
				}
				mr.Status = store.MRClosed
				_ = a.Store.LogAudit(callerUsername(c), "github.compat.pr.close", fmt.Sprintf("%s#%d", a.ghFullName(proj), mr.Number))
			}
		case "open":
			// reopen não é necessário para release-please
		default:
			c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Invalid state"})
			return
		}
	}
	if mr.Status == store.MROpen && (req.Title != nil || req.Body != nil) {
		if user.ID != mr.AuthorID && !a.canMaintainerWrite(user, proj) {
			c.JSON(http.StatusForbidden, gin.H{"message": "Resource not accessible by integration"})
			return
		}
		updates := map[string]any{}
		if req.Title != nil {
			title := strings.TrimSpace(*req.Title)
			if title == "" || utf8.RuneCountInString(title) > maxMRTitleRunes {
				c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Invalid title"})
				return
			}
			mr.Title = title
			updates["title"] = title
		}
		if req.Body != nil {
			desc := strings.TrimSpace(*req.Body)
			if utf8.RuneCountInString(desc) > maxMRDescRunes {
				c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Invalid body"})
				return
			}
			mr.Description = desc
			updates["description"] = desc
		}
		if len(updates) > 0 {
			if err := a.Store.DB.Model(&mr).Updates(updates).Error; err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"message": "Server Error"})
				return
			}
		}
	}
	c.JSON(http.StatusOK, a.ghPullJSON(proj, mr))
}

func trimContentsPath(raw string) string {
	return strings.Trim(strings.ReplaceAll(raw, "\\", "/"), "/")
}

func (a *App) ghGetContents(c *gin.Context) {
	proj, _, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	path := trimContentsPath(c.Param("path"))
	ref := strings.TrimSpace(c.DefaultQuery("ref", a.ghDefaultBranch(proj)))
	body, binary, err := forge.ReadBlob(a.gitDir(), a.projectRepo(proj), ref, path)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"message": "Not Found"})
		return
	}
	if binary {
		c.JSON(http.StatusForbidden, gin.H{"message": "Binary file not supported"})
		return
	}
	name := path
	if i := strings.LastIndex(path, "/"); i >= 0 {
		name = path[i+1:]
	}
	c.JSON(http.StatusOK, gin.H{
		"type":     "file",
		"encoding": "base64",
		"size":     len(body),
		"name":     name,
		"path":     path,
		"content":  base64.StdEncoding.EncodeToString([]byte(body)),
		"sha":      "",
		"html_url": a.ghHTMLURL(proj, "blob/"+ref+"/"+path),
	})
}

func (a *App) ghPutContents(c *gin.Context) {
	proj, user, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Resource not accessible by integration"})
		return
	}
	path := trimContentsPath(c.Param("path"))
	var req struct {
		Message string `json:"message"`
		Content string `json:"content"`
		Branch  string `json:"branch"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request"})
		return
	}
	msg := strings.TrimSpace(req.Message)
	if msg == "" || utf8.RuneCountInString(msg) > 200 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Invalid message"})
		return
	}
	raw, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(req.Content, "\n", ""))
	if err != nil {
		raw = []byte(req.Content)
	}
	branch := strings.TrimSpace(req.Branch)
	if branch == "" {
		branch = a.ghDefaultBranch(proj)
	}
	res, err := forge.CommitFile(a.gitDir(), a.projectRepo(proj), forge.CommitFileOpts{
		Path:        path,
		Ref:         branch,
		Content:     string(raw),
		Message:     msg,
		AuthorName:  user.Username,
		AuthorEmail: user.Username + "@corp.ihuull.com",
	})
	if err != nil {
		switch {
		case errors.Is(err, forge.ErrUnchanged):
			c.JSON(http.StatusConflict, gin.H{"message": "No changes"})
		case errors.Is(err, forge.ErrEmptyMessage), errors.Is(err, forge.ErrContentHuge),
			errors.Is(err, forge.ErrBinaryEdit), errors.Is(err, forge.ErrInvalidSlug),
			errors.Is(err, forge.ErrInvalidBranch), errors.Is(err, forge.ErrEmptyRepo),
			errors.Is(err, forge.ErrBranchMissing):
			c.JSON(http.StatusUnprocessableEntity, gin.H{"message": err.Error()})
		default:
			c.JSON(http.StatusBadGateway, gin.H{"message": "Failed to commit"})
		}
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "github.compat.contents.put", fmt.Sprintf("%s %s %s", a.ghFullName(proj), res.Branch, path))
	name := path
	if i := strings.LastIndex(path, "/"); i >= 0 {
		name = path[i+1:]
	}
	c.JSON(http.StatusCreated, gin.H{
		"content": gin.H{
			"name":     name,
			"path":     path,
			"sha":      res.SHA,
			"type":     "file",
			"html_url": a.ghHTMLURL(proj, "blob/"+res.Branch+"/"+path),
		},
		"commit": gin.H{
			"sha":      res.SHA,
			"message":  msg,
			"html_url": a.ghHTMLURL(proj, "commit/"+res.SHA),
		},
	})
}

func (a *App) ghListTags(c *gin.Context) {
	proj, _, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	names, err := forge.ListTags(a.gitDir(), a.projectRepo(proj))
	if err != nil {
		c.JSON(http.StatusOK, []gin.H{})
		return
	}
	items := make([]gin.H, 0, len(names))
	for _, name := range names {
		sha, _ := forge.RevParseTag(a.gitDir(), a.projectRepo(proj), name)
		items = append(items, gin.H{
			"name":   name,
			"commit": gin.H{"sha": sha, "url": ""},
		})
	}
	c.JSON(http.StatusOK, items)
}

func (a *App) ghCreateGitTag(c *gin.Context) {
	proj, user, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Resource not accessible by integration"})
		return
	}
	var req struct {
		Tag     string `json:"tag"`
		Message string `json:"message"`
		Object  string `json:"object"`
		Type    string `json:"type"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request"})
		return
	}
	name := strings.TrimSpace(req.Tag)
	sha := strings.TrimSpace(req.Object)
	if name == "" || sha == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "tag and object are required"})
		return
	}
	if _, err := forge.RevParseRaw(a.gitDir(), a.projectRepo(proj), sha); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Object does not exist"})
		return
	}
	if err := forge.CreateTag(a.gitDir(), a.projectRepo(proj), name, sha); err != nil {
		if errors.Is(err, forge.ErrTagExists) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Reference already exists"})
			return
		}
		c.JSON(http.StatusBadGateway, gin.H{"message": "Failed to create tag"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "github.compat.tag.create", a.ghFullName(proj)+" "+name)
	c.JSON(http.StatusCreated, gin.H{
		"tag":     name,
		"sha":     sha,
		"message": req.Message,
		"object":  gin.H{"type": "commit", "sha": sha},
		"tagger":  gin.H{"name": user.Username, "email": user.Username + "@corp.ihuull.com"},
	})
}

func (a *App) ghCreateRelease(c *gin.Context) {
	proj, user, ok := a.loadGHRepo(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Resource not accessible by integration"})
		return
	}
	var req struct {
		TagName         string `json:"tag_name"`
		TargetCommitish string `json:"target_commitish"`
		Name            string `json:"name"`
		Body            string `json:"body"`
		Draft           bool   `json:"draft"`
		Prerelease      bool   `json:"prerelease"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request"})
		return
	}
	tag := strings.TrimSpace(req.TagName)
	if tag == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "tag_name is required"})
		return
	}
	target := strings.TrimSpace(req.TargetCommitish)
	if target == "" {
		target = a.ghDefaultBranch(proj)
	}
	sha, err := forge.RevParse(a.gitDir(), a.projectRepo(proj), target)
	if err != nil {
		sha, err = forge.RevParseRaw(a.gitDir(), a.projectRepo(proj), target)
		if err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Invalid target_commitish"})
			return
		}
	}
	if err := forge.CreateTag(a.gitDir(), a.projectRepo(proj), tag, sha); err != nil && !errors.Is(err, forge.ErrTagExists) {
		c.JSON(http.StatusBadGateway, gin.H{"message": "Failed to create tag for release"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = tag
	}
	rel, persistErr := a.persistProjectRelease(proj, user, tag, target, sha, name, req.Body, req.Draft, req.Prerelease)
	if persistErr != nil {
		// Tag já criada: release duplicada ou falha de DB — ainda devolve resposta GH.
		var existing store.ProjectRelease
		if a.Store.DB.Where("project_id = ? AND tag_name = ?", proj.ID, tag).First(&existing).Error == nil {
			rel = existing
		}
	}
	_ = a.Store.LogAudit(callerUsername(c), "github.compat.release.create", a.ghFullName(proj)+" "+tag)
	a.dispatchWebhooks(proj, store.WebhookEventRelease, map[string]any{
		"action": "published",
		"release": map[string]any{
			"tag_name":         tag,
			"name":             name,
			"body":             req.Body,
			"draft":            req.Draft,
			"prerelease":       req.Prerelease,
			"target_commitish": target,
			"html_url":         a.ghHTMLURL(proj, "releases/tag/"+tag),
		},
	})
	if rel.ID == 0 {
		// Sem linha no DB: resposta mínima compatível (release-please só precisa do id).
		now := time.Now().UTC().Format(time.RFC3339)
		c.JSON(http.StatusCreated, gin.H{
			"html_url":         a.ghHTMLURL(proj, "releases/tag/"+tag),
			"id":               time.Now().UnixNano() % 1_000_000_000,
			"tag_name":         tag,
			"target_commitish": target,
			"name":             name,
			"body":             req.Body,
			"draft":            req.Draft,
			"prerelease":       req.Prerelease,
			"created_at":       now,
			"published_at":     now,
			"author":           gin.H{"login": user.Username},
			"assets":           []gin.H{},
		})
		return
	}
	c.JSON(http.StatusCreated, a.ghReleaseJSON(proj, user, rel))
}

func (a *App) ghAddIssueLabels(c *gin.Context) {
	proj, user, mr, ok := a.loadGHPull(c)
	if !ok {
		return
	}
	if mr.Status != store.MROpen {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": "Pull request is not open"})
		return
	}
	if user.ID != mr.AuthorID && !a.canMaintainerWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Resource not accessible by integration"})
		return
	}
	var req struct {
		Labels []string `json:"labels"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "Invalid request"})
		return
	}
	add, err := sanitizeLabels(req.Labels)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": err.Error()})
		return
	}
	merged := append([]string{}, mr.Labels...)
	seen := map[string]struct{}{}
	for _, l := range merged {
		seen[strings.ToLower(l)] = struct{}{}
	}
	for _, l := range add {
		key := strings.ToLower(l)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		merged = append(merged, l)
	}
	merged, err = sanitizeLabels(merged)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"message": err.Error()})
		return
	}
	mr.Labels = merged
	if err := a.Store.DB.Model(&mr).Select("Labels").Updates(&mr).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Server Error"})
		return
	}
	c.JSON(http.StatusOK, ghLabelObjects(merged))
}

func (a *App) ghDeleteIssueLabel(c *gin.Context) {
	proj, user, mr, ok := a.loadGHPull(c)
	if !ok {
		return
	}
	if user.ID != mr.AuthorID && !a.canMaintainerWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"message": "Resource not accessible by integration"})
		return
	}
	name := strings.TrimSpace(c.Param("name"))
	if name == "" {
		c.JSON(http.StatusNotFound, gin.H{"message": "Label does not exist"})
		return
	}
	out := make([]string, 0, len(mr.Labels))
	found := false
	for _, l := range mr.Labels {
		if strings.EqualFold(l, name) {
			found = true
			continue
		}
		out = append(out, l)
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"message": "Label does not exist"})
		return
	}
	mr.Labels = out
	if err := a.Store.DB.Model(&mr).Select("Labels").Updates(&mr).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"message": "Server Error"})
		return
	}
	c.Status(http.StatusNoContent)
}
