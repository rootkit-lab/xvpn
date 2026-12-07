package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

type orgTeamJSON struct {
	Slug      string                 `json:"slug"`
	Name      string                 `json:"name"`
	Parent    string                 `json:"parent,omitempty"`
	Repos     []projectResponse      `json:"repos"`
	Templates []workflowTemplateJSON `json:"templates,omitempty"`
}

type orgHomeJSON struct {
	Slug        string            `json:"slug"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Teams       []orgTeamJSON     `json:"teams"`
	Root        []projectResponse `json:"root"`
}

type orgTeamMemberJSON struct {
	UserID   uint   `json:"user_id"`
	Username string `json:"username"`
}

func (a *App) loadOrgParam(c *gin.Context) (store.ForgeOrganization, store.User, bool) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return store.ForgeOrganization{}, user, false
	}
	org, ok := a.loadOrganization(c.Param("org"))
	if !ok {
		// URL curta /:slug — se bate um único projeto visível, sugere /org/slug.
		if redir := a.uniqueProjectRedirect(user, c.Param("org")); redir != "" {
			c.JSON(http.StatusNotFound, gin.H{
				"error":    "organização não encontrada",
				"redirect": redir,
			})
			return store.ForgeOrganization{}, user, false
		}
		c.JSON(http.StatusNotFound, gin.H{"error": "organização não encontrada"})
		return store.ForgeOrganization{}, user, false
	}
	return org, user, true
}

// uniqueProjectRedirect devolve "org/slug" se exatamente um projeto visível
// tiver esse slug (atalho para /evilsuite-v3 → /rootkit-lab/evilsuite-v3).
func (a *App) uniqueProjectRedirect(user store.User, slug string) string {
	slug = strings.TrimSpace(slug)
	if slug == "" || store.ReservedOrgSlug(slug) {
		return ""
	}
	var projects []store.Project
	if err := a.Store.DB.Preload("Organization").Where("slug = ? AND archived_at IS NULL", slug).Find(&projects).Error; err != nil {
		return ""
	}
	var hit *store.Project
	for i := range projects {
		if !a.canSeeProject(user, projects[i]) {
			continue
		}
		if hit != nil {
			return "" // ambíguo
		}
		hit = &projects[i]
	}
	if hit == nil || hit.Organization.Slug == "" {
		return ""
	}
	return hit.Organization.Slug + "/" + hit.Slug
}

func (a *App) handleGetOrg(c *gin.Context) {
	org, user, ok := a.loadOrgParam(c)
	if !ok {
		return
	}
	var teams []store.OrgTeam
	_ = a.Store.DB.Where("organization_id = ?", org.ID).Order("id").Find(&teams).Error
	parentSlug := map[uint]string{}
	for i := range teams {
		parentSlug[teams[i].ID] = teams[i].Slug
	}
	out := orgHomeJSON{
		Slug: org.Slug, Name: org.Name, Description: org.Description,
		Teams: make([]orgTeamJSON, 0, len(teams)),
		Root:  []projectResponse{},
	}
	var projs []store.Project
	_ = a.Store.DB.Where("organization_id = ? AND archived_at IS NULL", org.ID).Order("slug").Find(&projs).Error
	visible := make([]store.Project, 0, len(projs))
	for i := range projs {
		if a.canSeeProject(user, projs[i]) {
			visible = append(visible, projs[i])
		}
	}
	cards := a.decorateProjectCards(user, visible, true)
	byID := map[uint]projectResponse{}
	for i, p := range visible {
		byID[p.ID] = cards[i]
	}
	byTeam := map[uint][]projectResponse{}
	for i := range visible {
		card := byID[visible[i].ID]
		if visible[i].TeamID == nil || *visible[i].TeamID == 0 {
			out.Root = append(out.Root, card)
			continue
		}
		byTeam[*visible[i].TeamID] = append(byTeam[*visible[i].TeamID], card)
	}
	for i := range teams {
		item := orgTeamJSON{
			Slug: teams[i].Slug, Name: teams[i].Name,
			Repos: byTeam[teams[i].ID],
		}
		if item.Repos == nil {
			item.Repos = []projectResponse{}
		}
		if teams[i].ParentID != nil {
			item.Parent = parentSlug[*teams[i].ParentID]
		}
		if teams[i].Slug == "workflows" {
			item.Templates = openWorkflowTemplates()
		}
		out.Teams = append(out.Teams, item)
	}
	c.JSON(http.StatusOK, out)
}

func (a *App) handleListTeamMembers(c *gin.Context) {
	org, user, ok := a.loadOrgParam(c)
	if !ok {
		return
	}
	team, found := a.orgTeam(org.ID, c.Param("team"))
	if !found || !a.canSeeTeam(user, org, team) {
		c.JSON(http.StatusNotFound, gin.H{"error": "time não encontrado"})
		return
	}
	var rows []store.OrgTeamMember
	_ = a.Store.DB.Where("team_id = ?", team.ID).Order("id").Find(&rows).Error
	items := make([]orgTeamMemberJSON, 0, len(rows))
	for _, row := range rows {
		var u store.User
		if err := a.Store.DB.First(&u, row.UserID).Error; err != nil {
			continue
		}
		items = append(items, orgTeamMemberJSON{UserID: u.ID, Username: u.Username})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleAddTeamMember(c *gin.Context) {
	org, user, ok := a.loadOrgParam(c)
	if !ok {
		return
	}
	if !a.canManageOrg(user, org.ID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para gerir o time"})
		return
	}
	team, found := a.orgTeam(org.ID, c.Param("team"))
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "time não encontrado"})
		return
	}
	var req struct {
		UserID uint `json:"user_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.UserID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id obrigatório"})
		return
	}
	var member store.User
	if err := a.Store.DB.First(&member, req.UserID).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "usuário não encontrado"})
		return
	}
	a.ensureTeamMember(team.ID, member.ID)
	c.JSON(http.StatusCreated, orgTeamMemberJSON{UserID: member.ID, Username: member.Username})
}

