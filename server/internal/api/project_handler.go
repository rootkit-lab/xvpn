package api

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/pkgexamples"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

type createProjectRequest struct {
	Org           string              `json:"org"`
	Slug          string              `json:"slug"`
	Name          string              `json:"name"`
	Description   string              `json:"description"`
	FilesEnabled  bool                `json:"files_enabled"`
	Visibility    store.AppVisibility `json:"visibility"`
	Network       store.AppNetwork    `json:"network"`
	Runners       []string            `json:"runners"`
	Team          string              `json:"team"`
	DefaultBranch string              `json:"default_branch"`
}

type updateProjectRequest struct {
	Slug           *string              `json:"slug"`
	Name           *string              `json:"name"`
	Description    *string              `json:"description"`
	FilesEnabled   *bool                `json:"files_enabled"`
	Visibility     *store.AppVisibility `json:"visibility"`
	Network        *store.AppNetwork    `json:"network"`
	Runners        *[]string            `json:"runners"`
	DefaultBranch  *string              `json:"default_branch"`
	Archived       *bool                `json:"archived"`
	ActionsForkPRs *bool                `json:"actions_fork_prs"`
	ActPlatforms   *[]string            `json:"act_platforms"`
}

type deleteProjectRequest struct {
	Confirm string `json:"confirm"`
}

type transferProjectRequest struct {
	Org string `json:"org"`
}

type projectMemberIn struct {
	UserID uint              `json:"user_id"`
	Role   store.ProjectRole `json:"role"`
}

type setProjectMembersRequest struct {
	Members []projectMemberIn `json:"members"`
}

type projectMemberResponse struct {
	UserID   uint              `json:"user_id"`
	Username string            `json:"username"`
	Role     store.ProjectRole `json:"role"`
}

type projectResponse struct {
	Org              string                  `json:"org"`
	Slug             string                  `json:"slug"`
	FullName         string                  `json:"full_name"`
	Name             string                  `json:"name"`
	Description      string                  `json:"description"`
	AppID            *uint                   `json:"app_id,omitempty"`
	SocialGroupID    uint                    `json:"social_group_id"`
	FilesEnabled     bool                    `json:"files_enabled"`
	Visibility       store.AppVisibility     `json:"visibility"`
	Network          store.AppNetwork        `json:"network"`
	Runners          []string                `json:"runners"`
	MemberCount      int                     `json:"member_count"`
	Members          []projectMemberResponse `json:"members,omitempty"`
	CreatedAt        time.Time               `json:"created_at"`
	UpdatedAt        time.Time               `json:"updated_at"`
	Language         string                  `json:"language,omitempty"`
	LastCommitAt     *time.Time              `json:"last_commit_at,omitempty"`
	Starred          bool                    `json:"starred"`
	StarCount        int64                   `json:"star_count"`
	Pinned           bool                    `json:"pinned"`
	ForkCount        int64                   `json:"fork_count"`
	Parent           string                  `json:"parent,omitempty"`
	IsFork           bool                    `json:"is_fork"`
	OpenIssues       int64                   `json:"open_issues"`
	OpenPullRequests int64                   `json:"open_pull_requests"`
	Spark            []int                   `json:"spark,omitempty"`
	Team             string                  `json:"team,omitempty"`
	DefaultBranch    string                  `json:"default_branch,omitempty"`
	ArchivedAt       *time.Time              `json:"archived_at,omitempty"`
	ActionsForkPRs   bool                    `json:"actions_fork_prs"`
	ActPlatforms     []string                `json:"act_platforms,omitempty"`
	HTMLURL          string                  `json:"html_url,omitempty"`
	APIURL           string                  `json:"api_url,omitempty"`
	CloneURL         string                  `json:"clone_url,omitempty"`
	GitRemote        string                  `json:"git_remote,omitempty"`
}

