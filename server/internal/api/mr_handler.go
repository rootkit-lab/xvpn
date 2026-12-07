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

	"github.com/rootkit-lab/xvpn/server/internal/ci"
	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

const (
	maxMRTitleRunes  = 120
	maxMRDescRunes   = 4000
	maxMRReviewRunes = 8000 // snippets + correção (Cursor review)
)

// Emojis permitidos em reações de review (paridade GitHub).
var mrReviewReactionAllow = map[string]struct{}{
	"👍": {}, "👎": {}, "😄": {}, "🎉": {}, "😕": {}, "❤️": {}, "🚀": {}, "👀": {},
}

func normalizeMRReviewEmoji(raw string) (string, bool) {
	e := strings.TrimSpace(raw)
	// Aceita também content-names estilo GitHub.
	switch e {
	case "+1", "thumbsup":
		e = "👍"
	case "-1", "thumbsdown":
		e = "👎"
	case "laugh", "smile":
		e = "😄"
	case "hooray", "tada":
		e = "🎉"
	case "confused":
		e = "😕"
	case "heart":
		e = "❤️"
	case "rocket":
		e = "🚀"
	case "eyes":
		e = "👀"
	}
	_, ok := mrReviewReactionAllow[e]
	return e, ok
}

type createMRRequest struct {
	Title        string   `json:"title"`
	Description  string   `json:"description"`
	SourceBranch string   `json:"source_branch"`
	TargetBranch string   `json:"target_branch"`
	Labels       []string `json:"labels"`
	Assignees    []string `json:"assignees"`
	Reviewers    []string `json:"reviewers"`
	Draft        bool     `json:"draft"`
}

type mergeRequestJSON struct {
	Number         uint                     `json:"number"`
	Title          string                   `json:"title"`
	Description    string                   `json:"description"`
	SourceBranch   string                   `json:"source_branch"`
	TargetBranch   string                   `json:"target_branch"`
	HeadRefName    string                   `json:"headRefName,omitempty"`
	BaseRefName    string                   `json:"baseRefName,omitempty"`
	AuthorID       uint                     `json:"author_id"`
	Author         string                   `json:"author"`
	Status         store.MergeRequestStatus `json:"status"`
	Labels         []string                 `json:"labels"`
	Assignees      []string                 `json:"assignees"`
	Reviewers      []string                 `json:"reviewers"`
	Milestone      *uint                    `json:"milestone_number,omitempty"`
	MilestoneTitle string                   `json:"milestone_title,omitempty"`
	Projects       []prProjectLinkJSON      `json:"projects,omitempty"`
	Participants   []string                 `json:"participants,omitempty"`
	ThreadID       uint                     `json:"thread_id"`
	SocialPostID   *uint                    `json:"social_post_id,omitempty"`
	MergedAt       *time.Time               `json:"merged_at,omitempty"`
	MergedBy       string                   `json:"merged_by,omitempty"`
	CreatedAt      time.Time                `json:"created_at"`
	UpdatedAt      time.Time                `json:"updated_at"`
	HTMLURL        string                   `json:"html_url,omitempty"`
	URL            string                   `json:"url,omitempty"`
	CanMerge       bool                     `json:"can_merge,omitempty"`
	CanEdit        bool                     `json:"can_edit,omitempty"`
	CanClose       bool                     `json:"can_close,omitempty"`
	ChecksBlock    string                   `json:"checks_block,omitempty"`
	ChecksStatus   string                   `json:"checks_status,omitempty"`
	Mergeable      string                   `json:"mergeable,omitempty"`
	Draft          bool                     `json:"draft,omitempty"`
	Subscribed     bool                     `json:"subscribed,omitempty"`
	LinkedIssues   []linkedIssueJSON        `json:"linked_issues,omitempty"`
	MergeMethod    string                   `json:"merge_method,omitempty"`
	AdminOverride  bool                     `json:"admin_override,omitempty"`
	DeletedBranch  string                   `json:"deleted_branch,omitempty"`
}

type mergeMRRequest struct {
	Squash       bool `json:"squash"`
	DeleteBranch bool `json:"delete_branch"`
	Admin        bool `json:"admin"`
}

type prProjectLinkJSON struct {
	Number uint   `json:"number"`
	Title  string `json:"title"`
}

