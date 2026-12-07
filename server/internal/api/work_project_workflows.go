package api

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// Built-in project workflows (GitHub Projects parity + XGIT extras). Docs:
// https://docs.github.com/en/issues/planning-and-tracking-with-projects/automating-your-project/using-the-built-in-automations
const (
	wfAutoAddSubIssues = "auto_add_sub_issues"
	wfAutoArchive      = "auto_archive"
	wfAutoCloseIssue   = "auto_close_issue"
	wfItemAdded        = "item_added"
	wfItemClosed       = "item_closed"
	wfPRLinked         = "pr_linked"
	wfPRMerged         = "pr_merged"
	wfAutoAdd          = "auto_add"
	wfItemAssigned     = "item_assigned"
	wfBranchStarted    = "branch_started"
	wfItemReopened     = "item_reopened"
	wfCodeChanges      = "code_changes_requested"
	wfCodeApproved     = "code_review_approved"
)

var issueBranchRe = regexp.MustCompile(`(?i)^(?:feat|fix|chore|docs|security|hotfix|refactor|perf|test|build|ci)/(?:issue-)?(\d+)(?:[-_/]|$)`)

func defaultWorkWorkflows() []store.WorkProjectWorkflow {
	return []store.WorkProjectWorkflow{
		{ID: wfAutoAddSubIssues, Enabled: true},
		{ID: wfAutoArchive, Enabled: true, Filter: "is:issue is:closed updated:<@today-2w"},
		{ID: wfAutoCloseIssue, Enabled: true, Column: "Done"},
		{ID: wfItemAdded, Enabled: true, Column: "Todo", Kinds: []string{"issue", "pull_request"}},
		{ID: wfItemClosed, Enabled: true, Column: "Done", Kinds: []string{"issue", "pull_request"}},
		{ID: wfPRLinked, Enabled: true, Column: "In Progress"},
		{ID: wfPRMerged, Enabled: true, Column: "Done"},
		{ID: wfAutoAdd, Enabled: true},
		{ID: wfItemAssigned, Enabled: true, Column: "In Progress"},
		{ID: wfBranchStarted, Enabled: true, Column: "In Progress"},
		{ID: wfItemReopened, Enabled: false, Column: "Todo"},
		{ID: wfCodeChanges, Enabled: false, Column: "In Progress"},
		{ID: wfCodeApproved, Enabled: false, Column: "In Progress"},
	}
}

func ensureWorkWorkflows(wp *store.WorkProject) bool {
	if wp == nil {
		return false
	}
	defs := defaultWorkWorkflows()
	if len(wp.Workflows) == 0 {
		wp.Workflows = defs
		return true
	}
	have := make(map[string]store.WorkProjectWorkflow, len(wp.Workflows))
	for _, w := range wp.Workflows {
		id := strings.TrimSpace(w.ID)
		if id == "" {
			continue
		}
		have[id] = w
	}
	changed := false
	next := make([]store.WorkProjectWorkflow, 0, len(defs))
	for _, def := range defs {
		if cur, ok := have[def.ID]; ok {
			next = append(next, cur)
			continue
		}
		next = append(next, def)
		changed = true
	}
	if !changed && len(next) == len(wp.Workflows) {
		return false
	}
	wp.Workflows = next
	return true
}

func findWorkWorkflow(wp store.WorkProject, id string) (store.WorkProjectWorkflow, bool) {
	for _, w := range wp.Workflows {
		if w.ID == id {
			return w, true
		}
	}
	return store.WorkProjectWorkflow{}, false
}

func workWorkflowEnabled(wp store.WorkProject, id string) bool {
	w, ok := findWorkWorkflow(wp, id)
	return ok && w.Enabled
}

func workflowTargetColumn(wp store.WorkProject, id string) (string, bool) {
	w, ok := findWorkWorkflow(wp, id)
	if !ok || !w.Enabled {
		return "", false
	}
	if col, okCol := matchColumn(wp.Columns, w.Column); okCol {
		return col, true
	}
	if w.Column == "" {
		return matchColumn(wp.Columns, "")
	}
	return "", false
}

