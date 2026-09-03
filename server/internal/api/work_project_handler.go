package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

const maxWorkTitleRunes = 120

type workProjectJSON struct {
	Number      uint                        `json:"number"`
	Title       string                      `json:"title"`
	Description string                      `json:"description"`
	Status      store.WorkProjectStatus     `json:"status"`
	Layout      string                      `json:"layout"`
	Template    string                      `json:"template"`
	Columns     []string                    `json:"columns"`
	Views       []store.WorkProjectView     `json:"views"`
	Workflows   []store.WorkProjectWorkflow `json:"workflows"`
	ItemCount   int64                       `json:"item_count"`
	Author      string                      `json:"author"`
	Repo        string                      `json:"repo,omitempty"`
	Org         string                      `json:"org,omitempty"`
	Slug        string                      `json:"slug,omitempty"`
	ClosedAt    *time.Time                  `json:"closed_at,omitempty"`
	CreatedAt   time.Time                   `json:"created_at"`
	UpdatedAt   time.Time                   `json:"updated_at"`
	CanUpdate   bool                        `json:"can_update,omitempty"`
	Items       []workItemJSON              `json:"items,omitempty"`
}

type workItemLabelJSON struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

type workItemJSON struct {
	ID          uint                `json:"id"`
	Title       string              `json:"title"`
	Column      string              `json:"column"`
	Position    int                 `json:"position"`
	Issue       *uint               `json:"issue,omitempty"`
	MR          *uint               `json:"mr,omitempty"`
	IssueStatus string              `json:"issue_status,omitempty"`
	MRStatus    string              `json:"mr_status,omitempty"`
	Labels      []workItemLabelJSON `json:"labels,omitempty"`
	Assignees   []string            `json:"assignees,omitempty"`
	Milestone   *uint               `json:"milestone,omitempty"`
	Author      string              `json:"author"`
	CreatedAt   time.Time           `json:"created_at"`
}

type createWorkProjectRequest struct {
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Template    string   `json:"template"`
	Columns     []string `json:"columns"`
}

type patchWorkProjectRequest struct {
	Title            *string                      `json:"title"`
	Description      *string                      `json:"description"`
	Status           *string                      `json:"status"`
	Columns          *[]string                    `json:"columns"`
	AddColumn        *string                      `json:"add_column"`
	RenameColumn     *renameColumnRequest         `json:"rename_column"`
	RemoveColumn     *removeColumnRequest         `json:"remove_column"`
	AddView          *store.WorkProjectView       `json:"add_view"`
	RemoveView       *string                      `json:"remove_view"`
	SeedRoadmapViews *bool                        `json:"seed_roadmap_views"`
	Workflows        *[]store.WorkProjectWorkflow `json:"workflows"`
}

type createWorkItemRequest struct {
	Title  string `json:"title"`
	Issue  *uint  `json:"issue"`
	MR     *uint  `json:"mr"`
	Column string `json:"column"`
}

type patchWorkItemRequest struct {
	Title    *string `json:"title"`
	Column   *string `json:"column"`
	Position *int    `json:"position"`
}

func workTemplate(name string) (layout string, columns []string, ok bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "", "board", "kanban":
		return "board", []string{"Todo", "In Progress", "Done"}, true
	case "table":
		return "table", []string{"Todo", "In Progress", "Done"}, true
	case "list":
		return "list", []string{"Todo", "In Progress", "Done"}, true
	case "bug":
		return "board", []string{"Triage", "In Progress", "Done"}, true
	case "roadmap":
		return "board", []string{"Up Next", "Exploring", "Shipped", "Paused"}, true
	default:
		return "", nil, false
	}
}

func defaultWorkViews(primaryLayout string) []store.WorkProjectView {
	primary := strings.ToLower(strings.TrimSpace(primaryLayout))
	if primary == "" {
		primary = "board"
	}
	views := []store.WorkProjectView{
		{ID: "board", Name: "Board", Layout: "board"},
		{ID: "table", Name: "Table", Layout: "table"},
		{ID: "list", Name: "List", Layout: "list"},
	}
	// Put primary layout first for UX.
	for i, v := range views {
		if v.Layout == primary {
			views[0], views[i] = views[i], views[0]
			break
		}
	}
	return views
}

