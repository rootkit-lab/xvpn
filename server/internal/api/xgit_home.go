package api

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

type xgitOverviewResponse struct {
	Profile           socialProfileResponse `json:"profile"`
	RepoCount         int                   `json:"repo_count"`
	StarCount         int64                 `json:"star_count"`
	Popular           []projectResponse     `json:"popular"`
	Contributions     xgitContributions     `json:"contributions"`
	Activity          []xgitActivityItem    `json:"activity"`
	ActivityMonth     string                `json:"activity_month"`
	ActivityHasMore   bool                  `json:"activity_has_more"`
	ActivityPrevMonth string                `json:"activity_prev_month,omitempty"`
	Achievements      achievementsResponse  `json:"achievements"`
}

type xgitActivityResponse struct {
	Month     string             `json:"month"`
	Items     []xgitActivityItem `json:"items"`
	HasMore   bool               `json:"has_more"`
	PrevMonth string             `json:"prev_month,omitempty"`
}

type xgitContributions struct {
	Total int            `json:"total"`
	Days  []xgitDayCount `json:"days"`
}

type xgitDayCount struct {
	Date  string `json:"date"`
	Count int    `json:"count"`
}

type xgitActivityItem struct {
	Kind        string    `json:"kind"`
	Month       string    `json:"month,omitempty"`
	Count       int       `json:"count,omitempty"`
	RepoCount   int       `json:"repo_count,omitempty"`
	Repos       []string  `json:"repos,omitempty"`
	Slug        string    `json:"slug,omitempty"`
	Number      uint      `json:"number,omitempty"`
	Title       string    `json:"title,omitempty"`
	Description string    `json:"description,omitempty"`
	Status      string    `json:"status,omitempty"`
	Comments    int64     `json:"comments,omitempty"`
	ThreadID    uint      `json:"thread_id,omitempty"`
	Language    string    `json:"language,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

func (a *App) visibleProjects(user store.User) []store.Project {
	q := a.Store.DB.Where("archived_at IS NULL")
	if user.Role.Rank() < store.RoleViewer.Rank() {
		scoped, empty := a.applyMemberProjectScope(q, user)
		if empty {
			return nil
		}
		q = scoped
	}
	var rows []store.Project
	_ = q.Order("updated_at desc").Find(&rows).Error
	return rows
}

func (a *App) decorateProjectCard(user store.User, proj store.Project, cards bool) projectResponse {
	out := a.projectResponse(proj, false)
	var stars int64
	_ = a.Store.DB.Model(&store.ProjectStar{}).Where("project_id = ?", proj.ID).Count(&stars).Error
	out.StarCount = stars
	var mine int64
	_ = a.Store.DB.Model(&store.ProjectStar{}).Where("project_id = ? AND user_id = ?", proj.ID, user.ID).Count(&mine).Error
	out.Starred = mine > 0
	var pinned int64
	_ = a.Store.DB.Model(&store.ProjectPin{}).Where("project_id = ? AND user_id = ?", proj.ID, user.ID).Count(&pinned).Error
	out.Pinned = pinned > 0
	if !cards {
		return out
	}
	root := a.gitDir()
	out.Language = forge.PrimaryLanguage(root, a.projectRepo(proj))
	if last := forge.LastCommit(root, a.projectRepo(proj)); last != nil {
		out.LastCommitAt = forge.ParseCommitTime(last.Date)
	}
	out.Spark = forge.WeeklyCounts(root, a.projectRepo(proj), 12)
	return out
}

type projectCountRow struct {
	ProjectID uint  `gorm:"column:project_id"`
	N         int64 `gorm:"column:n"`
}

// countOpenTrackersByProject returns open issue and open MR counts per project_id (batch, no N+1).
func (a *App) countOpenTrackersByProject(ids []uint) (issues, mrs map[uint]int64) {
	issues = map[uint]int64{}
	mrs = map[uint]int64{}
	if len(ids) == 0 {
		return issues, mrs
	}
	var issueRows []projectCountRow
	_ = a.Store.DB.Model(&store.Issue{}).Select("project_id, count(*) as n").
		Where("project_id IN ? AND status = ?", ids, store.IssueOpen).
		Group("project_id").Scan(&issueRows).Error
	for _, r := range issueRows {
		issues[r.ProjectID] = r.N
	}
	var mrRows []projectCountRow
	_ = a.Store.DB.Model(&store.MergeRequest{}).Select("project_id, count(*) as n").
		Where("project_id IN ? AND status = ?", ids, store.MROpen).
		Group("project_id").Scan(&mrRows).Error
	for _, r := range mrRows {
		mrs[r.ProjectID] = r.N
	}
	return issues, mrs
}

func (a *App) applyOpenTrackerCounts(card *projectResponse, projectID uint, issues, mrs map[uint]int64) {
	if card == nil {
		return
	}
	card.OpenIssues = issues[projectID]
	card.OpenPullRequests = mrs[projectID]
}

func (a *App) decorateProjectCards(user store.User, projs []store.Project, cards bool) []projectResponse {
	ids := make([]uint, len(projs))
	for i, p := range projs {
		ids[i] = p.ID
	}
	issues, mrs := a.countOpenTrackersByProject(ids)
	out := make([]projectResponse, 0, len(projs))
	for _, p := range projs {
		card := a.decorateProjectCard(user, p, cards)
		a.applyOpenTrackerCounts(&card, p.ID, issues, mrs)
		out = append(out, card)
	}
	return out
}

func (a *App) decorateProjectCardWithCounts(user store.User, proj store.Project, cards bool) projectResponse {
	card := a.decorateProjectCard(user, proj, cards)
	issues, mrs := a.countOpenTrackersByProject([]uint{proj.ID})
	a.applyOpenTrackerCounts(&card, proj.ID, issues, mrs)
	return card
}

func (a *App) handleXgitOverview(c *gin.Context) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return
	}
	prof, err := a.ensureProfile(user)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	rows := a.visibleProjects(user)
	var starred int64
	_ = a.Store.DB.Model(&store.ProjectStar{}).Where("user_id = ?", user.ID).Count(&starred).Error

	popularRows := a.pinnedOrPopularProjects(user, rows)
	popular := a.decorateProjectCards(user, popularRows, true)

	since := time.Now().UTC().AddDate(-1, 0, 0)
	dayMap := map[string]int{}
	author := user.Username
	if prof.DisplayName != "" {
		author = prof.DisplayName
	}
	root := a.gitDir()
	for _, p := range rows {
		for day, n := range forge.AuthorDayCounts(root, a.projectRepo(p), user.Username, since) {
			dayMap[day] += n
		}
		if !strings.EqualFold(author, user.Username) {
			for day, n := range forge.AuthorDayCounts(root, a.projectRepo(p), author, since) {
				dayMap[day] += n
			}
		}
	}

	var mrs []store.MergeRequest
	var issues []store.Issue
	if len(rows) > 0 {
		ids := make([]uint, 0, len(rows))
		for _, p := range rows {
			ids = append(ids, p.ID)
		}
		mrs, issues = a.loadXgitActivityTrackers(user.ID, ids, since)
	}
	for _, mr := range mrs {
		dayMap[mr.CreatedAt.UTC().Format("2006-01-02")]++
	}
	for _, iss := range issues {
		if !iss.CreatedAt.Before(since) && iss.AuthorID == user.ID {
			dayMap[iss.CreatedAt.UTC().Format("2006-01-02")]++
		}
		if iss.ClosedAt != nil && !iss.ClosedAt.Before(since) && iss.ClosedByID != nil && *iss.ClosedByID == user.ID {
			dayMap[iss.ClosedAt.UTC().Format("2006-01-02")]++
		}
	}
	for _, p := range rows {
		if p.CreatedAt.Before(since) {
			continue
		}
		dayMap[p.CreatedAt.UTC().Format("2006-01-02")]++
	}

	days := make([]xgitDayCount, 0, 371)
	total := 0
	for d := 0; d < 371; d++ {
		day := since.AddDate(0, 0, d).Format("2006-01-02")
		n := dayMap[day]
		total += n
		days = append(days, xgitDayCount{Date: day, Count: n})
	}

	currentMonth := time.Now().UTC().Format("2006-01")
	prevMonth := xgitPrevMonth(currentMonth)
	c.JSON(http.StatusOK, xgitOverviewResponse{
		Profile:           a.profileResponse(prof, user.Username, user.ID),
		RepoCount:         len(rows),
		StarCount:         starred,
		Popular:           popular,
		Contributions:     xgitContributions{Total: total, Days: days},
		Activity:          a.xgitActivityForMonth(user, rows, mrs, issues, currentMonth),
		ActivityMonth:     currentMonth,
		ActivityHasMore:   xgitActivityHasMore(prevMonth, since),
		ActivityPrevMonth: prevMonth,
		Achievements:      a.achievementsPayload(user.ID),
	})
}

func (a *App) handleXgitActivity(c *gin.Context) {
	month := strings.TrimSpace(c.Query("month"))
	if month == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "month é obrigatório (YYYY-MM)"})
		return
	}
	if _, err := time.Parse("2006-01", month); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "month inválido (use YYYY-MM)"})
		return
	}

	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return
	}

	rows := a.visibleProjects(user)
	since := time.Now().UTC().AddDate(-1, 0, 0)
	oldestMonth := since.Format("2006-01")
	if month < oldestMonth || month > time.Now().UTC().Format("2006-01") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "month fora da janela de atividade"})
		return
	}

	var mrs []store.MergeRequest
	var issues []store.Issue
	if len(rows) > 0 {
		ids := make([]uint, 0, len(rows))
		for _, p := range rows {
			ids = append(ids, p.ID)
		}
		mrs, issues = a.loadXgitActivityTrackers(user.ID, ids, since)
	}

	prev := xgitPrevMonth(month)
	c.JSON(http.StatusOK, xgitActivityResponse{
		Month:     month,
		Items:     a.xgitActivityForMonth(user, rows, mrs, issues, month),
		HasMore:   xgitActivityHasMore(prev, since),
		PrevMonth: prev,
	})
}

func xgitPrevMonth(month string) string {
	t, err := time.Parse("2006-01", month)
	if err != nil {
		return ""
	}
	return t.AddDate(0, -1, 0).Format("2006-01")
}

func xgitActivityHasMore(month string, since time.Time) bool {
	if month == "" {
		return false
	}
	oldest := since.Format("2006-01")
	return month >= oldest
}

func (a *App) loadXgitActivityTrackers(userID uint, projectIDs []uint, since time.Time) ([]store.MergeRequest, []store.Issue) {
	var mrs []store.MergeRequest
	_ = a.Store.DB.Where("author_id = ? AND project_id IN ? AND created_at >= ?", userID, projectIDs, since).
		Order("created_at desc").Find(&mrs).Error

	byID := map[uint]store.Issue{}
	var opened []store.Issue
	_ = a.Store.DB.Where("author_id = ? AND project_id IN ? AND created_at >= ?", userID, projectIDs, since).
		Find(&opened).Error
	for _, iss := range opened {
		byID[iss.ID] = iss
	}
	var closed []store.Issue
	_ = a.Store.DB.Where("closed_by_id = ? AND project_id IN ? AND closed_at >= ?", userID, projectIDs, since).
		Find(&closed).Error
	for _, iss := range closed {
		if prev, ok := byID[iss.ID]; ok {
			prev.ClosedAt = iss.ClosedAt
			prev.ClosedByID = iss.ClosedByID
			prev.Status = iss.Status
			byID[iss.ID] = prev
			continue
		}
		byID[iss.ID] = iss
	}
	issues := make([]store.Issue, 0, len(byID))
	for _, iss := range byID {
		issues = append(issues, iss)
	}
	return mrs, issues
}

func (a *App) xgitActivityForMonth(user store.User, rows []store.Project, mrs []store.MergeRequest, issues []store.Issue, month string) []xgitActivityItem {
	byID := map[uint]store.Project{}
	for _, p := range rows {
		byID[p.ID] = p
	}

	commitRepos := map[string]int{}
	commitTotal := 0
	root := a.gitDir()
	monthStart, _ := time.Parse("2006-01", month)
	sinceMonth := time.Date(monthStart.Year(), monthStart.Month(), 1, 0, 0, 0, 0, time.UTC)
	for _, p := range rows {
		n := 0
		for day, c := range forge.AuthorDayCounts(root, a.projectRepo(p), user.Username, sinceMonth) {
			if strings.HasPrefix(day, month) {
				n += c
			}
		}
		if n > 0 {
			commitRepos[a.projectRepo(p)] = n
			commitTotal += n
		}
	}

	out := make([]xgitActivityItem, 0, 8)
	if commitTotal > 0 {
		repos := make([]string, 0, len(commitRepos))
		for slug := range commitRepos {
			repos = append(repos, slug)
		}
		sort.Strings(repos)
		out = append(out, xgitActivityItem{
			Kind:      "commits",
			Month:     month,
			Count:     commitTotal,
			RepoCount: len(repos),
			Repos:     repos,
			CreatedAt: sinceMonth,
		})
	}

	created := make([]xgitActivityItem, 0)
	for _, p := range rows {
		if p.CreatedAt.Format("2006-01") != month {
			continue
		}
		created = append(created, xgitActivityItem{
			Kind:      "repo_created",
			Slug:      a.projectRepo(p),
			Title:     p.Name,
			Language:  forge.PrimaryLanguage(root, a.projectRepo(p)),
			CreatedAt: p.CreatedAt,
		})
	}
	if len(created) > 0 {
		sort.Slice(created, func(i, j int) bool { return created[i].CreatedAt.After(created[j].CreatedAt) })
		out = append(out, xgitActivityItem{
			Kind:      "repos_created",
			Month:     month,
			Count:     len(created),
			CreatedAt: created[0].CreatedAt,
		})
		out = append(out, created...)
	}

	trackerItems := make([]xgitActivityItem, 0)
	for _, mr := range mrs {
		if mr.CreatedAt.Format("2006-01") != month {
			continue
		}
		proj := byID[mr.ProjectID]
		var comments int64
		_ = a.Store.DB.Model(&store.Message{}).
			Where("thread_kind = ? AND thread_id = ?", "dm", mr.ThreadID).Count(&comments).Error
		if comments == 0 {
			_ = a.Store.DB.Model(&store.Message{}).Where("thread_id = ?", mr.ThreadID).Count(&comments).Error
		}
		trackerItems = append(trackerItems, xgitActivityItem{
			Kind:        "merge_request",
			Slug:        a.projectRepo(proj),
			Number:      mr.Number,
			Title:       mr.Title,
			Description: mr.Description,
			Status:      string(mr.Status),
			Comments:    comments,
			ThreadID:    mr.ThreadID,
			CreatedAt:   mr.CreatedAt,
		})
	}

	for _, iss := range issues {
		proj := byID[iss.ProjectID]
		slug := a.projectRepo(proj)
		if iss.AuthorID == user.ID && iss.CreatedAt.Format("2006-01") == month {
			trackerItems = append(trackerItems, xgitActivityItem{
				Kind:      "issue_opened",
				Slug:      slug,
				Number:    iss.Number,
				Title:     iss.Title,
				Status:    string(store.IssueOpen),
				ThreadID:  iss.ThreadID,
				CreatedAt: iss.CreatedAt,
			})
		}
		if iss.ClosedAt != nil && iss.ClosedByID != nil && *iss.ClosedByID == user.ID &&
			iss.ClosedAt.Format("2006-01") == month {
			trackerItems = append(trackerItems, xgitActivityItem{
				Kind:      "issue_closed",
				Slug:      slug,
				Number:    iss.Number,
				Title:     iss.Title,
				Status:    string(store.IssueClosed),
				ThreadID:  iss.ThreadID,
				CreatedAt: *iss.ClosedAt,
			})
		}
	}
	sort.Slice(trackerItems, func(i, j int) bool {
		return trackerItems[i].CreatedAt.After(trackerItems[j].CreatedAt)
	})
	out = append(out, trackerItems...)
	return out
}

func (a *App) handleXgitStars(c *gin.Context) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
		return
	}
	var stars []store.ProjectStar
	_ = a.Store.DB.Where("user_id = ?", user.ID).Order("created_at desc").Find(&stars).Error
	items := make([]projectResponse, 0, len(stars))
	var projs []store.Project
	for _, s := range stars {
		var p store.Project
		if err := a.Store.DB.First(&p, s.ProjectID).Error; err != nil || p.ArchivedAt != nil {
			continue
		}
		if !a.canSeeProject(user, p) {
			continue
		}
		projs = append(projs, p)
	}
	items = a.decorateProjectCards(user, projs, true)
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) pinnedOrPopularProjects(user store.User, visible []store.Project) []store.Project {
	var pins []store.ProjectPin
	_ = a.Store.DB.Where("user_id = ?", user.ID).Order("created_at asc").Limit(store.MaxPinnedRepos).Find(&pins).Error
	if len(pins) > 0 {
		byID := make(map[uint]store.Project, len(visible))
		for _, p := range visible {
			byID[p.ID] = p
		}
		out := make([]store.Project, 0, len(pins))
		for _, pin := range pins {
			if p, ok := byID[pin.ProjectID]; ok {
				out = append(out, p)
				continue
			}
			var p store.Project
			if err := a.Store.DB.First(&p, pin.ProjectID).Error; err != nil || p.ArchivedAt != nil {
				continue
			}
			if a.canSeeProject(user, p) {
				out = append(out, p)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	popularRows := visible
	if len(popularRows) > store.MaxPinnedRepos {
		popularRows = popularRows[:store.MaxPinnedRepos]
	}
	return popularRows
}

func (a *App) handleToggleProjectStar(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	var row store.ProjectStar
	err := a.Store.DB.Where("project_id = ? AND user_id = ?", proj.ID, user.ID).First(&row).Error
	if err == nil {
		_ = a.Store.DB.Delete(&row).Error
		c.JSON(http.StatusOK, a.decorateProjectCardWithCounts(user, proj, false))
		return
	}
	if err := a.Store.DB.Create(&store.ProjectStar{ProjectID: proj.ID, UserID: user.ID}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, a.decorateProjectCardWithCounts(user, proj, false))
}

func (a *App) handleToggleProjectPin(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	var row store.ProjectPin
	err := a.Store.DB.Where("project_id = ? AND user_id = ?", proj.ID, user.ID).First(&row).Error
	if err == nil {
		_ = a.Store.DB.Delete(&row).Error
		c.JSON(http.StatusOK, a.decorateProjectCardWithCounts(user, proj, false))
		return
	}
	var n int64
	_ = a.Store.DB.Model(&store.ProjectPin{}).Where("user_id = ?", user.ID).Count(&n).Error
	if n >= store.MaxPinnedRepos {
		c.JSON(http.StatusConflict, gin.H{"error": "limite de " + strconv.Itoa(store.MaxPinnedRepos) + " repositórios fixados"})
		return
	}
	if err := a.Store.DB.Create(&store.ProjectPin{ProjectID: proj.ID, UserID: user.ID}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, a.decorateProjectCardWithCounts(user, proj, false))
}
