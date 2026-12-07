package api

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// Profile / user-scoped work projects (#85 D). ProjectID = 0.

func (a *App) handleListUserWorkProjects(c *gin.Context) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return
	}
	status := strings.TrimSpace(c.Query("status"))
	q := a.Store.DB.Where(
		"(project_id = 0 AND owner_user_id = ?) OR (project_id > 0 AND author_id = ?)",
		user.ID, user.ID,
	)
	if status != "" {
		if !store.WorkProjectStatus(status).Valid() {
			c.JSON(http.StatusBadRequest, gin.H{"error": "status inválido"})
			return
		}
		q = q.Where("status = ?", status)
	}
	if needle := strings.TrimSpace(c.Query("q")); needle != "" {
		q = q.Where("title LIKE ?", "%"+needle+"%")
	}
	var rows []store.WorkProject
	if err := q.Order("updated_at desc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]workProjectJSON, 0, len(rows))
	for _, wp := range rows {
		var proj store.Project
		if wp.ProjectID > 0 {
			_ = a.Store.DB.First(&proj, wp.ProjectID).Error
			if proj.ArchivedAt != nil || !a.canSeeProject(user, proj) {
				continue
			}
		}
		items = append(items, a.workProjectJSON(user, proj, wp, false))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleCreateUserWorkProject(c *gin.Context) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return
	}
	var req createWorkProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || utf8.RuneCountInString(title) > maxWorkTitleRunes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "título inválido"})
		return
	}
	layout, _, okTpl := workTemplate(req.Template)
	if !okTpl {
		c.JSON(http.StatusBadRequest, gin.H{"error": "template inválido"})
		return
	}
	columns, errCols := resolveCreateColumns(req.Template, req.Columns)
	if errCols != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": errCols.Error()})
		return
	}
	tpl := strings.ToLower(strings.TrimSpace(req.Template))
	if tpl == "" {
		tpl = "kanban"
	}
	var wp store.WorkProject
	err := a.Store.DB.Transaction(func(tx *gorm.DB) error {
		var last store.WorkProject
		number := uint(1)
		if err := tx.Where("project_id = 0").Order("number desc").First(&last).Error; err == nil {
			number = last.Number + 1
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		wp = store.WorkProject{
			ProjectID:   0,
			Number:      number,
			Title:       title,
			Description: strings.TrimSpace(req.Description),
			Status:      store.WorkProjectOpen,
			Layout:      layout,
			Template:    tpl,
			Columns:     columns,
			Views:       workViewsForTemplate(tpl, layout),
			Workflows:   defaultWorkWorkflows(),
			AuthorID:    user.ID,
			OwnerUserID: user.ID,
		}
		return tx.Create(&wp).Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.work.user.open", fmt.Sprintf("%d", wp.Number))
	c.JSON(http.StatusCreated, a.workProjectJSON(user, store.Project{}, wp, true))
}

func (a *App) loadUserWorkProject(c *gin.Context) (store.User, store.WorkProject, bool) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return store.User{}, store.WorkProject{}, false
	}
	n, err := strconv.ParseUint(c.Param("n"), 10, 64)
	if err != nil || n < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "número inválido"})
		return user, store.WorkProject{}, false
	}
	var wp store.WorkProject
	if err := a.Store.DB.Where("project_id = 0 AND owner_user_id = ? AND number = ?", user.ID, n).First(&wp).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "project não encontrado"})
		return user, store.WorkProject{}, false
	}
	return user, wp, true
}

func (a *App) handleGetUserWorkProject(c *gin.Context) {
	user, wp, ok := a.loadUserWorkProject(c)
	if !ok {
		return
	}
	a.persistWorkWorkflows(&wp)
	c.JSON(http.StatusOK, a.workProjectJSON(user, store.Project{}, wp, true))
}