func roadmapWorkViews() []store.WorkProjectView {
	return []store.WorkProjectView{
		{ID: "all", Name: "All Items", Layout: "board"},
		{ID: "in-progress", Name: "In Progress", Layout: "board", Filter: "label:phase/active OR label:phase/in-review"},
		{ID: "shipped", Name: "Recently Shipped", Layout: "board", Filter: "label:phase/shipped"},
		{ID: "planning", Name: "Planning", Layout: "board", Filter: "label:phase/planning"},
	}
}

func workViewsForTemplate(template, primaryLayout string) []store.WorkProjectView {
	if strings.ToLower(strings.TrimSpace(template)) == "roadmap" {
		return roadmapWorkViews()
	}
	return defaultWorkViews(primaryLayout)
}

func ensureWorkViews(wp *store.WorkProject) {
	if len(wp.Views) > 0 {
		return
	}
	wp.Views = defaultWorkViews(wp.Layout)
}

func matchColumn(columns []string, raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" && len(columns) > 0 {
		return columns[0], true
	}
	for _, col := range columns {
		if strings.EqualFold(col, raw) {
			return col, true
		}
	}
	return "", false
}

func (a *App) workProjectJSON(user store.User, proj store.Project, wp store.WorkProject, withItems bool) workProjectJSON {
	ensureWorkViews(&wp)
	ensureWorkWorkflows(&wp)
	out := workProjectJSON{
		Number:      wp.Number,
		Title:       wp.Title,
		Description: wp.Description,
		Status:      wp.Status,
		Layout:      wp.Layout,
		Template:    wp.Template,
		Columns:     wp.Columns,
		Views:       wp.Views,
		Workflows:   wp.Workflows,
		ClosedAt:    wp.ClosedAt,
		CreatedAt:   wp.CreatedAt,
		UpdatedAt:   wp.UpdatedAt,
	}
	if out.Columns == nil {
		out.Columns = []string{}
	}
	if out.Views == nil {
		out.Views = []store.WorkProjectView{}
	}
	if out.Workflows == nil {
		out.Workflows = []store.WorkProjectWorkflow{}
	}
	var author store.User
	if a.Store.DB.First(&author, wp.AuthorID).Error == nil {
		out.Author = author.Username
	}
	if wp.ProjectID > 0 {
		org := a.projectOrgSlug(proj)
		out.Org = org
		out.Slug = proj.Slug
		out.Repo = a.projectRepo(proj)
	}
	_ = a.Store.DB.Model(&store.WorkItem{}).Where("work_project_id = ? AND archived_at IS NULL", wp.ID).Count(&out.ItemCount).Error
	if wp.ProjectID == 0 {
		out.CanUpdate = user.ID == wp.OwnerUserID || user.ID == wp.AuthorID
	} else {
		out.CanUpdate = a.canMaintainerWrite(user, proj) || user.ID == wp.AuthorID
	}
	if withItems {
		var rows []store.WorkItem
		_ = a.Store.DB.Where("work_project_id = ? AND archived_at IS NULL", wp.ID).Order("position asc, id asc").Find(&rows).Error
		out.Items = a.workItemsJSON(proj, rows)
	}
	return out
}