func (a *App) handleRemoveTeamMember(c *gin.Context) {
	org, user, ok := a.loadOrgParam(c)
	if !ok {
		return
	}
	if !a.canManageOrg(user, org.ID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para gerir o time"})
		return
	}
	team, found := a.orgTeam(org.ID, c.Param("team"))
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "time não encontrado"})
		return
	}
	uid, err := strconv.ParseUint(strings.TrimSpace(c.Param("userID")), 10, 64)
	if err != nil || uid == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id inválido"})
		return
	}
	if err := a.Store.DB.Where("team_id = ? AND user_id = ?", team.ID, uint(uid)).
		Delete(&store.OrgTeamMember{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

type orgSummaryJSON struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type createOrgRequest struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type deleteOrgRequest struct {
	Confirm string `json:"confirm"`
}

type orgMemberJSON struct {
	UserID   uint          `json:"user_id"`
	Username string        `json:"username"`
	Role     store.OrgRole `json:"role"`
}

type addOrgMemberRequest struct {
	Username string        `json:"username"`
	UserID   uint          `json:"user_id"`
	Role     store.OrgRole `json:"role"`
}

func (a *App) handleListOrgs(c *gin.Context) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return
	}
	q := a.Store.DB.Model(&store.ForgeOrganization{})
	if !store.HasProduct(user.Role, user.Products, store.ProductForge) && user.Role.Rank() < store.RoleViewer.Rank() {
		var orgIDs []uint
		_ = a.Store.DB.Model(&store.OrgMember{}).Where("user_id = ?", user.ID).Pluck("organization_id", &orgIDs).Error
		if len(orgIDs) == 0 {
			c.JSON(http.StatusOK, gin.H{"items": []orgSummaryJSON{}})
			return
		}
		q = q.Where("id IN ?", orgIDs)
	}
	var rows []store.ForgeOrganization
	if err := q.Order("slug").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]orgSummaryJSON, 0, len(rows))
	for _, org := range rows {
		items = append(items, orgSummaryJSON{Slug: org.Slug, Name: org.Name, Description: org.Description})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleCreateOrg(c *gin.Context) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return
	}
	if !store.HasProduct(user.Role, user.Products, store.ProductForge) && user.Role.Rank() < store.RoleViewer.Rank() {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para criar organização"})
		return
	}
	var req createOrgRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if !store.ValidOrgSlug(slug) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slug inválido (2–20, a-z 0-9 hífen)"})
		return
	}
	if store.ReservedOrgSlug(slug) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "org reservada (rota da home XGIT)"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = slug
	}
	var existing store.ForgeOrganization
	if err := a.Store.DB.Where("slug = ?", slug).First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "organização já existe"})
		return
	}
	org := store.ForgeOrganization{Slug: slug, Name: name, Description: strings.TrimSpace(req.Description)}
	if err := a.Store.DB.Create(&org).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	a.ensureOrgMember(org.ID, user.ID, store.OrgRoleOwner)
	_ = a.Store.LogAudit(callerUsername(c), "org.create", slug)
	c.JSON(http.StatusCreated, orgSummaryJSON{Slug: org.Slug, Name: org.Name, Description: org.Description})
}