func (a *App) handlePatchUserWorkProject(c *gin.Context) {
	user, wp, ok := a.loadUserWorkProject(c)
	if !ok {
		return
	}
	var req patchWorkProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" || utf8.RuneCountInString(title) > maxWorkTitleRunes {
			c.JSON(http.StatusBadRequest, gin.H{"error": "título inválido"})
			return
		}
		wp.Title = title
	}
	if req.Description != nil {
		wp.Description = strings.TrimSpace(*req.Description)
	}
	if req.Status != nil {
		st := store.WorkProjectStatus(strings.TrimSpace(*req.Status))
		if !st.Valid() {
			c.JSON(http.StatusBadRequest, gin.H{"error": "status inválido"})
			return
		}
		if st == store.WorkProjectClosed && wp.Status == store.WorkProjectOpen {
			now := time.Now()
			wp.Status = store.WorkProjectClosed
			wp.ClosedAt = &now
		}
		if st == store.WorkProjectOpen && wp.Status == store.WorkProjectClosed {
			wp.Status = store.WorkProjectOpen
			wp.ClosedAt = nil
		}
	}
	ensureWorkViews(&wp)
	if req.AddView != nil {
		name := strings.TrimSpace(req.AddView.Name)
		layout := strings.ToLower(strings.TrimSpace(req.AddView.Layout))
		if name == "" || (layout != "board" && layout != "table" && layout != "list") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "add_view inválido"})
			return
		}
		id := strings.TrimSpace(req.AddView.ID)
		if id == "" {
			id = fmt.Sprintf("view-%d", time.Now().UnixNano())
		}
		for _, v := range wp.Views {
			if v.ID == id {
				c.JSON(http.StatusConflict, gin.H{"error": "view id já existe"})
				return
			}
		}
		wp.Views = append(wp.Views, store.WorkProjectView{
			ID:     id,
			Name:   name,
			Layout: layout,
			Filter: strings.TrimSpace(req.AddView.Filter),
		})
	}
	if req.SeedRoadmapViews != nil && *req.SeedRoadmapViews {
		if strings.ToLower(strings.TrimSpace(wp.Template)) != "roadmap" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "seed_roadmap_views só aplica a projects template roadmap"})
			return
		}
		wp.Views = roadmapWorkViews()
	}
	if req.RemoveView != nil {
		rid := strings.TrimSpace(*req.RemoveView)
		if len(wp.Views) <= 1 {
			c.JSON(http.StatusConflict, gin.H{"error": "é necessário manter pelo menos uma view"})
			return
		}
		next := make([]store.WorkProjectView, 0, len(wp.Views))
		found := false
		for _, v := range wp.Views {
			if v.ID == rid {
				found = true
				continue
			}
			next = append(next, v)
		}
		if !found {
			c.JSON(http.StatusNotFound, gin.H{"error": "view não encontrada"})
			return
		}
		wp.Views = next
	}
	if req.Workflows != nil {
		if msg := applyWorkflowsPatch(&wp, *req.Workflows); msg != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": msg})
			return
		}
	}
	if columnPatchRequested(req) {
		if st, msg, err := a.patchWorkProjectColumns(a.Store.DB, &wp, req); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
			return
		} else if st != 0 {
			c.JSON(st, gin.H{"error": msg})
			return
		}
	}
	if err := a.Store.DB.Save(&wp).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, a.workProjectJSON(user, store.Project{}, wp, true))
}

func (a *App) handleDeleteUserWorkProject(c *gin.Context) {
	user, wp, ok := a.loadUserWorkProject(c)
	if !ok {
		return
	}
	_ = a.Store.DB.Where("work_project_id = ?", wp.ID).Delete(&store.WorkItem{}).Error
	if err := a.Store.DB.Delete(&wp).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(user.Username, "project.work.user.delete", fmt.Sprintf("%d", wp.Number))
	c.Status(http.StatusNoContent)
}

func (a *App) handleCreateUserWorkItem(c *gin.Context) {
	user, wp, ok := a.loadUserWorkProject(c)
	if !ok {
		return
	}
	if wp.Status != store.WorkProjectOpen {
		c.JSON(http.StatusConflict, gin.H{"error": "project fechado"})
		return
	}
	var req createWorkItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	if req.Issue != nil || req.MR != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "projects de perfil só aceitam draft items nesta fase"})
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || utf8.RuneCountInString(title) > maxWorkTitleRunes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "título inválido"})
		return
	}
	col, okCol := matchColumn(wp.Columns, req.Column)
	if !okCol {
		c.JSON(http.StatusBadRequest, gin.H{"error": "coluna inválida"})
		return
	}
	pos := 0
	var last store.WorkItem
	if err := a.Store.DB.Where("work_project_id = ? AND column = ?", wp.ID, col).Order("position desc").First(&last).Error; err == nil {
		pos = last.Position + 1
	}
	item := store.WorkItem{
		WorkProjectID: wp.ID,
		Title:         title,
		Column:        col,
		Position:      pos,
		AuthorID:      user.ID,
	}
	if err := a.Store.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusCreated, a.workItemJSON(store.Project{}, item))
}

func (a *App) handlePatchUserWorkItem(c *gin.Context) {
	user, wp, ok := a.loadUserWorkProject(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}
	var item store.WorkItem
	if err := a.Store.DB.Where("id = ? AND work_project_id = ?", id, wp.ID).First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "item não encontrado"})
		return
	}
	var req patchWorkItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" || utf8.RuneCountInString(title) > maxWorkTitleRunes {
			c.JSON(http.StatusBadRequest, gin.H{"error": "título inválido"})
			return
		}
		item.Title = title
	}
	if req.Column != nil {
		col, okCol := matchColumn(wp.Columns, *req.Column)
		if !okCol {
			c.JSON(http.StatusBadRequest, gin.H{"error": "coluna inválida"})
			return
		}
		item.Column = col
	}
	if req.Position != nil {
		item.Position = *req.Position
	}
	if err := a.Store.DB.Save(&item).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = user
	c.JSON(http.StatusOK, a.workItemJSON(store.Project{}, item))
}

func (a *App) handleDeleteUserWorkItem(c *gin.Context) {
	_, wp, ok := a.loadUserWorkProject(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}
	res := a.Store.DB.Where("id = ? AND work_project_id = ?", id, wp.ID).Delete(&store.WorkItem{})
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "item não encontrado"})
		return
	}
	c.Status(http.StatusNoContent)
}
