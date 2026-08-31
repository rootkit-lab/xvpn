package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// Achievement catalog version — bump when definitions change.
const achievementCatalogVersion = 1

type achievementDef struct {
	ID          string
	Title       string
	Description string
	Target      int
	Kind        string // count metric key
}

var achievementCatalog = []achievementDef{
	{ID: "first_star", Title: "Primeira estrela", Description: "Marque um repositório com estrela", Target: 1, Kind: "stars"},
	{ID: "first_pin", Title: "Overview fixado", Description: "Fixe um repositório no Overview", Target: 1, Kind: "pins"},
	{ID: "first_issue", Title: "Primeira issue", Description: "Abra uma issue", Target: 1, Kind: "issues_opened"},
	{ID: "issues_closed_5", Title: "Resolvedor", Description: "Feche 5 issues", Target: 5, Kind: "issues_closed"},
	{ID: "first_pr", Title: "Primeiro PR", Description: "Abra um pull request", Target: 1, Kind: "prs_opened"},
	{ID: "pr_merged_1", Title: "Ship it", Description: "Tenha 1 pull request merged", Target: 1, Kind: "prs_merged"},
	{ID: "repos_3", Title: "Construtor", Description: "Crie 3 repositórios", Target: 3, Kind: "repos_created"},
	{ID: "first_fork", Title: "Fork pioneer", Description: "Crie o primeiro fork", Target: 1, Kind: "forks"},
}

type achievementJSON struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Target      int        `json:"target"`
	Progress    int        `json:"progress"`
	Unlocked    bool       `json:"unlocked"`
	UnlockedAt  *time.Time `json:"unlocked_at,omitempty"`
}

type achievementsResponse struct {
	Version  int               `json:"version"`
	Items    []achievementJSON `json:"items"`
	Unlocked int               `json:"unlocked_count"`
}

type achievementMetrics struct {
	Stars        int
	Pins         int
	IssuesOpened int
	IssuesClosed int
	PRsOpened    int
	PRsMerged    int
	ReposCreated int
	Forks        int
}

func (a *App) loadAchievementMetrics(userID uint) achievementMetrics {
	var m achievementMetrics
	var n int64
	_ = a.Store.DB.Model(&store.ProjectStar{}).Where("user_id = ?", userID).Count(&n).Error
	m.Stars = int(n)
	_ = a.Store.DB.Model(&store.ProjectPin{}).Where("user_id = ?", userID).Count(&n).Error
	m.Pins = int(n)
	_ = a.Store.DB.Model(&store.Issue{}).Where("author_id = ?", userID).Count(&n).Error
	m.IssuesOpened = int(n)
	_ = a.Store.DB.Model(&store.Issue{}).Where("closed_by_id = ? AND status = ?", userID, store.IssueClosed).Count(&n).Error
	m.IssuesClosed = int(n)
	_ = a.Store.DB.Model(&store.MergeRequest{}).Where("author_id = ?", userID).Count(&n).Error
	m.PRsOpened = int(n)
	_ = a.Store.DB.Model(&store.MergeRequest{}).Where("author_id = ? AND status = ?", userID, store.MRMerged).Count(&n).Error
	m.PRsMerged = int(n)
	_ = a.Store.DB.Model(&store.ProjectMember{}).
		Where("user_id = ? AND role = ?", userID, store.ProjectRoleOwner).Count(&n).Error
	m.ReposCreated = int(n)
	_ = a.Store.DB.Model(&store.Project{}).
		Joins("JOIN project_members ON project_members.project_id = projects.id").
		Where("project_members.user_id = ? AND project_members.role = ? AND projects.parent_id IS NOT NULL", userID, store.ProjectRoleOwner).
		Count(&n).Error
	m.Forks = int(n)
	return m
}

func metricFor(m achievementMetrics, kind string) int {
	switch kind {
	case "stars":
		return m.Stars
	case "pins":
		return m.Pins
	case "issues_opened":
		return m.IssuesOpened
	case "issues_closed":
		return m.IssuesClosed
	case "prs_opened":
		return m.PRsOpened
	case "prs_merged":
		return m.PRsMerged
	case "repos_created":
		return m.ReposCreated
	case "forks":
		return m.Forks
	default:
		return 0
	}
}

func (a *App) syncAchievements(userID uint) []achievementJSON {
	metrics := a.loadAchievementMetrics(userID)
	items := make([]achievementJSON, 0, len(achievementCatalog))
	for _, def := range achievementCatalog {
		progress := metricFor(metrics, def.Kind)
		if progress > def.Target {
			progress = def.Target
		}
		var row store.UserAchievement
		err := a.Store.DB.Where("user_id = ? AND achievement_id = ?", userID, def.ID).First(&row).Error
		now := time.Now().UTC()
		if err != nil {
			row = store.UserAchievement{UserID: userID, AchievementID: def.ID, Progress: progress}
			if progress >= def.Target {
				row.UnlockedAt = &now
			}
			_ = a.Store.DB.Create(&row).Error
		} else {
			updates := map[string]any{"progress": progress}
			if progress >= def.Target && row.UnlockedAt == nil {
				updates["unlocked_at"] = now
				row.UnlockedAt = &now
			}
			_ = a.Store.DB.Model(&row).Updates(updates).Error
			row.Progress = progress
		}
		items = append(items, achievementJSON{
			ID:          def.ID,
			Title:       def.Title,
			Description: def.Description,
			Target:      def.Target,
			Progress:    progress,
			Unlocked:    row.UnlockedAt != nil,
			UnlockedAt:  row.UnlockedAt,
		})
	}
	return items
}

func (a *App) achievementsPayload(userID uint) achievementsResponse {
	items := a.syncAchievements(userID)
	unlocked := 0
	for _, it := range items {
		if it.Unlocked {
			unlocked++
		}
	}
	return achievementsResponse{Version: achievementCatalogVersion, Items: items, Unlocked: unlocked}
}

func (a *App) handleXgitAchievements(c *gin.Context) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return
	}
	c.JSON(http.StatusOK, a.achievementsPayload(user.ID))
}