func workflowDoneColumn(wp store.WorkProject) string {
	if col, ok := workflowTargetColumn(wp, wfItemClosed); ok {
		return col
	}
	if col, ok := workflowTargetColumn(wp, wfPRMerged); ok {
		return col
	}
	for i := len(wp.Columns) - 1; i >= 0; i-- {
		name := strings.ToLower(strings.TrimSpace(wp.Columns[i]))
		if name == "done" || name == "shipped" {
			return wp.Columns[i]
		}
	}
	return ""
}

func workflowKindAllowed(w store.WorkProjectWorkflow, kind string) bool {
	if len(w.Kinds) == 0 {
		return true
	}
	for _, k := range w.Kinds {
		if strings.EqualFold(strings.TrimSpace(k), kind) {
			return true
		}
	}
	return false
}

func applyWorkflowsPatch(wp *store.WorkProject, incoming []store.WorkProjectWorkflow) string {
	ensureWorkWorkflows(wp)
	known := make(map[string]struct{}, len(defaultWorkWorkflows()))
	for _, d := range defaultWorkWorkflows() {
		known[d.ID] = struct{}{}
	}
	byID := make(map[string]store.WorkProjectWorkflow, len(wp.Workflows))
	for _, w := range wp.Workflows {
		byID[w.ID] = w
	}
	for _, in := range incoming {
		id := strings.TrimSpace(in.ID)
		if id == "" {
			continue
		}
		if _, ok := known[id]; !ok {
			return "workflow desconhecido"
		}
		cur := byID[id]
		cur.ID = id
		cur.Enabled = in.Enabled
		if col := strings.TrimSpace(in.Column); col != "" {
			matched, ok := matchColumn(wp.Columns, col)
			if !ok {
				return "coluna inválida"
			}
			cur.Column = matched
		}
		if in.Filter != "" {
			cur.Filter = strings.TrimSpace(in.Filter)
		}
		if in.Kinds != nil {
			cur.Kinds = in.Kinds
		}
		byID[id] = cur
	}
	next := make([]store.WorkProjectWorkflow, 0, len(known))
	for _, d := range defaultWorkWorkflows() {
		if w, ok := byID[d.ID]; ok {
			next = append(next, w)
		}
	}
	wp.Workflows = next
	return ""
}

func (a *App) persistWorkWorkflows(wp *store.WorkProject) {
	if wp == nil || wp.ID == 0 {
		return
	}
	if !ensureWorkWorkflows(wp) {
		return
	}
	_ = a.Store.DB.Model(wp).Update("workflows", wp.Workflows).Error
}

func (a *App) hydrateWorkProject(proj store.Project, wp *store.WorkProject) {
	if wp == nil {
		return
	}
	a.persistWorkWorkflows(wp)
	if proj.ID == 0 {
		return
	}
	a.syncWorkProjectFromRepo(proj, *wp)
	a.backfillSubIssues(proj, *wp)
	a.applyAutoArchive(proj, *wp)
}

func (a *App) repoOpenWorkProjects(proj store.Project) []store.WorkProject {
	var rows []store.WorkProject
	_ = a.Store.DB.Where("project_id = ? AND status = ?", proj.ID, store.WorkProjectOpen).Find(&rows).Error
	for i := range rows {
		a.persistWorkWorkflows(&rows[i])
	}
	return rows
}

func (a *App) applyIssueOpened(proj store.Project, user store.User, issue store.Issue) {
	if issue.Restricted {
		return
	}
	for _, wp := range a.repoOpenWorkProjects(proj) {
		if workWorkflowEnabled(wp, wfAutoAdd) {
			a.ensureIssueOnBoard(proj, wp, issue, user.ID)
		}
	}
	a.applyAutoAddSubIssues(proj, user, issue)
	if len(issue.AssigneeIDs) > 0 {
		a.applyIssueAssigned(proj, issue, user.Username)
	}
}