type linkedIssueJSON struct {
	Number uint   `json:"number"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

func (a *App) canCreateMR(user store.User, proj store.Project) bool {
	return a.canGitPush(user, proj)
}

func (a *App) canMergeOnto(user store.User, proj store.Project, target string) bool {
	if !a.canGitPush(user, proj) {
		return false
	}
	ref := "refs/heads/" + strings.TrimSpace(target)
	for _, rule := range a.protectedBranchRules(proj.ID) {
		if !forge.MatchProtected([]string{rule.Pattern}, ref) {
			continue
		}
		return a.canGitPushProtected(user, proj, rule.MinPushRole)
	}
	return true
}

func (a *App) canCloseMR(user store.User, proj store.Project, mr store.MergeRequest) bool {
	if user.ID == mr.AuthorID {
		return true
	}
	if store.HasProduct(user.Role, user.Products, store.ProductForge) {
		return true
	}
	role, ok := a.projectMemberRole(user, proj)
	return ok && role.Rank() >= store.ProjectRoleMaintainer.Rank()
}

func (a *App) loadMR(c *gin.Context) (store.Project, store.User, store.MergeRequest, bool) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return store.Project{}, store.User{}, store.MergeRequest{}, false
	}
	var iid uint
	if _, err := parseUintParam(c, "iid", &iid); err != nil || iid == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "iid inválido"})
		return store.Project{}, user, store.MergeRequest{}, false
	}
	var mr store.MergeRequest
	if err := a.Store.DB.Where("project_id = ? AND number = ?", proj.ID, iid).First(&mr).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "pull request não encontrado"})
		return proj, user, store.MergeRequest{}, false
	}
	return proj, user, mr, true
}

func (a *App) mrJSON(mr store.MergeRequest) mergeRequestJSON {
	out := mergeRequestJSON{
		Number:       mr.Number,
		Title:        mr.Title,
		Description:  mr.Description,
		SourceBranch: mr.SourceBranch,
		TargetBranch: mr.TargetBranch,
		HeadRefName:  mr.SourceBranch,
		BaseRefName:  mr.TargetBranch,
		AuthorID:     mr.AuthorID,
		Status:       mr.Status,
		Labels:       mr.Labels,
		ThreadID:     mr.ThreadID,
		SocialPostID: mr.SocialPostID,
		MergedAt:     mr.MergedAt,
		CreatedAt:    mr.CreatedAt,
		UpdatedAt:    mr.UpdatedAt,
		Draft:        mr.Draft,
	}
	if out.Labels == nil {
		out.Labels = []string{}
	}
	out.Assignees = a.usernamesByIDs([]uint(mr.AssigneeIDs))
	out.Reviewers = a.usernamesByIDs([]uint(mr.ReviewerIDs))
	if mr.MilestoneID != nil {
		var ms store.Milestone
		if a.Store.DB.First(&ms, *mr.MilestoneID).Error == nil {
			out.Milestone = &ms.Number
			out.MilestoneTitle = ms.Title
		}
	}
	var author store.User
	if a.Store.DB.First(&author, mr.AuthorID).Error == nil {
		out.Author = author.Username
	}
	if mr.MergedByID != nil {
		var merger store.User
		if a.Store.DB.First(&merger, *mr.MergedByID).Error == nil {
			out.MergedBy = merger.Username
		}
	}
	return out
}

func (a *App) enrichMRJSON(proj store.Project, user store.User, mr store.MergeRequest, out mergeRequestJSON) mergeRequestJSON {
	out.HTMLURL = a.ghHTMLURL(proj, fmt.Sprintf("pulls/%d", mr.Number))
	out.URL = gitCloneHost + "/api/projects/" + a.projectRepo(proj) + "/merge-requests/" + fmt.Sprintf("%d", mr.Number)
	participants := map[uint]struct{}{mr.AuthorID: {}}
	for _, id := range mr.AssigneeIDs {
		participants[id] = struct{}{}
	}
	for _, id := range mr.ReviewerIDs {
		participants[id] = struct{}{}
	}
	var members []store.DirectThreadMember
	_ = a.Store.DB.Where("thread_id = ?", mr.ThreadID).Find(&members).Error
	for _, m := range members {
		participants[m.UserID] = struct{}{}
	}
	var mrReviews []store.MergeRequestReview
	_ = a.Store.DB.Where("merge_request_id = ?", mr.ID).Find(&mrReviews).Error
	for _, r := range mrReviews {
		if r.AuthorID > 0 {
			participants[r.AuthorID] = struct{}{}
		}
	}
	ids := make([]uint, 0, len(participants))
	for id := range participants {
		ids = append(ids, id)
	}
	out.Participants = a.usernamesByIDs(ids)

	agentSeen := map[string]struct{}{}
	for _, p := range out.Participants {
		agentSeen[p] = struct{}{}
	}
	for _, r := range mrReviews {
		if label := strings.TrimSpace(r.AgentLabel); label != "" {
			if _, seen := agentSeen[label]; !seen {
				agentSeen[label] = struct{}{}
				out.Participants = append(out.Participants, label)
			}
		}
	}

	var items []store.WorkItem
	_ = a.Store.DB.Table("work_items").
		Joins("JOIN work_projects ON work_projects.id = work_items.work_project_id").
		Where("work_projects.project_id = ? AND work_items.mr_number = ?", proj.ID, mr.Number).
		Find(&items).Error
	if len(items) > 0 {
		out.Projects = make([]prProjectLinkJSON, 0, len(items))
		for _, it := range items {
			var wp store.WorkProject
			if a.Store.DB.First(&wp, it.WorkProjectID).Error == nil {
				out.Projects = append(out.Projects, prProjectLinkJSON{Number: wp.Number, Title: wp.Title})
			}
		}
	}

	out.CanEdit = mr.Status == store.MROpen && (user.ID == mr.AuthorID || a.canMaintainerWrite(user, proj))
	out.CanClose = mr.Status == store.MROpen && a.canCloseMR(user, proj, mr)
	out.Subscribed = containsUint([]uint(mr.WatcherIDs), user.ID)
	out.LinkedIssues = a.linkedIssuesJSON(proj, forge.LinkedIssueNumbers(mr.Description))
	if mr.Status == store.MROpen {
		out.CanMerge = a.canMergeOnto(user, proj, mr.TargetBranch) && !mr.Draft
		out.ChecksBlock = a.mrChecksBlock(proj, mr)
		root, repo := a.gitDir(), a.projectRepo(proj)
		if root != "" && forge.Exists(root, repo) {
			if baseSHA, err := forge.RevParse(root, repo, mr.TargetBranch); err == nil {
				if headSHA, err := forge.RevParse(root, repo, mr.SourceBranch); err == nil {
					out.Mergeable = forge.MergeableStatus(root, repo, baseSHA, headSHA)
				}
			}
		}
	}
	return out
}

func (a *App) findOpenMR(proj store.Project, source, target string) (store.MergeRequest, bool) {
	var mr store.MergeRequest
	err := a.Store.DB.Where(
		"project_id = ? AND source_branch = ? AND target_branch = ? AND status = ?",
		proj.ID, source, target, store.MROpen,
	).First(&mr).Error
	return mr, err == nil
}

func (a *App) openMRNumberForBranch(proj store.Project, branch string) *uint {
	var mr store.MergeRequest
	if err := a.Store.DB.Where(
		"project_id = ? AND source_branch = ? AND status = ?",
		proj.ID, branch, store.MROpen,
	).Order("number desc").First(&mr).Error; err != nil {
		return nil
	}
	n := mr.Number
	return &n
}

func (a *App) enqueueCIForOpenPR(proj store.Project, user store.User, mr store.MergeRequest) {
	if !a.allowActionsForPRAuthor(proj, user) {
		return
	}
	sha, err := forge.RevParse(a.gitDir(), a.projectRepo(proj), mr.SourceBranch)
	if err != nil {
		return
	}
	n := mr.Number
	st := store.CiAwaitingApproval
	if a.canApproveCi(user, proj) {
		st = store.CiPending
	}
	a.enqueueMatchingWorkflows(proj, ciTriggerMR, "refs/heads/"+mr.SourceBranch, sha, &n, user.Username, st)
}

// allowActionsForPRAuthor: com actions_fork_prs off (default), só developer+
// (ou produto forge) dispara workflows no open do PR — equivalente a não
// correr Actions de fork PRs no GitHub.
func (a *App) allowActionsForPRAuthor(proj store.Project, user store.User) bool {
	if proj.ActionsForkPRs {
		return true
	}
	if store.HasProduct(user.Role, user.Products, store.ProductForge) {
		return true
	}
	role, ok := a.projectMemberRole(user, proj)
	return ok && role.Rank() >= store.ProjectRoleDeveloper.Rank()
}

func (a *App) handleListProjectBranches(c *gin.Context) {
	proj, _, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	root := a.gitDir()
	repo := a.projectRepo(proj)
	if strings.TrimSpace(c.Query("sort")) == "recent" {
		n, _ := strconv.Atoi(c.Query("n"))
		items, err := forge.ListBranchesRecent(root, repo, n)
		if err != nil {
			if errors.Is(err, forge.ErrGitMissing) {
				c.JSON(http.StatusServiceUnavailable, gin.H{"error": "git indisponível"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
			return
		}
		if items == nil {
			items = []forge.BranchRecent{}
		}
		c.JSON(http.StatusOK, gin.H{"items": items})
		return
	}
	heads, err := forge.ListBranches(root, repo)
	if err != nil {
		if errors.Is(err, forge.ErrGitMissing) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "git indisponível"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if heads == nil {
		heads = []string{}
	}
	c.JSON(http.StatusOK, gin.H{"items": heads})
}

func (a *App) handleListMergeRequests(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	author, ok := a.resolveUserQuery(c, user, "author")
	if !ok {
		return
	}
	assignee, ok := a.resolveUserQuery(c, user, "assignee")
	if !ok {
		return
	}
	reviewer, ok := a.resolveUserQuery(c, user, "reviewer")
	if !ok {
		return
	}
	q := a.Store.DB.Where("project_id = ?", proj.ID)
	if author != nil {
		q = q.Where("author_id = ?", author.ID)
	}
	if qstr := strings.TrimSpace(c.Query("q")); qstr != "" {
		q = q.Where("title LIKE ?", "%"+qstr+"%")
	}
	var rows []store.MergeRequest
	if err := q.Order("number desc").Limit(500).Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	label := strings.TrimSpace(c.Query("label"))
	draftOnly := strings.TrimSpace(c.Query("draft")) == "true"
	filtered := make([]store.MergeRequest, 0, len(rows))
	for _, mr := range rows {
		if assignee != nil && !containsUint([]uint(mr.AssigneeIDs), assignee.ID) {
			continue
		}
		if reviewer != nil && !containsUint([]uint(mr.ReviewerIDs), reviewer.ID) {
			continue
		}
		if label != "" && !hasLabel(mr.Labels, label) {
			continue
		}
		if draftOnly && !mr.Draft {
			continue
		}
		filtered = append(filtered, mr)
	}
	var openCount, closedCount, mergedCount int
	for _, mr := range filtered {
		switch mr.Status {
		case store.MROpen:
			openCount++
		case store.MRClosed:
			closedCount++
		case store.MRMerged:
			mergedCount++
		}
	}
	status := strings.TrimSpace(c.Query("status"))
	if status != "" {
		if !store.MergeRequestStatus(status).Valid() {
			c.JSON(http.StatusBadRequest, gin.H{"error": "status inválido"})
			return
		}
		kept := filtered[:0]
		for _, mr := range filtered {
			if string(mr.Status) == status {
				kept = append(kept, mr)
			}
		}
		filtered = kept
	}
	sort := strings.TrimSpace(c.Query("sort"))
	switch sort {
	case "oldest":
		for i, j := 0, len(filtered)-1; i < j; i, j = i+1, j-1 {
			filtered[i], filtered[j] = filtered[j], filtered[i]
		}
	case "updated":
		for i := 0; i < len(filtered); i++ {
			for j := i + 1; j < len(filtered); j++ {
				if filtered[j].UpdatedAt.After(filtered[i].UpdatedAt) {
					filtered[i], filtered[j] = filtered[j], filtered[i]
				}
			}
		}
	}
	if len(filtered) > 80 {
		filtered = filtered[:80]
	}
	items := make([]mergeRequestJSON, 0, len(filtered))
	for _, mr := range filtered {
		out := a.mrJSON(mr)
		out.ChecksStatus = a.mrChecksStatus(proj, mr)
		out.Subscribed = containsUint([]uint(mr.WatcherIDs), user.ID)
		items = append(items, out)
	}
	c.JSON(http.StatusOK, gin.H{
		"items":        items,
		"open_count":   openCount,
		"closed_count": closedCount,
		"merged_count": mergedCount,
	})
}

func (a *App) handleGetMergeRequest(c *gin.Context) {
	proj, user, mr, ok := a.loadMR(c)
	if !ok {
		return
	}
	a.ensureMRThreadMember(proj, user, mr.ThreadID)
	out := a.enrichMRJSON(proj, user, mr, a.mrJSON(mr))
	c.JSON(http.StatusOK, out)
}

func (a *App) handleCreateMergeRequest(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	if !a.canCreateMR(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para abrir pull request"})
		return
	}
	var req createMRRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || utf8.RuneCountInString(title) > maxMRTitleRunes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "título inválido"})
		return
	}
	desc := strings.TrimSpace(req.Description)
	if utf8.RuneCountInString(desc) > maxMRDescRunes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "descrição longa demais"})
		return
	}
	source := strings.TrimSpace(req.SourceBranch)
	target := strings.TrimSpace(req.TargetBranch)
	if !forge.ValidBranchName(source) || !forge.ValidBranchName(target) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "branch inválida"})
		return
	}
	if source == target {
		c.JSON(http.StatusBadRequest, gin.H{"error": "source e target iguais"})
		return
	}
	root := a.gitDir()
	if root == "" || !forge.Exists(root, a.projectRepo(proj)) {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "repositório git indisponível"})
		return
	}
	if !forge.BranchExists(root, a.projectRepo(proj), source) || !forge.BranchExists(root, a.projectRepo(proj), target) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "branch inexistente"})
		return
	}

	if existing, ok := a.findOpenMR(proj, source, target); ok {
		c.JSON(http.StatusConflict, gin.H{
			"error":  "já existe um pull request aberto para este par de branches",
			"number": existing.Number,
		})
		return
	}

	var labels []string
	var assigneeIDs, reviewerIDs []uint
	if req.Labels != nil {
		var err error
		labels, err = sanitizeLabels(req.Labels)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}
	if req.Assignees != nil {
		ids, err := a.resolveAssigneeIDs(proj, req.Assignees)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		assigneeIDs = ids
	}
	if req.Reviewers != nil {
		ids, err := a.resolveAssigneeIDs(proj, req.Reviewers)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		reviewerIDs = ids
	}

	mr, err := a.insertMergeRequest(proj, user, title, desc, source, target)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	meta := map[string]any{}
	if req.Draft {
		mr.Draft = true
		meta["draft"] = true
	}
	if req.Labels != nil {
		mr.Labels = labels
		meta["labels"] = labels
	}
	if req.Assignees != nil {
		mr.AssigneeIDs = store.FlexUintIDs(assigneeIDs)
		meta["assignee_ids"] = assigneeIDs
	}
	if req.Reviewers != nil {
		mr.ReviewerIDs = store.FlexUintIDs(reviewerIDs)
		meta["reviewer_ids"] = reviewerIDs
	}
	if len(meta) > 0 {
		if err := a.Store.DB.Model(&mr).Updates(meta).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
			return
		}
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.pr.open", fmt.Sprintf("%s#%d", proj.Slug, mr.Number))
	a.enqueueCIForOpenPR(proj, user, mr)
	a.applyPRLinked(proj, mr)
	a.dispatchWebhooks(proj, store.WebhookEventPullRequest, map[string]any{
		"action": "opened",
		"number": mr.Number,
		"pull_request": map[string]any{
			"number":        mr.Number,
			"title":         mr.Title,
			"state":         "open",
			"source_branch": mr.SourceBranch,
			"target_branch": mr.TargetBranch,
			"author":        user.Username,
		},
	})
	c.JSON(http.StatusCreated, a.enrichMRJSON(proj, user, mr, a.mrJSON(mr)))
}

func (a *App) canAdminMerge(user store.User, proj store.Project) bool {
	if store.HasProduct(user.Role, user.Products, store.ProductForge) {
		return true
	}
	role, ok := a.projectMemberRole(user, proj)
	return ok && role.Rank() >= store.ProjectRoleMaintainer.Rank()
}

func (a *App) handleMergeMergeRequest(c *gin.Context) {
	proj, user, mr, ok := a.loadMR(c)
	if !ok {
		return
	}
	if mr.Status != store.MROpen {
		c.JSON(http.StatusConflict, gin.H{"error": "pull request não está aberto"})
		return
	}
	if mr.Draft {
		c.JSON(http.StatusConflict, gin.H{"error": "draft pull request cannot be merged"})
		return
	}
	if !a.canMergeOnto(user, proj, mr.TargetBranch) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para merge nesta branch"})
		return
	}
	var req mergeMRRequest
	_ = c.ShouldBindJSON(&req)
	adminOverride := false
	if reason := a.mrChecksBlock(proj, mr); reason != "" {
		if !req.Admin {
			c.JSON(http.StatusConflict, gin.H{"error": reason})
			return
		}
		if !a.canAdminMerge(user, proj) {
			c.JSON(http.StatusForbidden, gin.H{"error": "merge admin requer maintainer ou produto forge"})
			return
		}
		adminOverride = true
	} else if req.Admin && !a.canAdminMerge(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "merge admin requer maintainer ou produto forge"})
		return
	}

	method := "merge"
	msg := fmt.Sprintf("Merge pull request #%d from %s into %s", mr.Number, mr.SourceBranch, mr.TargetBranch)
	var mergeErr error
	if req.Squash {
		method = "squash"
		msg = strings.TrimSpace(mr.Title)
		if msg == "" {
			msg = fmt.Sprintf("Squash pull request #%d from %s into %s", mr.Number, mr.SourceBranch, mr.TargetBranch)
		}
		mergeErr = forge.SquashMergeBranches(a.gitDir(), a.projectRepo(proj), mr.SourceBranch, mr.TargetBranch, msg)
	} else {
		mergeErr = forge.MergeBranches(a.gitDir(), a.projectRepo(proj), mr.SourceBranch, mr.TargetBranch, msg)
	}
	if mergeErr != nil {
		switch {
		case errors.Is(mergeErr, forge.ErrMergeConflict):
			c.JSON(http.StatusConflict, gin.H{"error": "conflito de merge"})
		case errors.Is(mergeErr, forge.ErrBranchMissing), errors.Is(mergeErr, forge.ErrEmptyRepo):
			c.JSON(http.StatusBadRequest, gin.H{"error": mergeErr.Error()})
		case errors.Is(mergeErr, forge.ErrGitMissing):
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "git indisponível"})
		default:
			c.JSON(http.StatusBadGateway, gin.H{"error": "merge falhou"})
		}
		return
	}

	deleted := ""
	if req.DeleteBranch {
		if err := forge.DeleteBranch(a.gitDir(), a.projectRepo(proj), mr.SourceBranch); err == nil {
			deleted = mr.SourceBranch
		}
	}

	now := time.Now()
	uid := user.ID
	if err := a.Store.DB.Model(&mr).Updates(map[string]any{
		"status":       store.MRMerged,
		"merged_at":    now,
		"merged_by_id": uid,
	}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	mr.Status = store.MRMerged
	mr.MergedAt = &now
	mr.MergedByID = &uid
	a.closeLinkedIssues(proj, user, forge.LinkedIssueNumbers(mr.Description))
	a.applyPRMerged(proj, mr)
	noteBody := fmt.Sprintf("Pull request #%d merged into %s (%s)", mr.Number, mr.TargetBranch, method)
	if adminOverride {
		noteBody += " [admin override — checks ignored]"
	}
	note := store.Message{
		ThreadKind: store.ThreadKindDM,
		ThreadID:   mr.ThreadID,
		AuthorID:   user.ID,
		Kind:       "text",
		Body:       noteBody,
	}
	_ = a.Store.DB.Create(&note).Error
	auditAction := "project.pr.merge"
	if adminOverride {
		auditAction = "project.pr.merge.admin"
	}
	_ = a.Store.LogAudit(callerUsername(c), auditAction, fmt.Sprintf("%s#%d method=%s", proj.Slug, mr.Number, method))
	if sha, err := forge.RevParse(a.gitDir(), a.projectRepo(proj), mr.TargetBranch); err == nil {
		n := mr.Number
		// GitHub dispara pull_request (closed) + push no base após o merge.
		// release-please e outros workflows on.push: branches: [main] precisam do push.
		a.enqueueMatchingWorkflows(proj, ciTriggerMR, "refs/heads/"+mr.TargetBranch, sha, &n, user.Username, store.CiPending)
		a.enqueueMatchingWorkflows(proj, ciTriggerPush, "refs/heads/"+mr.TargetBranch, sha, nil, user.Username, store.CiPending)
		a.dispatchWebhooks(proj, store.WebhookEventPullRequest, map[string]any{
			"action": "merged",
			"number": mr.Number,
			"pull_request": map[string]any{
				"number":        mr.Number,
				"title":         mr.Title,
				"state":         "merged",
				"source_branch": mr.SourceBranch,
				"target_branch": mr.TargetBranch,
				"merged_by":     user.Username,
			},
		})
		a.dispatchWebhooks(proj, store.WebhookEventPush, map[string]any{
			"ref":    "refs/heads/" + mr.TargetBranch,
			"after":  sha,
			"pusher": user.Username,
		})
	}
	out := a.enrichMRJSON(proj, user, mr, a.mrJSON(mr))
	out.MergeMethod = method
	out.AdminOverride = adminOverride
	out.DeletedBranch = deleted
	c.JSON(http.StatusOK, out)
}

func (a *App) handleCloseMergeRequest(c *gin.Context) {
	proj, user, mr, ok := a.loadMR(c)
	if !ok {
		return
	}
	if mr.Status != store.MROpen {
		c.JSON(http.StatusConflict, gin.H{"error": "pull request não está aberto"})
		return
	}
	if !a.canCloseMR(user, proj, mr) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para fechar"})
		return
	}
	if err := a.Store.DB.Model(&mr).Update("status", store.MRClosed).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	mr.Status = store.MRClosed
	_ = a.Store.LogAudit(callerUsername(c), "project.pr.close", fmt.Sprintf("%s#%d", proj.Slug, mr.Number))
	a.applyPRClosed(proj, mr)
	a.dispatchWebhooks(proj, store.WebhookEventPullRequest, map[string]any{
		"action": "closed",
		"number": mr.Number,
		"pull_request": map[string]any{
			"number":        mr.Number,
			"title":         mr.Title,
			"state":         "closed",
			"source_branch": mr.SourceBranch,
			"target_branch": mr.TargetBranch,
			"closed_by":     user.Username,
		},
	})
	c.JSON(http.StatusOK, a.mrJSON(mr))
}

func (a *App) ensureMRThreadMember(proj store.Project, user store.User, threadID uint) {
	if threadID == 0 {
		return
	}
	_, member := a.projectMemberRole(user, proj)
	if !member && !store.HasProduct(user.Role, user.Products, store.ProductForge) {
		return
	}
	var n int64
	_ = a.Store.DB.Model(&store.DirectThreadMember{}).Where("thread_id = ? AND user_id = ?", threadID, user.ID).Count(&n).Error
	if n > 0 {
		return
	}
	_ = a.Store.DB.Create(&store.DirectThreadMember{ThreadID: threadID, UserID: user.ID}).Error
}

func (a *App) protectionForTarget(proj store.Project, target string) *store.ProtectedBranch {
	ref := "refs/heads/" + strings.TrimSpace(target)
	for _, rule := range a.protectedBranchRules(proj.ID) {
		if forge.MatchProtected([]string{rule.Pattern}, ref) {
			r := rule
			return &r
		}
	}
	return nil
}

func (a *App) mrChecksBlock(proj store.Project, mr store.MergeRequest) string {
	rule := a.protectionForTarget(proj, mr.TargetBranch)
	sha, err := forge.RevParse(a.gitDir(), a.projectRepo(proj), mr.SourceBranch)
	if err != nil {
		sha = ""
	}

	if rule != nil && rule.RequiredApprovals > 0 {
		var reviews []store.MergeRequestReview
		_ = a.Store.DB.Where("merge_request_id = ? AND state = ?", mr.ID, store.MRReviewApprove).
			Order("id desc").Find(&reviews).Error
		approvers := map[uint]struct{}{}
		for _, r := range reviews {
			if r.AuthorID == mr.AuthorID {
				continue
			}
			approvers[r.AuthorID] = struct{}{}
		}
		if len(approvers) < rule.RequiredApprovals {
			return fmt.Sprintf("Needs %d approval(s) — merge is blocked", rule.RequiredApprovals)
		}
	}

	var jobs []store.CiJob
	if sha != "" {
		q := a.Store.DB.Where("project_id = ? AND sha = ?", proj.ID, sha)
		if mr.Number > 0 {
			q = q.Where("merge_request_number = ? OR merge_request_number IS NULL", mr.Number)
		}
		_ = q.Order("number desc").Find(&jobs).Error
	} else if mr.Number > 0 {
		_ = a.Store.DB.Where("project_id = ? AND merge_request_number = ?", proj.ID, mr.Number).
			Order("number desc").Find(&jobs).Error
	}
	latest := map[string]store.CiJob{}
	for _, j := range jobs {
		wf := strings.TrimSpace(j.Workflow)
		if wf == "" {
			wf = "ci"
		}
		if _, seen := latest[wf]; !seen {
			latest[wf] = j
		}
	}

	required := []string{}
	if rule != nil {
		required = rule.RequiredStatusChecks
	}
	if len(required) > 0 {
		runs := a.ciRunSnapshots(proj, jobs)
		for _, name := range required {
			if msg := ci.RequiredCheckBlockReason(name, runs); msg != "" {
				return msg
			}
		}
		return ""
	}

	// Legacy: any failed CI on this SHA/MR blocks (sem ruleset explícito).
	for _, j := range latest {
		if j.Status == store.CiFailed {
			return "Checks failed — merge is blocked"
		}
	}
	return ""
}

func (a *App) handlePatchMergeRequest(c *gin.Context) {
	proj, user, mr, ok := a.loadMR(c)
	if !ok {
		return
	}
	if mr.Status != store.MROpen {
		c.JSON(http.StatusConflict, gin.H{"error": "pull request não está aberto"})
		return
	}
	if user.ID != mr.AuthorID && !a.canMaintainerWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para editar"})
		return
	}
	var req struct {
		Title       *string  `json:"title"`
		Description *string  `json:"description"`
		Labels      []string `json:"labels"`
		Assignees   []string `json:"assignees"`
		Reviewers   []string `json:"reviewers"`
		Milestone   *uint    `json:"milestone_number"`
		Draft       *bool    `json:"draft"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" || utf8.RuneCountInString(title) > maxMRTitleRunes {
			c.JSON(http.StatusBadRequest, gin.H{"error": "título inválido"})
			return
		}
		mr.Title = title
	}
	if req.Description != nil {
		desc := strings.TrimSpace(*req.Description)
		if utf8.RuneCountInString(desc) > maxMRDescRunes {
			c.JSON(http.StatusBadRequest, gin.H{"error": "descrição longa demais"})
			return
		}
		mr.Description = desc
	}
	updates := map[string]any{}
	if req.Title != nil {
		updates["title"] = mr.Title
	}
	if req.Description != nil {
		updates["description"] = mr.Description
	}
	if req.Labels != nil {
		labels, err := sanitizeLabels(req.Labels)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		mr.Labels = labels
		updates["labels"] = labels
	}
	if req.Assignees != nil {
		ids, err := a.resolveAssigneeIDs(proj, req.Assignees)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		mr.AssigneeIDs = store.FlexUintIDs(ids)
		updates["assignee_ids"] = ids
	}
	if req.Reviewers != nil {
		ids, err := a.resolveAssigneeIDs(proj, req.Reviewers)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		mr.ReviewerIDs = store.FlexUintIDs(ids)
		updates["reviewer_ids"] = ids
	}
	if req.Milestone != nil {
		if *req.Milestone == 0 {
			mr.MilestoneID = nil
			updates["milestone_id"] = nil
		} else {
			var ms store.Milestone
			if err := a.Store.DB.Where("project_id = ? AND number = ?", proj.ID, *req.Milestone).First(&ms).Error; err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "milestone inválido"})
				return
			}
			mr.MilestoneID = &ms.ID
			updates["milestone_id"] = ms.ID
		}
	}
	if req.Draft != nil {
		mr.Draft = *req.Draft
		updates["draft"] = *req.Draft
	}
	if len(updates) == 0 {
		c.JSON(http.StatusOK, a.enrichMRJSON(proj, user, mr, a.mrJSON(mr)))
		return
	}
	if err := a.Store.DB.Model(&mr).Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, a.enrichMRJSON(proj, user, mr, a.mrJSON(mr)))
}