func (a *App) canSeeProject(user store.User, proj store.Project) bool {
	if user.Role.Rank() >= store.RoleViewer.Rank() {
		return true
	}
	var n int64
	_ = a.Store.DB.Model(&store.ProjectMember{}).
		Where("project_id = ? AND user_id = ?", proj.ID, user.ID).Count(&n).Error
	if n > 0 {
		return true
	}
	if proj.Visibility == store.AppVisibilityRestricted {
		return false
	}
	if a.isOrgMember(user, proj.OrganizationID) {
		return true
	}
	return a.canSeeViaTeam(user, proj)
}

func (a *App) canCreateInOrg(user store.User, orgID uint) bool {
	if store.HasProduct(user.Role, user.Products, store.ProductForge) {
		return true
	}
	return a.isOrgMember(user, orgID)
}

func (a *App) projectMemberRole(user store.User, proj store.Project) (store.ProjectRole, bool) {
	var m store.ProjectMember
	if err := a.Store.DB.Where("project_id = ? AND user_id = ?", proj.ID, user.ID).First(&m).Error; err != nil {
		return "", false
	}
	return m.Role, true
}

// canAccessProjectFiles: forge write (admin/super_admin) ou membro.
// Mutação (mkdir/upload/rm) exige developer+; guest/reporter só leem.
func (a *App) canAccessProjectFiles(user store.User, proj store.Project, write bool) bool {
	if store.HasProduct(user.Role, user.Products, store.ProductForge) {
		return true
	}
	role, ok := a.projectMemberRole(user, proj)
	if !ok {
		return false
	}
	if write {
		return role.Rank() >= store.ProjectRoleDeveloper.Rank()
	}
	return true
}

func (a *App) loadProjectBySlug(c *gin.Context) (store.Project, store.User, bool) {
	orgSlug, slug, ok := parseRepoParams(c)
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return store.Project{}, user, false
	}
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "projeto não encontrado"})
		return store.Project{}, user, false
	}
	proj, found := a.findProject(orgSlug, slug)
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "projeto não encontrado"})
		return store.Project{}, user, false
	}
	if !a.canSeeProject(user, proj) {
		c.JSON(http.StatusNotFound, gin.H{"error": "projeto não encontrado"})
		return store.Project{}, user, false
	}
	return proj, user, true
}

func (a *App) projectResponse(proj store.Project, withMembers bool) projectResponse {
	runners := proj.Runners
	if runners == nil {
		runners = []string{}
	}
	var count int64
	_ = a.Store.DB.Model(&store.ProjectMember{}).Where("project_id = ?", proj.ID).Count(&count).Error
	org := a.projectOrgSlug(proj)
	out := projectResponse{
		Org:            org,
		Slug:           proj.Slug,
		FullName:       forge.RepoName(org, proj.Slug),
		Name:           proj.Name,
		Description:    proj.Description,
		AppID:          proj.AppID,
		SocialGroupID:  proj.SocialGroupID,
		FilesEnabled:   proj.FilesEnabled,
		Visibility:     proj.Visibility,
		Network:        proj.Network,
		Runners:        runners,
		MemberCount:    int(count),
		CreatedAt:      proj.CreatedAt,
		UpdatedAt:      proj.UpdatedAt,
		Team:           a.teamSlug(proj.TeamID),
		DefaultBranch:  a.ghDefaultBranch(proj),
		ArchivedAt:     proj.ArchivedAt,
		ActionsForkPRs: proj.ActionsForkPRs,
		ActPlatforms:   proj.ActPlatforms,
		IsFork:         proj.ParentID != nil,
		HTMLURL:        a.ghHTMLURL(proj, ""),
		APIURL:         gitCloneHost + "/api/projects/" + forge.RepoName(org, proj.Slug),
		CloneURL:       a.projectCloneURL(proj),
		GitRemote:      "git@xgit.corp.ihuull.com:" + forge.RepoName(org, proj.Slug) + ".git",
	}
	var forks int64
	_ = a.Store.DB.Model(&store.Project{}).Where("parent_id = ?", proj.ID).Count(&forks).Error
	out.ForkCount = forks
	if proj.ParentID != nil {
		var parent store.Project
		if err := a.Store.DB.First(&parent, *proj.ParentID).Error; err == nil {
			out.Parent = a.projectRepo(parent)
		}
	}
	if !withMembers {
		return out
	}
	var rows []store.ProjectMember
	_ = a.Store.DB.Where("project_id = ?", proj.ID).Order("id").Find(&rows).Error
	out.Members = make([]projectMemberResponse, 0, len(rows))
	for _, m := range rows {
		var u store.User
		if err := a.Store.DB.First(&u, m.UserID).Error; err != nil {
			continue
		}
		out.Members = append(out.Members, projectMemberResponse{
			UserID: u.ID, Username: u.Username, Role: m.Role,
		})
	}
	return out
}