func (a *App) applyAutoAddSubIssues(proj store.Project, user store.User, issue store.Issue) {
	if issue.ParentIssueNumber == nil || *issue.ParentIssueNumber == 0 {
		return
	}
	parent := *issue.ParentIssueNumber
	var items []store.WorkItem
	_ = a.Store.DB.Where("issue_number = ?", parent).Find(&items).Error
	seen := make(map[uint]struct{})
	for _, it := range items {
		if _, ok := seen[it.WorkProjectID]; ok {
			continue
		}
		seen[it.WorkProjectID] = struct{}{}
		var wp store.WorkProject
		if a.Store.DB.First(&wp, it.WorkProjectID).Error != nil {
			continue
		}
		if wp.ProjectID != proj.ID || wp.Status != store.WorkProjectOpen {
			continue
		}
		ensureWorkWorkflows(&wp)
		if !workWorkflowEnabled(wp, wfAutoAddSubIssues) {
			continue
		}
		a.ensureIssueOnBoard(proj, wp, issue, user.ID)
	}
}

func (a *App) backfillSubIssues(proj store.Project, wp store.WorkProject) {
	if !workWorkflowEnabled(wp, wfAutoAddSubIssues) {
		return
	}
	var items []store.WorkItem
	_ = a.Store.DB.Where("work_project_id = ? AND issue_number IS NOT NULL AND archived_at IS NULL", wp.ID).Find(&items).Error
	if len(items) == 0 {
		return
	}
	parents := make([]uint, 0, len(items))
	for _, it := range items {
		if it.IssueNumber != nil {
			parents = append(parents, *it.IssueNumber)
		}
	}
	var kids []store.Issue
	_ = a.Store.DB.Where("project_id = ? AND parent_issue_number IN ? AND restricted = ?", proj.ID, parents, false).Find(&kids).Error
	for _, kid := range kids {
		a.ensureIssueOnBoard(proj, wp, kid, wp.AuthorID)
	}
}

func (a *App) ensureIssueOnBoard(proj store.Project, wp store.WorkProject, issue store.Issue, authorID uint) {
	if issue.Restricted || wp.Status != store.WorkProjectOpen {
		return
	}
	var n int64
	_ = a.Store.DB.Model(&store.WorkItem{}).Where("work_project_id = ? AND issue_number = ?", wp.ID, issue.Number).Count(&n).Error
	if n > 0 {
		return
	}
	col, ok := workflowTargetColumn(wp, wfItemAdded)
	if !ok {
		col, ok = matchColumn(wp.Columns, "")
		if !ok {
			return
		}
	}
	pos := nextWorkItemPosition(a, wp.ID, col)
	item := store.WorkItem{
		WorkProjectID: wp.ID,
		IssueNumber:   uintPtr(issue.Number),
		Title:         issue.Title,
		Column:        col,
		Position:      pos,
		AuthorID:      authorID,
	}
	_ = a.Store.DB.Create(&item).Error
}

func (a *App) ensureMROnBoard(proj store.Project, wp store.WorkProject, mr store.MergeRequest, authorID uint) {
	if wp.Status != store.WorkProjectOpen {
		return
	}
	w, ok := findWorkWorkflow(wp, wfItemAdded)
	if !ok || !w.Enabled || !workflowKindAllowed(w, "pull_request") {
		return
	}
	var n int64
	_ = a.Store.DB.Model(&store.WorkItem{}).Where("work_project_id = ? AND mr_number = ?", wp.ID, mr.Number).Count(&n).Error
	if n > 0 {
		return
	}
	col, okCol := workflowTargetColumn(wp, wfItemAdded)
	if !okCol {
		return
	}
	pos := nextWorkItemPosition(a, wp.ID, col)
	item := store.WorkItem{
		WorkProjectID: wp.ID,
		MRNumber:      uintPtr(mr.Number),
		Title:         mr.Title,
		Column:        col,
		Position:      pos,
		AuthorID:      authorID,
	}
	_ = a.Store.DB.Create(&item).Error
}

func nextWorkItemPosition(a *App, wpID uint, col string) int {
	var last store.WorkItem
	if err := a.Store.DB.Where("work_project_id = ? AND column = ?", wpID, col).Order("position desc").First(&last).Error; err == nil {
		return last.Position + 1
	}
	return 0
}

func uintPtr(n uint) *uint { return &n }