// workItemsJSON serializes items with batched author/issue lookups.
func (a *App) workItemsJSON(proj store.Project, rows []store.WorkItem) []workItemJSON {
	authorIDs := make([]uint, 0, len(rows))
	seenAuthors := make(map[uint]struct{}, len(rows))
	issueNums := make([]uint, 0, len(rows))
	seenIssues := make(map[uint]struct{}, len(rows))
	mrNums := make([]uint, 0, len(rows))
	seenMRs := make(map[uint]struct{}, len(rows))
	for _, it := range rows {
		if it.AuthorID != 0 {
			if _, ok := seenAuthors[it.AuthorID]; !ok {
				seenAuthors[it.AuthorID] = struct{}{}
				authorIDs = append(authorIDs, it.AuthorID)
			}
		}
		if it.IssueNumber != nil && proj.ID > 0 {
			n := *it.IssueNumber
			if _, ok := seenIssues[n]; !ok {
				seenIssues[n] = struct{}{}
				issueNums = append(issueNums, n)
			}
		}
		if it.MRNumber != nil && proj.ID > 0 {
			n := *it.MRNumber
			if _, ok := seenMRs[n]; !ok {
				seenMRs[n] = struct{}{}
				mrNums = append(mrNums, n)
			}
		}
	}
	names := make(map[uint]string, len(authorIDs))
	if len(authorIDs) > 0 {
		var users []store.User
		_ = a.Store.DB.Select("id", "username").Where("id IN ?", authorIDs).Find(&users).Error
		for _, u := range users {
			names[u.ID] = u.Username
		}
	}
	issuesByNum := make(map[uint]store.Issue, len(issueNums))
	mrsByNum := make(map[uint]store.MergeRequest, len(mrNums))
	assigneeIDs := make([]uint, 0)
	seenAssignees := make(map[uint]struct{})
	if len(issueNums) > 0 {
		var issues []store.Issue
		_ = a.Store.DB.Where("project_id = ? AND number IN ?", proj.ID, issueNums).Find(&issues).Error
		for _, iss := range issues {
			issuesByNum[iss.Number] = iss
			for _, id := range iss.AssigneeIDs {
				if _, ok := seenAssignees[id]; ok {
					continue
				}
				seenAssignees[id] = struct{}{}
				assigneeIDs = append(assigneeIDs, id)
			}
		}
	}
	if len(mrNums) > 0 {
		var mrs []store.MergeRequest
		_ = a.Store.DB.Where("project_id = ? AND number IN ?", proj.ID, mrNums).Find(&mrs).Error
		for _, mr := range mrs {
			mrsByNum[mr.Number] = mr
		}
	}
	assigneeNames := make(map[uint]string, len(assigneeIDs))
	if len(assigneeIDs) > 0 {
		var users []store.User
		_ = a.Store.DB.Select("id", "username").Where("id IN ?", assigneeIDs).Find(&users).Error
		for _, u := range users {
			assigneeNames[u.ID] = u.Username
		}
	}
	out := make([]workItemJSON, 0, len(rows))
	for _, it := range rows {
		row := workItemJSON{
			ID:        it.ID,
			Title:     it.Title,
			Column:    it.Column,
			Position:  it.Position,
			Issue:     it.IssueNumber,
			MR:        it.MRNumber,
			Author:    names[it.AuthorID],
			CreatedAt: it.CreatedAt,
		}
		if it.IssueNumber != nil {
			if iss, ok := issuesByNum[*it.IssueNumber]; ok {
				for _, lj := range a.labelsJSON(proj, iss.Labels) {
					row.Labels = append(row.Labels, workItemLabelJSON{
						Name:  lj.Name,
						Color: strings.TrimPrefix(lj.Color, "#"),
					})
				}
				for _, id := range iss.AssigneeIDs {
					if u, ok := assigneeNames[id]; ok {
						row.Assignees = append(row.Assignees, u)
					}
				}
				row.Milestone = iss.MilestoneID
				row.IssueStatus = string(iss.Status)
			}
		}
		if it.MRNumber != nil {
			if mr, ok := mrsByNum[*it.MRNumber]; ok {
				row.MRStatus = string(mr.Status)
			}
		}
		out = append(out, row)
	}
	return out
}

func (a *App) workItemJSON(proj store.Project, it store.WorkItem) workItemJSON {
	items := a.workItemsJSON(proj, []store.WorkItem{it})
	if len(items) == 0 {
		return workItemJSON{}
	}
	return items[0]
}