func (a *App) handleWatchMergeRequest(c *gin.Context) {
	proj, user, mr, ok := a.loadMR(c)
	if !ok {
		return
	}
	var req struct {
		Watch bool `json:"watch"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	ids := []uint(mr.WatcherIDs)
	if req.Watch {
		if !containsUint(ids, user.ID) {
			ids = append(ids, user.ID)
		}
	} else {
		next := ids[:0]
		for _, id := range ids {
			if id != user.ID {
				next = append(next, id)
			}
		}
		ids = next
	}
	mr.WatcherIDs = store.FlexUintIDs(ids)
	if err := a.Store.DB.Model(&mr).Update("watcher_ids", ids).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, a.enrichMRJSON(proj, user, mr, a.mrJSON(mr)))
}

func (a *App) handleListMRCommits(c *gin.Context) {
	proj, _, mr, ok := a.loadMR(c)
	if !ok {
		return
	}
	items, err := a.mrCommits(proj, mr)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"items": []forge.CommitInfo{}})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleGetMRDiff(c *gin.Context) {
	proj, _, mr, ok := a.loadMR(c)
	if !ok {
		return
	}
	detail, err := a.mrDiffDetail(proj, mr)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"diff": "", "files": []forge.DiffFileEntry{}, "additions": 0, "deletions": 0})
		return
	}
	c.JSON(http.StatusOK, detail)
}

func (a *App) mrDiffDetail(proj store.Project, mr store.MergeRequest) (forge.DiffDetail, error) {
	root, repo := a.gitDir(), a.projectRepo(proj)
	if mr.Status == store.MRMerged {
		if oid, err := forge.FindMergeCommitByPRNumber(root, repo, mr.TargetBranch, mr.Number); err == nil {
			p1, p2, err := forge.MergeParentSHAs(root, repo, oid)
			if err == nil {
				return forge.DiffDetailedSHA(root, repo, p1, p2)
			}
		}
	}
	return forge.DiffDetailed(root, repo, mr.TargetBranch, mr.SourceBranch)
}

// mrDiff returns unified diff text only (legacy callers).
func (a *App) mrDiff(proj store.Project, mr store.MergeRequest) (string, error) {
	d, err := a.mrDiffDetail(proj, mr)
	if err != nil {
		return "", err
	}
	return d.Diff, nil
}

// mrCommits: após merge --no-ff usam merge^1..merge^2 (histórico estável).
func (a *App) mrCommits(proj store.Project, mr store.MergeRequest) ([]forge.CommitInfo, error) {
	root, repo := a.gitDir(), a.projectRepo(proj)
	if mr.Status == store.MRMerged {
		if oid, err := forge.FindMergeCommitByPRNumber(root, repo, mr.TargetBranch, mr.Number); err == nil {
			p1, p2, err := forge.MergeParentSHAs(root, repo, oid)
			if err == nil {
				return forge.CompareCommitsSHA(root, repo, p1, p2, 80)
			}
		}
	}
	return forge.CompareCommits(root, repo, mr.TargetBranch, mr.SourceBranch, 80)
}

func (a *App) handleListMRReviews(c *gin.Context) {
	_, user, mr, ok := a.loadMR(c)
	if !ok {
		return
	}
	var rows []store.MergeRequestReview
	_ = a.Store.DB.Where("merge_request_id = ?", mr.ID).Order("id asc").Limit(200).Find(&rows).Error
	ids := make([]uint, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	reactionMap := a.mrReviewReactionsByReview(ids, user.ID)
	items := make([]gin.H, 0, len(rows))
	for _, r := range rows {
		name := ""
		var u store.User
		if a.Store.DB.First(&u, r.AuthorID).Error == nil {
			name = u.Username
		}
		item := gin.H{
			"id": r.ID, "author": name, "state": r.State, "body": r.Body, "created_at": r.CreatedAt,
			"resolved": r.Resolved,
		}
		if r.ParentID != nil {
			item["parent_id"] = *r.ParentID
		}
		if label := strings.TrimSpace(r.AgentLabel); label != "" {
			item["agent_label"] = label
		}
		if r.Resolved && r.ResolvedByID != nil {
			var resolver store.User
			if a.Store.DB.First(&resolver, *r.ResolvedByID).Error == nil {
				item["resolved_by"] = resolver.Username
			}
			if r.ResolvedAt != nil {
				item["resolved_at"] = *r.ResolvedAt
			}
		}
		if rx := reactionMap[r.ID]; len(rx) > 0 {
			item["reactions"] = rx
		}
		items = append(items, item)
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleCreateMRReview(c *gin.Context) {
	proj, user, mr, ok := a.loadMR(c)
	if !ok {
		return
	}
	if mr.Status != store.MROpen {
		c.JSON(http.StatusConflict, gin.H{"error": "MR não está aberto"})
		return
	}
	if !a.canGitPush(user, proj) && !a.canReporterWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para review"})
		return
	}
	var req struct {
		State      string `json:"state"`
		Body       string `json:"body"`
		AgentLabel string `json:"agent_label"`
		ParentID   *uint  `json:"parent_id"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	st := store.MRReviewState(strings.TrimSpace(req.State))
	if !st.Valid() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "state inválido"})
		return
	}
	var parentID *uint
	if req.ParentID != nil && *req.ParentID > 0 {
		var parent store.MergeRequestReview
		if err := a.Store.DB.Where("id = ? AND merge_request_id = ?", *req.ParentID, mr.ID).First(&parent).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "parent_id inválido"})
			return
		}
		// Uma camada: resposta sempre sob o review de topo (se --to apontar
		// a outra reply, sobe até a raiz).
		rootID := parent.ID
		if parent.ParentID != nil {
			rootID = *parent.ParentID
		}
		parentID = &rootID
		// Respostas são sempre "comment" — approve/request_changes ficam no topo.
		st = store.MRReviewComment
	}
	if (st == store.MRReviewApprove || st == store.MRReviewRequestChanges) && !a.canMaintainerWrite(user, proj) && user.ID == mr.AuthorID {
		c.JSON(http.StatusForbidden, gin.H{"error": "autor não aprova o próprio PR"})
		return
	}
	if st == store.MRReviewApprove && !a.canMaintainerWrite(user, proj) && !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para aprovar"})
		return
	}
	body := strings.TrimSpace(req.Body)
	if utf8.RuneCountInString(body) > maxMRReviewRunes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "comentário longo demais"})
		return
	}
	agentLabel, err := NormalizeCursorAgentLabel(req.AgentLabel)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	row := store.MergeRequestReview{
		MergeRequestID: mr.ID, AuthorID: user.ID, ParentID: parentID, State: st, Body: body, AgentLabel: agentLabel,
	}
	if err := a.Store.DB.Create(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if parentID == nil {
		a.applyCodeReview(proj, mr, st)
	}
	if body != "" || st != store.MRReviewComment {
		note := store.Message{
			ThreadKind: store.ThreadKindDM, ThreadID: mr.ThreadID, AuthorID: user.ID, Kind: "text",
			Body: reviewNote(st, body), AgentLabel: agentLabel,
		}
		_ = a.Store.DB.Create(&note).Error
	}
	out := gin.H{"id": row.ID, "author": user.Username, "state": row.State, "body": row.Body, "created_at": row.CreatedAt}
	if parentID != nil {
		out["parent_id"] = *parentID
	}
	if agentLabel != "" {
		out["agent_label"] = agentLabel
	}
	c.JSON(http.StatusCreated, out)
}