func (a *App) handleDeleteOrg(c *gin.Context) {
	org, user, ok := a.loadOrgParam(c)
	if !ok {
		return
	}
	if !a.canManageOrg(user, org.ID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para apagar a organização"})
		return
	}
	if org.Slug == store.DefaultOrgSlug || org.Slug == store.RootkitLabOrgSlug {
		c.JSON(http.StatusForbidden, gin.H{"error": "org seed do forge não pode ser apagada"})
		return
	}
	var req deleteOrgRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	if strings.TrimSpace(req.Confirm) != org.Slug {
		c.JSON(http.StatusBadRequest, gin.H{"error": "confirmação de slug inválida"})
		return
	}
	var n int64
	_ = a.Store.DB.Model(&store.Project{}).Where("organization_id = ?", org.ID).Count(&n).Error
	if n > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "organização ainda tem repositórios"})
		return
	}
	if err := a.Store.DB.Where("organization_id = ?", org.ID).Delete(&store.OrgMember{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	slug := org.Slug
	if err := a.Store.DB.Delete(&org).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "org.delete", slug)
	c.Status(http.StatusNoContent)
}

func (a *App) handleListOrgMembers(c *gin.Context) {
	org, user, ok := a.loadOrgParam(c)
	if !ok {
		return
	}
	if !a.isOrgMember(user, org.ID) && user.Role.Rank() < store.RoleViewer.Rank() && !store.HasProduct(user.Role, user.Products, store.ProductForge) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem acesso à organização"})
		return
	}
	var rows []store.OrgMember
	_ = a.Store.DB.Where("organization_id = ?", org.ID).Order("id").Find(&rows).Error
	items := make([]orgMemberJSON, 0, len(rows))
	for _, row := range rows {
		var u store.User
		if err := a.Store.DB.First(&u, row.UserID).Error; err != nil {
			continue
		}
		items = append(items, orgMemberJSON{UserID: u.ID, Username: u.Username, Role: row.Role})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleAddOrgMember(c *gin.Context) {
	org, user, ok := a.loadOrgParam(c)
	if !ok {
		return
	}
	if !a.canManageOrg(user, org.ID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para gerir membros"})
		return
	}
	var req addOrgMemberRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	role := req.Role
	if role == "" {
		role = store.OrgRoleMember
	}
	if !role.Valid() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "role inválida"})
		return
	}
	var member store.User
	switch {
	case req.UserID != 0:
		if err := a.Store.DB.First(&member, req.UserID).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "usuário não encontrado"})
			return
		}
	case strings.TrimSpace(req.Username) != "":
		if err := a.Store.DB.Where("username = ?", strings.TrimSpace(req.Username)).First(&member).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "usuário não encontrado"})
			return
		}
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "username ou user_id obrigatório"})
		return
	}
	a.ensureOrgMember(org.ID, member.ID, role)
	c.JSON(http.StatusCreated, orgMemberJSON{UserID: member.ID, Username: member.Username, Role: role})
}

func (a *App) handleRemoveOrgMember(c *gin.Context) {
	org, user, ok := a.loadOrgParam(c)
	if !ok {
		return
	}
	if !a.canManageOrg(user, org.ID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para gerir membros"})
		return
	}
	uid, err := strconv.ParseUint(strings.TrimSpace(c.Param("userID")), 10, 64)
	if err != nil || uid == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id inválido"})
		return
	}
	if err := a.Store.DB.Where("organization_id = ? AND user_id = ?", org.ID, uint(uid)).
		Delete(&store.OrgMember{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