func (a *App) loadWorkProject(c *gin.Context) (store.Project, store.User, store.WorkProject, bool) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return store.Project{}, store.User{}, store.WorkProject{}, false
	}
	var n uint
	if _, err := parseUintParam(c, "n", &n); err != nil || n == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "project inválido"})
		return proj, user, store.WorkProject{}, false
	}
	var wp store.WorkProject
	if err := a.Store.DB.Where("project_id = ? AND number = ?", proj.ID, n).First(&wp).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "project não encontrado"})
		return proj, user, store.WorkProject{}, false
	}
	return proj, user, wp, true
}

func (a *App) handleListWorkProjects(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	q := a.Store.DB.Where("project_id = ?", proj.ID)
	if st := strings.TrimSpace(c.Query("status")); st != "" {
		if !store.WorkProjectStatus(st).Valid() {
			c.JSON(http.StatusBadRequest, gin.H{"error": "status inválido"})
			return
		}
		q = q.Where("status = ?", st)
	}
	if qstr := strings.TrimSpace(c.Query("q")); qstr != "" {
		q = q.Where("title LIKE ?", "%"+qstr+"%")
	}
	var rows []store.WorkProject
	if err := q.Order("number desc").Limit(80).Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]workProjectJSON, 0, len(rows))
	for _, wp := range rows {
		items = append(items, a.workProjectJSON(user, proj, wp, false))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleCreateWorkProject(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	if !a.canReporterWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para criar project"})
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
		if err := tx.Where("project_id = ?", proj.ID).Order("number desc").First(&last).Error; err == nil {
			number = last.Number + 1
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		wp = store.WorkProject{
			ProjectID:   proj.ID,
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
	_ = a.Store.LogAudit(callerUsername(c), "project.work.open", fmt.Sprintf("%s/%d", proj.Slug, wp.Number))
	c.JSON(http.StatusCreated, a.workProjectJSON(user, proj, wp, true))
}

func (a *App) handleGetWorkProject(c *gin.Context) {
	proj, user, wp, ok := a.loadWorkProject(c)
	if !ok {
		return
	}
	a.hydrateWorkProject(proj, &wp)
	c.JSON(http.StatusOK, a.workProjectJSON(user, proj, wp, true))
}

func (a *App) handlePatchWorkProject(c *gin.Context) {
	proj, user, wp, ok := a.loadWorkProject(c)
	if !ok {
		return
	}
	if !a.canMaintainerWrite(user, proj) && user.ID != wp.AuthorID {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para editar o project"})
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
			c.JSON(http.StatusBadRequest, gin.H{"error": "add_view inválido (name + layout board|table|list)"})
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
		if rid == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "remove_view inválido"})
			return
		}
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
	if wp.Status == store.WorkProjectOpen && wp.ClosedAt == nil {
		_ = a.Store.DB.Model(&wp).Update("closed_at", nil).Error
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.work.patch", fmt.Sprintf("%s/%d", proj.Slug, wp.Number))
	c.JSON(http.StatusOK, a.workProjectJSON(user, proj, wp, true))
}

func (a *App) handleListWorkItems(c *gin.Context) {
	proj, _, wp, ok := a.loadWorkProject(c)
	if !ok {
		return
	}
	var rows []store.WorkItem
	if err := a.Store.DB.Where("work_project_id = ? AND archived_at IS NULL", wp.ID).Order("position asc, id asc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": a.workItemsJSON(proj, rows)})
}

func (a *App) handleCreateWorkItem(c *gin.Context) {
	proj, user, wp, ok := a.loadWorkProject(c)
	if !ok {
		return
	}
	if !a.canReporterWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para criar item"})
		return
	}
	if wp.Status != store.WorkProjectOpen {
		c.JSON(http.StatusBadRequest, gin.H{"error": "project fechado"})
		return
	}
	var req createWorkItemRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	col, okCol := matchColumn(wp.Columns, req.Column)
	if !okCol {
		c.JSON(http.StatusBadRequest, gin.H{"error": "coluna inválida"})
		return
	}
	title := strings.TrimSpace(req.Title)
	var issueN, mrN *uint
	if req.Issue != nil && *req.Issue > 0 {
		var issue store.Issue
		if err := a.Store.DB.Where("project_id = ? AND number = ?", proj.ID, *req.Issue).First(&issue).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "issue não encontrada"})
			return
		}
		if !a.canSeeRestrictedIssue(user, proj, issue) {
			c.JSON(http.StatusNotFound, gin.H{"error": "issue não encontrada"})
			return
		}
		var dup int64
		_ = a.Store.DB.Model(&store.WorkItem{}).Where("work_project_id = ? AND issue_number = ?", wp.ID, issue.Number).Count(&dup).Error
		if dup > 0 {
			c.JSON(http.StatusConflict, gin.H{"error": "issue já está neste project"})
			return
		}
		n := issue.Number
		issueN = &n
		if title == "" {
			title = issue.Title
		}
	}
	if req.MR != nil && *req.MR > 0 {
		var mr store.MergeRequest
		if err := a.Store.DB.Where("project_id = ? AND number = ?", proj.ID, *req.MR).First(&mr).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "pull request não encontrado"})
			return
		}
		var dup int64
		_ = a.Store.DB.Model(&store.WorkItem{}).Where("work_project_id = ? AND mr_number = ?", wp.ID, mr.Number).Count(&dup).Error
		if dup > 0 {
			c.JSON(http.StatusConflict, gin.H{"error": "PR já está neste project"})
			return
		}
		n := mr.Number
		mrN = &n
		if title == "" {
			title = mr.Title
		}
	}
	if title == "" || utf8.RuneCountInString(title) > maxWorkTitleRunes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "título inválido"})
		return
	}
	var last store.WorkItem
	pos := 0
	if err := a.Store.DB.Where("work_project_id = ? AND column = ?", wp.ID, col).Order("position desc").First(&last).Error; err == nil {
		pos = last.Position + 1
	}
	item := store.WorkItem{
		WorkProjectID: wp.ID,
		IssueNumber:   issueN,
		MRNumber:      mrN,
		Title:         title,
		Column:        col,
		Position:      pos,
		AuthorID:      user.ID,
	}
	if err := a.Store.DB.Create(&item).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	ensureWorkWorkflows(&wp)
	a.applyItemAdded(proj, wp, &item)
	c.JSON(http.StatusCreated, a.workItemJSON(proj, item))
}