func (a *App) applyMemberProjectScope(q *gorm.DB, user store.User) (*gorm.DB, bool) {
	var ids []uint
	_ = a.Store.DB.Model(&store.ProjectMember{}).Where("user_id = ?", user.ID).Pluck("project_id", &ids).Error
	var orgIDs []uint
	_ = a.Store.DB.Model(&store.OrgMember{}).Where("user_id = ?", user.ID).Pluck("organization_id", &orgIDs).Error
	teamIDs := a.readableTeamIDs(user.ID)
	switch {
	case len(ids) == 0 && len(orgIDs) == 0 && len(teamIDs) == 0:
		return q, true
	case len(orgIDs) == 0 && len(teamIDs) == 0:
		return q.Where("id IN ?", ids), false
	case len(ids) == 0 && len(teamIDs) == 0:
		return q.Where("organization_id IN ? AND visibility <> ?", orgIDs, store.AppVisibilityRestricted), false
	case len(ids) == 0 && len(orgIDs) == 0:
		return q.Where("team_id IN ? AND visibility <> ?", teamIDs, store.AppVisibilityRestricted), false
	case len(teamIDs) == 0:
		return q.Where("id IN ? OR (organization_id IN ? AND visibility <> ?)", ids, orgIDs, store.AppVisibilityRestricted), false
	case len(orgIDs) == 0:
		return q.Where("id IN ? OR (team_id IN ? AND visibility <> ?)", ids, teamIDs, store.AppVisibilityRestricted), false
	case len(ids) == 0:
		return q.Where("(organization_id IN ? OR team_id IN ?) AND visibility <> ?", orgIDs, teamIDs, store.AppVisibilityRestricted), false
	default:
		return q.Where("id IN ? OR ((organization_id IN ? OR team_id IN ?) AND visibility <> ?)", ids, orgIDs, teamIDs, store.AppVisibilityRestricted), false
	}
}

