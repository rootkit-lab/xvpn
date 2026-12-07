package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

type labelJSON struct {
	Name        string `json:"name"`
	Color       string `json:"color"`
	Description string `json:"description,omitempty"`
}

type createLabelRequest struct {
	Name        string `json:"name"`
	Color       string `json:"color"`
	Description string `json:"description"`
}

type patchLabelRequest struct {
	Color       *string `json:"color"`
	Description *string `json:"description"`
}

func normalizeLabelHex(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("cor inválida")
	}
	if !strings.HasPrefix(s, "#") {
		s = "#" + s
	}
	if len(s) != 7 {
		return "", errors.New("cor inválida")
	}
	for _, r := range s[1:] {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
			return "", errors.New("cor inválida")
		}
	}
	return strings.ToLower(s), nil
}

func (a *App) labelColorFor(proj store.Project, name string) string {
	var row store.ProjectLabel
	if err := a.Store.DB.Where("project_id = ? AND name = ?", proj.ID, name).First(&row).Error; err == nil {
		if c, err := normalizeLabelHex(row.Color); err == nil {
			return c
		}
	}
	return "#" + labelColor(name)
}

func (a *App) labelsJSON(proj store.Project, names []string) []labelJSON {
	if len(names) == 0 {
		return nil
	}
	rows := make([]store.ProjectLabel, 0)
	_ = a.Store.DB.Where("project_id = ?", proj.ID).Find(&rows).Error
	byLower := make(map[string]store.ProjectLabel, len(rows))
	for _, row := range rows {
		byLower[strings.ToLower(row.Name)] = row
	}
	out := make([]labelJSON, 0, len(names))
	for _, name := range names {
		lj := labelJSON{Name: name, Color: "#" + labelColor(name)}
		if row, ok := byLower[strings.ToLower(name)]; ok {
			if c, err := normalizeLabelHex(row.Color); err == nil {
				lj.Color = c
			}
			lj.Description = row.Description
		}
		out = append(out, lj)
	}
	return out
}

func (a *App) ensureProjectLabels(tx *gorm.DB, projectID uint, names []string) error {
	for _, name := range names {
		var existing store.ProjectLabel
		err := tx.Where("project_id = ? AND name = ?", projectID, name).First(&existing).Error
		if err == nil {
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		row := store.ProjectLabel{
			ProjectID: projectID,
			Name:      name,
			Color:     "#" + labelColor(name),
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

func (a *App) handleListIssueLabels(c *gin.Context) {
	proj, _, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	var rows []store.ProjectLabel
	if err := a.Store.DB.Where("project_id = ?", proj.ID).Order("name asc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	seen := map[string]struct{}{}
	items := make([]labelJSON, 0, len(rows))
	for _, row := range rows {
		key := strings.ToLower(row.Name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		color := row.Color
		if c, err := normalizeLabelHex(color); err == nil {
			color = c
		} else {
			color = "#" + labelColor(row.Name)
		}
		items = append(items, labelJSON{Name: row.Name, Color: color, Description: row.Description})
	}
	var issues []store.Issue
	if err := a.Store.DB.Select("labels").Where("project_id = ?", proj.ID).Limit(500).Find(&issues).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	for _, it := range issues {
		for _, lb := range it.Labels {
			key := strings.ToLower(lb)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			items = append(items, labelJSON{Name: lb, Color: a.labelColorFor(proj, lb)})
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleCreateIssueLabel(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	if !a.canMaintainerWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para criar label"})
		return
	}
	var req createLabelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > maxLabelRunes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nome inválido"})
		return
	}
	color := "#" + labelColor(name)
	if strings.TrimSpace(req.Color) != "" {
		normalized, err := normalizeLabelHex(req.Color)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		color = normalized
	}
	var dup store.ProjectLabel
	if err := a.Store.DB.Where("project_id = ? AND name = ?", proj.ID, name).First(&dup).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "label já existe"})
		return
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	row := store.ProjectLabel{
		ProjectID:   proj.ID,
		Name:        name,
		Color:       color,
		Description: strings.TrimSpace(req.Description),
	}
	if err := a.Store.DB.Create(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusCreated, labelJSON{Name: row.Name, Color: row.Color, Description: row.Description})
}

func (a *App) handlePatchIssueLabel(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	if !a.canMaintainerWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para editar label"})
		return
	}
	name := strings.TrimSpace(c.Param("name"))
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "label inválida"})
		return
	}
	var row store.ProjectLabel
	if err := a.Store.DB.Where("project_id = ? AND name = ?", proj.ID, name).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "label não encontrada"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	var req patchLabelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	if req.Color != nil {
		normalized, err := normalizeLabelHex(*req.Color)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		row.Color = normalized
	}
	if req.Description != nil {
		row.Description = strings.TrimSpace(*req.Description)
	}
	if err := a.Store.DB.Save(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.label.patch", fmt.Sprintf("%s:%s", proj.Slug, row.Name))
	c.JSON(http.StatusOK, labelJSON{Name: row.Name, Color: row.Color, Description: row.Description})
}

func (a *App) handleDeleteIssueLabel(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	if !a.canMaintainerWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para apagar label"})
		return
	}
	name := strings.TrimSpace(c.Param("name"))
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "label inválida"})
		return
	}
	res := a.Store.DB.Where("project_id = ? AND name = ?", proj.ID, name).Delete(&store.ProjectLabel{})
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "label não encontrada"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.label.delete", fmt.Sprintf("%s:%s", proj.Slug, name))
	c.Status(http.StatusNoContent)
}