func (a *App) handlePatchWorkItem(c *gin.Context) {
	proj, user, wp, ok := a.loadWorkProject(c)
	if !ok {
		return
	}
	if !a.canReporterWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para mover item"})
		return
	}
	var id uint
	if _, err := parseUintParam(c, "id", &id); err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "item inválido"})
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
	if req.Column != nil {
		ensureWorkWorkflows(&wp)
		a.applyAutoClose(proj, user, wp, item)
	}
	c.JSON(http.StatusOK, a.workItemJSON(proj, item))
}

func (a *App) handleDeleteWorkItem(c *gin.Context) {
	proj, user, wp, ok := a.loadWorkProject(c)
	if !ok {
		return
	}
	var id uint
	if _, err := parseUintParam(c, "id", &id); err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "item inválido"})
		return
	}
	var item store.WorkItem
	if err := a.Store.DB.Where("id = ? AND work_project_id = ?", id, wp.ID).First(&item).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "item não encontrado"})
		return
	}
	if user.ID != item.AuthorID && !a.canMaintainerWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para remover item"})
		return
	}
	if err := a.Store.DB.Delete(&item).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (a *App) handleDeleteWorkProject(c *gin.Context) {
	proj, user, wp, ok := a.loadWorkProject(c)
	if !ok {
		return
	}
	if user.ID != wp.AuthorID && !a.canMaintainerWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para apagar o project"})
		return
	}
	if err := a.Store.DB.Where("work_project_id = ?", wp.ID).Delete(&store.WorkItem{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if err := a.Store.DB.Delete(&wp).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.work.delete", fmt.Sprintf("%s/%d", proj.Slug, wp.Number))
	c.Status(http.StatusNoContent)
}