func (a *App) handleListProjects(c *gin.Context) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return
	}
	q := a.Store.DB.Model(&store.Project{}).Where("archived_at IS NULL")
	scope := strings.TrimSpace(c.Query("scope"))
	wantAll := scope == "all" || (scope == "" && user.Role.Rank() >= store.RoleViewer.Rank())
	if scope == "all" && user.Role.Rank() < store.RoleViewer.Rank() {
		c.JSON(http.StatusForbidden, gin.H{"error": "lista completa só no xadmin"})
		return
	}
	if scope == "mine" || !wantAll {
		scoped, empty := a.applyMemberProjectScope(q, user)
		if empty {
			c.JSON(http.StatusOK, gin.H{"items": []projectResponse{}})
			return
		}
		q = scoped
	}
	if orgSlug := forge.NormalizeSlug(c.Query("org")); store.ValidOrgSlug(orgSlug) {
		if org, ok := a.loadOrganization(orgSlug); ok {
			q = q.Where("organization_id = ?", org.ID)
			if team := strings.TrimSpace(c.Query("team")); team == "root" {
				q = q.Where("team_id IS NULL OR team_id = 0")
			} else if team != "" {
				if t, ok := a.orgTeam(org.ID, team); ok {
					q = q.Where("team_id = ?", t.ID)
				}
			}
		}
	}
	var rows []store.Project
	if err := q.Order("slug").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	cards := c.Query("cards") == "1"
	items := a.decorateProjectCards(user, rows, cards)
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleCreateProject(c *gin.Context) {
	var req createProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	orgSlug := strings.ToLower(strings.TrimSpace(req.Org))
	if orgSlug == "" || !store.ValidOrgSlug(orgSlug) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "org obrigatória (2–20, a-z 0-9 hífen)"})
		return
	}
	if store.ReservedOrgSlug(orgSlug) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "org reservada (rota da home XGIT)"})
		return
	}
	org, ok := a.loadOrganization(orgSlug)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "organização não encontrada"})
		return
	}
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	if !store.ValidProjectSlug(slug) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slug inválido (2–20, a-z 0-9 hífen)"})
		return
	}
	if store.ReservedProjectSlug(slug) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slug reservado (rota da home XGIT)"})
		return
	}
	if pkgexamples.IsExampleSlug(slug) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "slug reservado para exemplos do XGIT"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = slug
	}
	defaults := a.loadForgeSettings()
	vis := req.Visibility
	if vis == "" {
		vis = defaults.DefaultVisibility
	}
	if vis == "" {
		vis = store.AppVisibilityGlobal
	}
	if !vis.Valid() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "visibility inválida"})
		return
	}
	net := req.Network
	if net == "" {
		net = defaults.DefaultNetwork
	}
	if net == "" {
		net = store.AppNetworkVPN
	}
	if !net.Valid() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "network inválida"})
		return
	}
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return
	}
	if !a.canCreateInOrg(user, org.ID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "não é membro desta organização"})
		return
	}
	var existing store.Project
	if err := a.Store.DB.Where("organization_id = ? AND slug = ?", org.ID, slug).First(&existing).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "já existe um projeto com este slug nesta org"})
		return
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	var teamID *uint
	if t := strings.TrimSpace(req.Team); t != "" {
		if team, ok := a.orgTeam(org.ID, t); ok {
			teamID = &team.ID
		}
	}
	proj, err := a.createProject(user.ID, org, slug, name, strings.TrimSpace(req.Description), vis, net, req.Runners, req.FilesEnabled, teamID, req.DefaultBranch)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.create", slug)
	c.JSON(http.StatusCreated, a.projectResponse(proj, true))
}

func (a *App) handleGetProject(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	out := a.decorateProjectCardWithCounts(user, proj, false)
	full := a.projectResponse(proj, true)
	out.Members = full.Members
	out.MemberCount = full.MemberCount
	c.JSON(http.StatusOK, out)
}

