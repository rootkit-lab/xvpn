package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
)

func (a *App) handleCompareBranches(c *gin.Context) {
	proj, _, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	base := strings.TrimSpace(c.Query("base"))
	head := strings.TrimSpace(c.Query("head"))
	if base == "" || head == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "base e head obrigatórios"})
		return
	}
	n, _ := strconv.Atoi(c.Query("n"))
	root := a.gitDir()
	repo := a.projectRepo(proj)
	if root == "" || !forge.Exists(root, repo) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "repositório git indisponível"})
		return
	}
	result, err := forge.CompareRange(root, repo, base, head, n)
	if err != nil {
		if errors.Is(err, forge.ErrEmptyRepo) || errors.Is(err, forge.ErrBranchMissing) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "ref inválida"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, result)
}

func (a *App) handleGetCommit(c *gin.Context) {
	proj, _, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	sha := strings.TrimSpace(c.Param("sha"))
	if sha == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "sha obrigatório"})
		return
	}
	root := a.gitDir()
	repo := a.projectRepo(proj)
	if root == "" || !forge.Exists(root, repo) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "repositório git indisponível"})
		return
	}
	view, err := forge.GetCommitView(root, repo, sha)
	if err != nil {
		if errors.Is(err, forge.ErrEmptyRepo) || errors.Is(err, forge.ErrBranchMissing) {
			c.JSON(http.StatusNotFound, gin.H{"error": "commit não encontrado"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, view)
}