func (a *App) loadMRReview(c *gin.Context, mr store.MergeRequest) (store.MergeRequestReview, bool) {
	rid, err := strconv.ParseUint(c.Param("rid"), 10, 64)
	if err != nil || rid == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "review id inválido"})
		return store.MergeRequestReview{}, false
	}
	var row store.MergeRequestReview
	if err := a.Store.DB.Where("id = ? AND merge_request_id = ?", rid, mr.ID).First(&row).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "review não encontrado"})
		return store.MergeRequestReview{}, false
	}
	return row, true
}

func (a *App) handleResolveMRReview(c *gin.Context) {
	proj, user, mr, ok := a.loadMR(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) && !a.canReporterWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	row, ok := a.loadMRReview(c, mr)
	if !ok {
		return
	}
	if row.ParentID != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "só reviews de topo podem ser resolvidos"})
		return
	}
	if row.Resolved {
		c.JSON(http.StatusOK, a.mrReviewJSON(row, user.Username))
		return
	}
	now := time.Now().UTC()
	uid := user.ID
	row.Resolved = true
	row.ResolvedByID = &uid
	row.ResolvedAt = &now
	if err := a.Store.DB.Model(&row).Updates(map[string]any{
		"resolved": true, "resolved_by_id": uid, "resolved_at": now,
	}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, a.mrReviewJSON(row, user.Username))
}