func (a *App) handleUpdateProject(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	var req updateProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	if !a.canMaintainerWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para editar o projeto"})
		return
	}
	if req.Slug != nil {
		newSlug := forge.NormalizeSlug(*req.Slug)
		if !store.ValidProjectSlug(newSlug) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "slug inválido (2–20, a-z 0-9 hífen)"})
			return
		}
		if store.ReservedProjectSlug(newSlug) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "slug reservado (rota da home XGIT)"})
			return
		}
		if pkgexamples.IsExampleSlug(newSlug) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "slug reservado para exemplos do XGIT"})
			return
		}
		if newSlug != proj.Slug {
			var clash store.Project
			if err := a.Store.DB.Where("organization_id = ? AND slug = ?", proj.OrganizationID, newSlug).First(&clash).Error; err == nil {
				c.JSON(http.StatusConflict, gin.H{"error": "já existe um projeto com este slug nesta org"})
				return
			} else if !errors.Is(err, gorm.ErrRecordNotFound) {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
				return
			}
			fromRepo := a.projectRepo(proj)
			oldSlug := proj.Slug
			proj.Slug = newSlug
			toRepo := a.projectRepo(proj)
			if root := a.gitDir(); root != "" && fromRepo != "" && toRepo != "" {
				if err := forge.MoveBare(root, fromRepo, toRepo); err != nil {
					proj.Slug = oldSlug
					if errors.Is(err, os.ErrExist) {
						c.JSON(http.StatusConflict, gin.H{"error": "bare já existe no destino"})
						return
					}
					c.JSON(http.StatusBadGateway, gin.H{"error": "não foi possível renomear o repositório git"})
					return
				}
			}
			a.moveProjectFilesDir(fromRepo, toRepo)
		}
	}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "name inválido"})
			return
		}
		proj.Name = name
	}
	if req.Description != nil {
		proj.Description = strings.TrimSpace(*req.Description)
	}
	if req.Visibility != nil {
		if !req.Visibility.Valid() {
			c.JSON(http.StatusBadRequest, gin.H{"error": "visibility inválida"})
			return
		}
		proj.Visibility = *req.Visibility
	}
	if req.Network != nil {
		if !req.Network.Valid() {
			c.JSON(http.StatusBadRequest, gin.H{"error": "network inválida"})
			return
		}
		proj.Network = *req.Network
	}
	if req.Runners != nil {
		proj.Runners = *req.Runners
	}
	enableFiles := req.FilesEnabled != nil && *req.FilesEnabled && !proj.FilesEnabled
	if req.FilesEnabled != nil {
		proj.FilesEnabled = *req.FilesEnabled
	}
	if req.DefaultBranch != nil {
		if err := a.setProjectDefaultBranch(&proj, *req.DefaultBranch); err != nil {
			switch {
			case errors.Is(err, forge.ErrInvalidBranch):
				c.JSON(http.StatusBadRequest, gin.H{"error": "default_branch inválida"})
			case errors.Is(err, forge.ErrBranchMissing):
				c.JSON(http.StatusBadRequest, gin.H{"error": "branch inexistente"})
			default:
				c.JSON(http.StatusBadGateway, gin.H{"error": "não foi possível alterar default_branch"})
			}
			return
		}
	}
	if req.Archived != nil {
		if *req.Archived {
			if proj.ArchivedAt == nil {
				now := time.Now().UTC()
				proj.ArchivedAt = &now
			}
		} else {
			proj.ArchivedAt = nil
		}
	}
	if req.ActionsForkPRs != nil {
		proj.ActionsForkPRs = *req.ActionsForkPRs
	}
	if req.ActPlatforms != nil {
		normalized, err := store.NormalizeActPlatforms(*req.ActPlatforms)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "act_platforms inválido; use label=image por linha"})
			return
		}
		proj.ActPlatforms = normalized
	}
	if err := a.Store.DB.Save(&proj).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if enableFiles {
		_ = a.ensureProjectFilesDir(a.projectRepo(proj))
	}
	oldSlugParam := c.Param("slug")
	action := "project.update"
	if req.Slug != nil && forge.NormalizeSlug(*req.Slug) != oldSlugParam {
		action = "project.rename"
	}
	if req.Archived != nil {
		if *req.Archived {
			action = "project.archive"
		} else {
			action = "project.unarchive"
		}
	}
	_ = a.Store.LogAudit(callerUsername(c), action, a.projectRepo(proj))
	c.JSON(http.StatusOK, a.projectResponse(proj, true))
}