func (a *App) applyItemAdded(proj store.Project, wp store.WorkProject, item *store.WorkItem) {
	w, ok := findWorkWorkflow(wp, wfItemAdded)
	if !ok || !w.Enabled || item == nil {
		return
	}
	kind := ""
	if item.IssueNumber != nil {
		kind = "issue"
	} else if item.MRNumber != nil {
		kind = "pull_request"
	} else {
		return
	}
	if !workflowKindAllowed(w, kind) {
		return
	}
	col, okCol := workflowTargetColumn(wp, wfItemAdded)
	if !okCol {
		return
	}
	a.setWorkItemColumn(item, col)
	if item.IssueNumber != nil && workWorkflowEnabled(wp, wfAutoAddSubIssues) {
		var issue store.Issue
		if a.Store.DB.Where("project_id = ? AND number = ?", proj.ID, *item.IssueNumber).First(&issue).Error == nil {
			a.backfillSubIssues(proj, wp)
		}
	}
}

func (a *App) applyIssueClosed(proj store.Project, issue store.Issue) {
	a.moveIssueCards(proj, issue.Number, wfItemClosed, false)
}

func (a *App) applyIssueReopened(proj store.Project, issue store.Issue) {
	a.moveIssueCards(proj, issue.Number, wfItemReopened, false)
}

func (a *App) applyIssueAssigned(proj store.Project, issue store.Issue, triggerActor string) {
	if len(issue.AssigneeIDs) == 0 {
		return
	}
	a.moveIssueCards(proj, issue.Number, wfItemAssigned, true)
	a.maybeStartIssueAgentRuns(proj, issue, triggerActor)
}

func (a *App) applyPRLinked(proj store.Project, mr store.MergeRequest) {
	nums := linkedIssueNumsForMR(mr)
	for _, n := range nums {
		a.moveIssueCards(proj, n, wfPRLinked, true)
	}
}

func (a *App) applyPRMerged(proj store.Project, mr store.MergeRequest) {
	a.moveMRCards(proj, mr.Number, wfPRMerged, false)
	for _, n := range linkedIssueNumsForMR(mr) {
		a.moveIssueCards(proj, n, wfPRMerged, false)
	}
}

func (a *App) applyPRClosed(proj store.Project, mr store.MergeRequest) {
	a.moveMRCards(proj, mr.Number, wfItemClosed, false)
}

func (a *App) applyCodeReview(proj store.Project, mr store.MergeRequest, state store.MRReviewState) {
	id := ""
	switch state {
	case store.MRReviewRequestChanges:
		id = wfCodeChanges
	case store.MRReviewApprove:
		id = wfCodeApproved
	default:
		return
	}
	a.moveMRCards(proj, mr.Number, id, true)
	for _, n := range linkedIssueNumsForMR(mr) {
		a.moveIssueCards(proj, n, id, true)
	}
}

func linkedIssueNumsForMR(mr store.MergeRequest) []uint {
	seen := map[uint]struct{}{}
	out := make([]uint, 0)
	add := func(n uint) {
		if n == 0 {
			return
		}
		if _, ok := seen[n]; ok {
			return
		}
		seen[n] = struct{}{}
		out = append(out, n)
	}
	for _, n := range forge.LinkedIssueNumbers(mr.Description) {
		add(n)
	}
	if n, ok := ParseIssueNumberFromBranch(mr.SourceBranch); ok {
		add(n)
	}
	return out
}

func (a *App) applyBranchStarted(proj store.Project, updates []forge.RefUpdate) {
	for _, u := range updates {
		if forge.IsZeroOID(u.NewHex) {
			continue
		}
		if !strings.HasPrefix(u.Ref, "refs/heads/") {
			continue
		}
		branch := strings.TrimPrefix(u.Ref, "refs/heads/")
		n, ok := ParseIssueNumberFromBranch(branch)
		if !ok {
			continue
		}
		a.moveIssueCards(proj, n, wfBranchStarted, true)
	}
}