func (a *App) handleUnresolveMRReview(c *gin.Context) {
	proj, user, mr, ok := a.loadMR(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) && !a.canReporterWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	row, ok := a.loadMRReview(c, mr)
	if !ok {
		return
	}
	if row.ParentID != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "só reviews de topo podem ser reabertos"})
		return
	}
	if !row.Resolved {
		c.JSON(http.StatusOK, a.mrReviewJSON(row, ""))
		return
	}
	row.Resolved = false
	row.ResolvedByID = nil
	row.ResolvedAt = nil
	if err := a.Store.DB.Model(&row).Select("resolved", "resolved_by_id", "resolved_at").Updates(map[string]any{
		"resolved": false, "resolved_by_id": nil, "resolved_at": nil,
	}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, a.mrReviewJSON(row, ""))
}

func (a *App) mrReviewReactionsByReview(reviewIDs []uint, viewerID uint) map[uint][]gin.H {
	out := map[uint][]gin.H{}
	if len(reviewIDs) == 0 {
		return out
	}
	var rows []store.MergeRequestReviewReaction
	_ = a.Store.DB.Where("review_id IN ?", reviewIDs).Find(&rows).Error
	type agg struct {
		count int
		me    bool
	}
	byReview := map[uint]map[string]*agg{}
	for _, r := range rows {
		m := byReview[r.ReviewID]
		if m == nil {
			m = map[string]*agg{}
			byReview[r.ReviewID] = m
		}
		a := m[r.Emoji]
		if a == nil {
			a = &agg{}
			m[r.Emoji] = a
		}
		a.count++
		if r.UserID == viewerID {
			a.me = true
		}
	}
	order := []string{"👍", "👎", "😄", "🎉", "😕", "❤️", "🚀", "👀"}
	for rid, m := range byReview {
		list := make([]gin.H, 0, len(m))
		seen := map[string]struct{}{}
		for _, e := range order {
			if a, ok := m[e]; ok {
				list = append(list, gin.H{"emoji": e, "count": a.count, "me": a.me})
				seen[e] = struct{}{}
			}
		}
		for e, a := range m {
			if _, ok := seen[e]; ok {
				continue
			}
			list = append(list, gin.H{"emoji": e, "count": a.count, "me": a.me})
		}
		out[rid] = list
	}
	return out
}