func (a *App) handleDeleteProject(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	if !a.canMaintainerWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para apagar o projeto"})
		return
	}
	var req deleteProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	if strings.TrimSpace(req.Confirm) != proj.Slug {
		c.JSON(http.StatusBadRequest, gin.H{"error": "confirmação de slug inválida"})
		return
	}
	repo := a.projectRepo(proj)
	var hookIDs []uint
	_ = a.Store.DB.Model(&store.ProjectWebhook{}).Where("project_id = ?", proj.ID).Pluck("id", &hookIDs).Error

	err := a.Store.DB.Transaction(func(tx *gorm.DB) error {
		if len(hookIDs) > 0 {
			if err := tx.Where("webhook_id IN ?", hookIDs).Delete(&store.WebhookDelivery{}).Error; err != nil {
				return err
			}
		}
		for _, model := range []any{
			&store.ProjectWebhook{},
			&store.ProjectEnv{},
			&store.ProjectEnvironment{},
			&store.ProjectDeployKey{},
			&store.ProjectMember{},
			&store.ProjectStar{},
			&store.ProtectedBranch{},
		} {
			if err := tx.Where("project_id = ?", proj.ID).Delete(model).Error; err != nil {
				return err
			}
		}
		return tx.Delete(&proj).Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if root := a.gitDir(); root != "" && repo != "" {
		_ = forge.RemoveBare(root, repo)
	}
	a.removeProjectFilesDir(repo)
	_ = a.applyForgeAuthorizedKeys(c.Request.Context())
	_ = a.Store.LogAudit(callerUsername(c), "project.delete", repo)
	c.Status(http.StatusNoContent)
}

func (a *App) handleTransferProject(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	var req transferProjectRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	destSlug := forge.NormalizeSlug(req.Org)
	if !store.ValidOrgSlug(destSlug) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "org inválida"})
		return
	}
	dest, ok := a.loadOrganization(destSlug)
	if !ok {
		c.JSON(http.StatusBadRequest, gin.H{"error": "organização não encontrada"})
		return
	}
	if dest.ID == proj.OrganizationID {
		c.JSON(http.StatusBadRequest, gin.H{"error": "destino igual à origem"})
		return
	}
	if !a.canMaintainerWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão na origem"})
		return
	}
	if !a.canManageOrg(user, dest.ID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão no destino"})
		return
	}
	var clash store.Project
	if err := a.Store.DB.Where("organization_id = ? AND slug = ?", dest.ID, proj.Slug).First(&clash).Error; err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "já existe um projeto com este slug na org destino"})
		return
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}

	fromRepo := a.projectRepo(proj)
	srcOrgID := proj.OrganizationID
	proj.OrganizationID = dest.ID
	proj.Organization = dest
	if proj.TeamID != nil {
		var team store.OrgTeam
		if err := a.Store.DB.First(&team, *proj.TeamID).Error; err != nil || team.OrganizationID != dest.ID {
			proj.TeamID = nil
		}
	}
	toRepo := a.projectRepo(proj)

	if root := a.gitDir(); root != "" && fromRepo != "" && toRepo != "" {
		if err := forge.MoveBare(root, fromRepo, toRepo); err != nil {
			if errors.Is(err, os.ErrExist) {
				c.JSON(http.StatusConflict, gin.H{"error": "bare já existe no destino"})
				return
			}
			c.JSON(http.StatusBadGateway, gin.H{"error": "não foi possível mover o repositório git"})
			return
		}
	}
	a.moveProjectFilesDir(fromRepo, toRepo)

	if err := a.Store.DB.Save(&proj).Error; err != nil {
		if root := a.gitDir(); root != "" && fromRepo != toRepo {
			_ = forge.MoveBare(root, toRepo, fromRepo)
		}
		a.moveProjectFilesDir(toRepo, fromRepo)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	a.ensureOrgMember(dest.ID, user.ID, store.OrgRoleMember)
	_ = a.Store.LogAudit(callerUsername(c), "project.transfer",
		fromRepo+" → "+toRepo+" (from_org="+strconv.FormatUint(uint64(srcOrgID), 10)+")")
	c.JSON(http.StatusOK, a.projectResponse(proj, true))
}