func (a *App) applyAutoClose(proj store.Project, user store.User, wp store.WorkProject, item store.WorkItem) {
	col, ok := workflowTargetColumn(wp, wfAutoCloseIssue)
	if !ok || item.IssueNumber == nil || item.Column != col {
		return
	}
	var issue store.Issue
	if a.Store.DB.Where("project_id = ? AND number = ?", proj.ID, *item.IssueNumber).First(&issue).Error != nil {
		return
	}
	if issue.Status == store.IssueClosed {
		return
	}
	now := time.Now()
	uid := user.ID
	_ = a.Store.DB.Model(&issue).Updates(map[string]any{
		"status":       store.IssueClosed,
		"closed_at":    now,
		"closed_by_id": uid,
	}).Error
}

func (a *App) moveIssueCards(proj store.Project, issueNum uint, wfID string, skipIfDone bool) {
	if issueNum == 0 {
		return
	}
	var items []store.WorkItem
	_ = a.Store.DB.Where("issue_number = ?", issueNum).Find(&items).Error
	seen := make(map[uint]struct{})
	for i := range items {
		it := &items[i]
		if _, ok := seen[it.WorkProjectID]; ok {
			continue
		}
		seen[it.WorkProjectID] = struct{}{}
		var wp store.WorkProject
		if a.Store.DB.First(&wp, it.WorkProjectID).Error != nil {
			continue
		}
		if wp.ProjectID != proj.ID {
			continue
		}
		ensureWorkWorkflows(&wp)
		col, ok := workflowTargetColumn(wp, wfID)
		if !ok {
			continue
		}
		if skipIfDone && workflowDoneColumn(wp) != "" && it.Column == workflowDoneColumn(wp) {
			continue
		}
		a.setWorkItemColumn(it, col)
	}
}

func (a *App) moveMRCards(proj store.Project, mrNum uint, wfID string, skipIfDone bool) {
	if mrNum == 0 {
		return
	}
	var items []store.WorkItem
	_ = a.Store.DB.Where("mr_number = ?", mrNum).Find(&items).Error
	seen := make(map[uint]struct{})
	for i := range items {
		it := &items[i]
		if _, ok := seen[it.WorkProjectID]; ok {
			continue
		}
		seen[it.WorkProjectID] = struct{}{}
		var wp store.WorkProject
		if a.Store.DB.First(&wp, it.WorkProjectID).Error != nil {
			continue
		}
		if wp.ProjectID != proj.ID {
			continue
		}
		ensureWorkWorkflows(&wp)
		col, ok := workflowTargetColumn(wp, wfID)
		if !ok {
			continue
		}
		if skipIfDone && workflowDoneColumn(wp) != "" && it.Column == workflowDoneColumn(wp) {
			continue
		}
		a.setWorkItemColumn(it, col)
	}
}

func (a *App) setWorkItemColumn(item *store.WorkItem, column string) {
	if item == nil || column == "" || item.Column == column {
		return
	}
	item.Column = column
	_ = a.Store.DB.Model(item).Update("column", column).Error
}

func (a *App) syncWorkProjectFromRepo(proj store.Project, wp store.WorkProject) {
	var items []store.WorkItem
	_ = a.Store.DB.Where("work_project_id = ? AND archived_at IS NULL", wp.ID).Find(&items).Error
	if len(items) == 0 {
		return
	}
	issueNums := make([]uint, 0)
	mrNums := make([]uint, 0)
	for _, it := range items {
		if it.IssueNumber != nil {
			issueNums = append(issueNums, *it.IssueNumber)
		}
		if it.MRNumber != nil {
			mrNums = append(mrNums, *it.MRNumber)
		}
	}
	issuesByNum := map[uint]store.Issue{}
	if len(issueNums) > 0 {
		var issues []store.Issue
		_ = a.Store.DB.Where("project_id = ? AND number IN ?", proj.ID, issueNums).Find(&issues).Error
		for _, iss := range issues {
			issuesByNum[iss.Number] = iss
		}
	}
	mrsByNum := map[uint]store.MergeRequest{}
	if len(mrNums) > 0 {
		var mrs []store.MergeRequest
		_ = a.Store.DB.Where("project_id = ? AND number IN ?", proj.ID, mrNums).Find(&mrs).Error
		for _, mr := range mrs {
			mrsByNum[mr.Number] = mr
		}
	}
	closedCol, closedOK := workflowTargetColumn(wp, wfItemClosed)
	mergedCol, mergedOK := workflowTargetColumn(wp, wfPRMerged)
	for i := range items {
		it := &items[i]
		if it.IssueNumber != nil && closedOK {
			if iss, ok := issuesByNum[*it.IssueNumber]; ok && iss.Status == store.IssueClosed && it.Column != closedCol {
				a.setWorkItemColumn(it, closedCol)
			}
		}
		if it.MRNumber != nil {
			mr, ok := mrsByNum[*it.MRNumber]
			if !ok {
				continue
			}
			if mr.Status == store.MRMerged && mergedOK && it.Column != mergedCol {
				a.setWorkItemColumn(it, mergedCol)
			}
			if mr.Status == store.MRClosed && closedOK && it.Column != closedCol {
				w, _ := findWorkWorkflow(wp, wfItemClosed)
				if workflowKindAllowed(w, "pull_request") {
					a.setWorkItemColumn(it, closedCol)
				}
			}
		}
	}
}