func (a *App) handleToggleMRReviewReaction(c *gin.Context) {
	proj, user, mr, ok := a.loadMR(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) && !a.canReporterWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	row, ok := a.loadMRReview(c, mr)
	if !ok {
		return
	}
	var req struct {
		Emoji string `json:"emoji"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	emoji, okEmoji := normalizeMRReviewEmoji(req.Emoji)
	if !okEmoji {
		c.JSON(http.StatusBadRequest, gin.H{"error": "emoji inválido"})
		return
	}
	var existing store.MergeRequestReviewReaction
	err := a.Store.DB.Where("review_id = ? AND user_id = ? AND emoji = ?", row.ID, user.ID, emoji).First(&existing).Error
	if err == nil {
		_ = a.Store.DB.Delete(&existing).Error
		c.JSON(http.StatusOK, gin.H{"emoji": emoji, "removed": true, "reactions": a.mrReviewReactionsByReview([]uint{row.ID}, user.ID)[row.ID]})
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	rec := store.MergeRequestReviewReaction{ReviewID: row.ID, UserID: user.ID, Emoji: emoji}
	if err := a.Store.DB.Create(&rec).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"emoji": emoji, "removed": false, "reactions": a.mrReviewReactionsByReview([]uint{row.ID}, user.ID)[row.ID]})
}

func (a *App) handleDeleteMRReviewReaction(c *gin.Context) {
	proj, user, mr, ok := a.loadMR(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) && !a.canReporterWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	row, ok := a.loadMRReview(c, mr)
	if !ok {
		return
	}
	emoji, okEmoji := normalizeMRReviewEmoji(c.Query("emoji"))
	if !okEmoji {
		c.JSON(http.StatusBadRequest, gin.H{"error": "emoji inválido"})
		return
	}
	res := a.Store.DB.Where("review_id = ? AND user_id = ? AND emoji = ?", row.ID, user.ID, emoji).
		Delete(&store.MergeRequestReviewReaction{})
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"emoji": emoji, "removed": true, "reactions": a.mrReviewReactionsByReview([]uint{row.ID}, user.ID)[row.ID]})
}

func (a *App) mrReviewJSON(r store.MergeRequestReview, resolvedByFallback string) gin.H {
	name := ""
	var u store.User
	if a.Store.DB.First(&u, r.AuthorID).Error == nil {
		name = u.Username
	}
	out := gin.H{
		"id": r.ID, "author": name, "state": r.State, "body": r.Body, "created_at": r.CreatedAt,
		"resolved": r.Resolved,
	}
	if r.ParentID != nil {
		out["parent_id"] = *r.ParentID
	}
	if label := strings.TrimSpace(r.AgentLabel); label != "" {
		out["agent_label"] = label
	}
	if r.Resolved {
		if r.ResolvedByID != nil {
			var resolver store.User
			if a.Store.DB.First(&resolver, *r.ResolvedByID).Error == nil {
				out["resolved_by"] = resolver.Username
			} else if resolvedByFallback != "" {
				out["resolved_by"] = resolvedByFallback
			}
		} else if resolvedByFallback != "" {
			out["resolved_by"] = resolvedByFallback
		}
		if r.ResolvedAt != nil {
			out["resolved_at"] = *r.ResolvedAt
		}
	}
	return out
}

func reviewNote(st store.MRReviewState, body string) string {
	label := "comentou"
	switch st {
	case store.MRReviewApprove:
		label = "aprovou"
	case store.MRReviewRequestChanges:
		label = "pediu alterações"
	}
	if body == "" {
		return "Review: " + label
	}
	return "Review: " + label + " — " + body
}

func (a *App) insertMergeRequest(proj store.Project, user store.User, title, desc, source, target string) (store.MergeRequest, error) {
	var mr store.MergeRequest
	err := a.Store.DB.Transaction(func(tx *gorm.DB) error {
		var last store.MergeRequest
		number := uint(1)
		if err := tx.Where("project_id = ?", proj.ID).Order("number desc").First(&last).Error; err == nil {
			number = last.Number + 1
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		thID, postID, err := a.createProjectThread(tx, proj, user, store.ThreadKindMR,
			fmt.Sprintf("#%d %s", number, title),
			fmt.Sprintf("Pull request #%d opened: %s → %s", number, source, target),
			fmt.Sprintf("Pull request #%d: %s (%s → %s)", number, title, source, target))
		if err != nil {
			return err
		}
		mr = store.MergeRequest{
			ProjectID:    proj.ID,
			Number:       number,
			Title:        title,
			Description:  desc,
			SourceBranch: source,
			TargetBranch: target,
			AuthorID:     user.ID,
			Status:       store.MROpen,
			Labels:       []string{},
			AssigneeIDs:  store.FlexUintIDs{},
			ReviewerIDs:  store.FlexUintIDs{},
			ThreadID:     thID,
			SocialPostID: &postID,
		}
		return tx.Create(&mr).Error
	})
	return mr, err
}

func truncateRunes(s string, n int) string {
	if n <= 1 || utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

func (a *App) mrChecksStatus(proj store.Project, mr store.MergeRequest) string {
	var job store.CiJob
	err := a.Store.DB.Where("project_id = ? AND merge_request_number = ?", proj.ID, mr.Number).
		Order("number desc").First(&job).Error
	if err != nil {
		return "none"
	}
	switch job.Status {
	case store.CiFailed, store.CiCanceled:
		return "failed"
	case store.CiSuccess:
		return "success"
	default:
		return "pending"
	}
}

func (a *App) linkedIssuesJSON(proj store.Project, numbers []uint) []linkedIssueJSON {
	if len(numbers) == 0 {
		return nil
	}
	out := make([]linkedIssueJSON, 0, len(numbers))
	for _, n := range numbers {
		var issue store.Issue
		if a.Store.DB.Where("project_id = ? AND number = ?", proj.ID, n).First(&issue).Error != nil {
			continue
		}
		out = append(out, linkedIssueJSON{
			Number: issue.Number,
			Title:  issue.Title,
			Status: string(issue.Status),
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (a *App) closeLinkedIssues(proj store.Project, user store.User, numbers []uint) {
	if len(numbers) == 0 {
		return
	}
	now := time.Now()
	uid := user.ID
	for _, n := range numbers {
		var issue store.Issue
		if a.Store.DB.Where("project_id = ? AND number = ? AND status = ?", proj.ID, n, store.IssueOpen).First(&issue).Error != nil {
			continue
		}
		_ = a.Store.DB.Model(&issue).Updates(map[string]any{
			"status":       store.IssueClosed,
			"closed_at":    now,
			"closed_by_id": uid,
		}).Error
		issue.Status = store.IssueClosed
		issue.ClosedAt = &now
		issue.ClosedByID = &uid
		a.applyIssueClosed(proj, issue)
	}
}