func (a *App) handleSetProjectMembers(c *gin.Context) {
	proj, _, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	var req setProjectMembersRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	owners := 0
	seen := map[uint]struct{}{}
	for _, m := range req.Members {
		if m.UserID == 0 || !m.Role.Valid() {
			c.JSON(http.StatusBadRequest, gin.H{"error": "membro inválido"})
			return
		}
		if _, dup := seen[m.UserID]; dup {
			c.JSON(http.StatusBadRequest, gin.H{"error": "membro duplicado"})
			return
		}
		seen[m.UserID] = struct{}{}
		var u store.User
		if err := a.Store.DB.First(&u, m.UserID).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "usuário não encontrado"})
			return
		}
		if m.Role == store.ProjectRoleOwner {
			owners++
		}
	}
	if owners < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "o projeto precisa de pelo menos um owner"})
		return
	}
	if err := a.Store.DB.Where("project_id = ?", proj.ID).Delete(&store.ProjectMember{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	for _, m := range req.Members {
		row := store.ProjectMember{ProjectID: proj.ID, UserID: m.UserID, Role: m.Role}
		if err := a.Store.DB.Create(&row).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
			return
		}
	}
	if err := a.syncProjectGroupMembers(proj); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.members", proj.Slug)
	c.JSON(http.StatusOK, a.projectResponse(proj, true))
}

func (a *App) createProject(ownerID uint, org store.ForgeOrganization, slug, name, desc string, vis store.AppVisibility, net store.AppNetwork, runners []string, files bool, teamID *uint, defaultBranch string) (store.Project, error) {
	g := store.SocialGroup{
		Name:        name,
		Description: "Projeto " + slug,
		OwnerUserID: ownerID,
	}
	if err := a.Store.DB.Create(&g).Error; err != nil {
		return store.Project{}, err
	}
	_ = a.Store.DB.Where("group_id = ? AND user_id = ?", g.ID, ownerID).
		FirstOrCreate(&store.SocialGroupMember{GroupID: g.ID, UserID: ownerID}).Error

	var appID *uint
	var app store.App
	if err := a.Store.DB.Where("slug = ?", slug).First(&app).Error; err == nil {
		appID = &app.ID
	}

	if runners == nil {
		runners = []string{}
	}
	def := strings.TrimSpace(defaultBranch)
	if def == "" {
		def = "main"
	}
	if !forge.ValidBranchName(def) {
		def = "main"
	}
	proj := store.Project{
		OrganizationID: org.ID,
		TeamID:         teamID,
		Slug:           slug,
		Name:           name,
		Description:    desc,
		AppID:          appID,
		SocialGroupID:  g.ID,
		FilesEnabled:   files,
		Visibility:     vis,
		Network:        net,
		Runners:        runners,
		DefaultBranch:  def,
	}
	proj.Organization = org
	if err := a.Store.DB.Create(&proj).Error; err != nil {
		return store.Project{}, err
	}
	if err := a.Store.DB.Create(&store.ProjectMember{
		ProjectID: proj.ID, UserID: ownerID, Role: store.ProjectRoleOwner,
	}).Error; err != nil {
		return store.Project{}, err
	}
	a.ensureOrgMember(org.ID, ownerID, store.OrgRoleMember)
	if files {
		_ = a.ensureProjectFilesDir(a.projectRepo(proj))
	}
	a.ensureDefaultProtectedFor(proj.ID, def)
	_ = a.ensureGitRepo(proj)
	if root := a.gitDir(); root != "" {
		_ = forge.SetDefaultBranch(root, a.projectRepo(proj), def)
	}
	return proj, nil
}