func (a *App) applyAutoArchive(proj store.Project, wp store.WorkProject) {
	w, ok := findWorkWorkflow(wp, wfAutoArchive)
	if !ok || !w.Enabled {
		return
	}
	var items []store.WorkItem
	_ = a.Store.DB.Where("work_project_id = ? AND archived_at IS NULL AND issue_number IS NOT NULL", wp.ID).Find(&items).Error
	if len(items) == 0 {
		return
	}
	nums := make([]uint, 0, len(items))
	for _, it := range items {
		if it.IssueNumber != nil {
			nums = append(nums, *it.IssueNumber)
		}
	}
	var issues []store.Issue
	_ = a.Store.DB.Where("project_id = ? AND number IN ?", proj.ID, nums).Find(&issues).Error
	byNum := make(map[uint]store.Issue, len(issues))
	for _, iss := range issues {
		byNum[iss.Number] = iss
	}
	now := time.Now()
	for i := range items {
		it := &items[i]
		iss, okIss := byNum[*it.IssueNumber]
		if !okIss {
			continue
		}
		if !archiveFilterMatch(w.Filter, iss) {
			continue
		}
		it.ArchivedAt = &now
		_ = a.Store.DB.Model(it).Update("archived_at", now).Error
	}
}

func archiveFilterMatch(filter string, issue store.Issue) bool {
	tokens := strings.Fields(strings.ToLower(filter))
	if len(tokens) == 0 {
		return false
	}
	needIssue, needClosed := false, false
	var olderThan time.Duration
	for _, tok := range tokens {
		switch {
		case tok == "is:issue":
			needIssue = true
		case tok == "is:closed":
			needClosed = true
		case strings.HasPrefix(tok, "updated:<@today-"):
			olderThan = parseTodayOffset(strings.TrimPrefix(tok, "updated:<@today-"))
		}
	}
	if needIssue && issue.Number == 0 {
		return false
	}
	if needClosed && issue.Status != store.IssueClosed {
		return false
	}
	if olderThan > 0 {
		ref := issue.UpdatedAt
		if issue.ClosedAt != nil && issue.ClosedAt.After(ref) {
			ref = *issue.ClosedAt
		}
		if ref.IsZero() || time.Since(ref) < olderThan {
			return false
		}
	}
	return true
}

func parseTodayOffset(raw string) time.Duration {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return 0
	}
	mult := time.Hour * 24
	switch {
	case strings.HasSuffix(raw, "w"):
		mult = time.Hour * 24 * 7
		raw = strings.TrimSuffix(raw, "w")
	case strings.HasSuffix(raw, "d"):
		mult = time.Hour * 24
		raw = strings.TrimSuffix(raw, "d")
	default:
		return 0
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return 0
	}
	return time.Duration(n) * mult
}

// ParseIssueNumberFromBranch extracts #N from feat/110-slug (CONTRIBUTING).
func ParseIssueNumberFromBranch(branch string) (uint, bool) {
	branch = strings.TrimPrefix(strings.TrimSpace(branch), "refs/heads/")
	m := issueBranchRe.FindStringSubmatch(branch)
	if len(m) < 2 {
		return 0, false
	}
	n, err := strconv.ParseUint(m[1], 10, 32)
	if err != nil || n == 0 {
		return 0, false
	}
	return uint(n), true
}