// ensureProjectForApp cria o projeto do slug se ainda não existir. Sem
// admin no banco (sync de CI em teste vazio) é no-op — o próximo sync
// com owner, ou um POST no xadmin, completa.
func (a *App) ensureProjectForApp(app store.App) error {
	slug := strings.TrimSpace(app.Slug)
	if !store.ValidProjectSlug(slug) {
		return nil
	}
	org, ok := a.defaultOrganization()
	if !ok {
		return nil
	}
	var existing store.Project
	err := a.Store.DB.Where("organization_id = ? AND slug = ?", org.ID, slug).First(&existing).Error
	if err == nil {
		if existing.AppID == nil {
			existing.AppID = &app.ID
			return a.Store.DB.Save(&existing).Error
		}
		return nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	owner, ok := a.firstProjectOwner()
	if !ok {
		return nil
	}
	name := strings.TrimSpace(app.Name)
	if name == "" {
		name = slug
	}
	_, err = a.createProject(owner.ID, org, slug, name, strings.TrimSpace(app.Description), app.Visibility, app.Network, nil, false, nil, "main")
	return err
}

func (a *App) firstProjectOwner() (store.User, bool) {
	var u store.User
	if err := a.Store.DB.Where("role = ?", store.RoleSuperAdmin).Order("id").First(&u).Error; err == nil {
		return u, true
	}
	if err := a.Store.DB.Where("role = ?", store.RoleAdmin).Order("id").First(&u).Error; err == nil {
		return u, true
	}
	return store.User{}, false
}

func (a *App) syncProjectGroupMembers(proj store.Project) error {
	var members []store.ProjectMember
	if err := a.Store.DB.Where("project_id = ?", proj.ID).Find(&members).Error; err != nil {
		return err
	}
	want := map[uint]struct{}{}
	for _, m := range members {
		want[m.UserID] = struct{}{}
		row := store.SocialGroupMember{GroupID: proj.SocialGroupID, UserID: m.UserID}
		if err := a.Store.DB.Where("group_id = ? AND user_id = ?", proj.SocialGroupID, m.UserID).
			FirstOrCreate(&row).Error; err != nil {
			return err
		}
	}
	var group store.SocialGroup
	if err := a.Store.DB.First(&group, proj.SocialGroupID).Error; err == nil {
		want[group.OwnerUserID] = struct{}{}
	}
	var current []store.SocialGroupMember
	if err := a.Store.DB.Where("group_id = ?", proj.SocialGroupID).Find(&current).Error; err != nil {
		return err
	}
	for _, m := range current {
		if _, ok := want[m.UserID]; ok {
			continue
		}
		if err := a.Store.DB.Delete(&m).Error; err != nil {
			return err
		}
	}
	return nil
}

func (a *App) ensureProjectFilesDir(repo string) error {
	org, slug, err := forge.SplitRepo(repo)
	if err != nil {
		return err
	}
	roots := a.driverRoots()
	if roots.ProjectsDir == "" {
		return nil
	}
	return os.MkdirAll(filepath.Join(roots.ProjectsDir, org, slug), 0o750)
}

func (a *App) removeProjectFilesDir(repo string) {
	org, slug, err := forge.SplitRepo(repo)
	if err != nil {
		return
	}
	roots := a.driverRoots()
	if roots.ProjectsDir == "" {
		return
	}
	_ = os.RemoveAll(filepath.Join(roots.ProjectsDir, org, slug))
}

func (a *App) moveProjectFilesDir(fromRepo, toRepo string) {
	if fromRepo == "" || toRepo == "" || fromRepo == toRepo {
		return
	}
	fromOrg, fromSlug, err := forge.SplitRepo(fromRepo)
	if err != nil {
		return
	}
	toOrg, toSlug, err := forge.SplitRepo(toRepo)
	if err != nil {
		return
	}
	roots := a.driverRoots()
	if roots.ProjectsDir == "" {
		return
	}
	from := filepath.Join(roots.ProjectsDir, fromOrg, fromSlug)
	to := filepath.Join(roots.ProjectsDir, toOrg, toSlug)
	if _, err := os.Stat(from); err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(to), 0o750)
	_ = os.Rename(from, to)
}
