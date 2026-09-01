package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// Compat GraphQL mínimo (Fase 69.4) para release-please / Octokit via
// GITHUB_GRAPHQL_URL → POST /api/graphql (alias /graphql).

var (
	reMergePRNumber = regexp.MustCompile(`(?i)Merge pull request #(\d+)\b`)
	reInlineOwner   = regexp.MustCompile(`(?i)repository\s*\(\s*owner\s*:\s*"([^"]+)"\s*,\s*name\s*:\s*"([^"]+)"\s*\)`)
)

func (a *App) mountGitHubGraphQL(g *gin.RouterGroup) {
	g.POST("/graphql", a.handleGitHubGraphQL)
}

func (a *App) handleGitHubGraphQL(c *gin.Context) {
	var user store.User
	if err := a.Store.DB.First(&user, callerUserID(c)).Error; err != nil {
		ghGraphQLError(c, http.StatusUnauthorized, "Bad credentials")
		return
	}
	var req struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Query) == "" {
		ghGraphQLError(c, http.StatusBadRequest, "Invalid request")
		return
	}
	if req.Variables == nil {
		req.Variables = map[string]any{}
	}
	owner, name := ghGraphQLOwnerRepo(req.Query, req.Variables)
	if owner == "" || name == "" {
		ghGraphQLError(c, http.StatusBadRequest, "repository owner and name are required")
		return
	}
	proj, found := a.findProject(owner, name)
	if !found || !a.canGitRead(user, proj) {
		// GitHub devolve repository: null sem erro fatal em alguns casos;
		// release-please trata null.ref / null.pullRequests.
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"repository": nil}})
		return
	}

	q := req.Query
	switch {
	case strings.Contains(q, "releases("):
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"repository": a.ghGQLReleases(proj, req.Variables)}})
	case strings.Contains(q, "pullRequests("):
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"repository": a.ghGQLPullRequests(proj, req.Variables)}})
	case strings.Contains(q, "history("):
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"repository": a.ghGQLCommitHistory(proj, req.Variables)}})
	case strings.Contains(q, "discussions("):
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"repository": a.ghGQLDiscussions(proj, req.Variables)}})
	default:
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"repository": a.ghGQLRepositoryShell(proj, req.Variables)}})
	}
}

func ghGraphQLError(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"errors": []gin.H{{"message": msg}}})
}

func ghGraphQLOwnerRepo(query string, vars map[string]any) (owner, name string) {
	owner = ghVarString(vars, "owner")
	name = ghVarString(vars, "repo")
	if name == "" {
		name = ghVarString(vars, "name")
	}
	if owner != "" && name != "" {
		return forge.NormalizeSlug(owner), forge.NormalizeSlug(name)
	}
	if m := reInlineOwner.FindStringSubmatch(query); len(m) == 3 {
		return forge.NormalizeSlug(m[1]), forge.NormalizeSlug(m[2])
	}
	return "", ""
}

func ghVarString(vars map[string]any, key string) string {
	v, ok := vars[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case float64:
		return strconv.FormatInt(int64(t), 10)
	default:
		b, _ := json.Marshal(t)
		return strings.Trim(string(b), `"`)
	}
}

func ghVarInt(vars map[string]any, key string, def int) int {
	v, ok := vars[key]
	if !ok || v == nil {
		return def
	}
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(t))
		if err == nil {
			return n
		}
	}
	return def
}

func ghVarStates(vars map[string]any) []string {
	v, ok := vars["states"]
	if !ok || v == nil {
		return []string{"MERGED"}
	}
	switch t := v.(type) {
	case string:
		s := strings.ToUpper(strings.TrimSpace(t))
		if s == "" {
			return []string{"MERGED"}
		}
		return []string{s}
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			s := strings.ToUpper(strings.TrimSpace(ghVarString(map[string]any{"v": x}, "v")))
			if s != "" {
				out = append(out, s)
			}
		}
		if len(out) == 0 {
			return []string{"MERGED"}
		}
		return out
	default:
		return []string{"MERGED"}
	}
}

func ghDecodeCursor(cur string) string {
	cur = strings.TrimSpace(cur)
	if cur == "" {
		return ""
	}
	if raw, err := base64.StdEncoding.DecodeString(cur); err == nil {
		s := strings.TrimSpace(string(raw))
		if s != "" {
			return s
		}
	}
	return cur
}

func ghEncodeCursor(s string) string {
	if s == "" {
		return ""
	}
	return base64.StdEncoding.EncodeToString([]byte(s))
}

func (a *App) ghGQLRepositoryShell(proj store.Project, vars map[string]any) gin.H {
	def := a.ghDefaultBranch(proj)
	out := gin.H{
		"name": proj.Slug,
		"owner": gin.H{
			"login": a.projectOrgSlug(proj),
		},
		"defaultBranchRef": gin.H{"name": def},
	}
	// Se pediram ref sem history (raro), incluir ref nulo/resolvido.
	if qn := strings.TrimSpace(ghVarString(vars, "targetBranch")); qn != "" {
		out["ref"] = a.ghGQLRef(proj, qn, vars)
	}
	return out
}

func (a *App) ghGQLCommitHistory(proj store.Project, vars map[string]any) gin.H {
	target := strings.TrimSpace(ghVarString(vars, "targetBranch"))
	if target == "" {
		target = a.ghDefaultBranch(proj)
	}
	return gin.H{
		"name":             proj.Slug,
		"defaultBranchRef": gin.H{"name": a.ghDefaultBranch(proj)},
		"ref":              a.ghGQLRef(proj, target, vars),
	}
}

func (a *App) ghGQLRef(proj store.Project, qualifiedName string, vars map[string]any) any {
	qn := strings.TrimSpace(qualifiedName)
	branch := strings.TrimPrefix(qn, "refs/heads/")
	branch = strings.TrimPrefix(branch, "refs/")
	if _, err := forge.RevParse(a.gitDir(), a.projectRepo(proj), branch); err != nil {
		return nil
	}
	first := ghVarInt(vars, "num", 10)
	after := ghDecodeCursor(ghVarString(vars, "cursor"))
	maxFiles := ghVarInt(vars, "maxFilesChanged", 100)
	commits, hasNext, err := forge.ListCommitHistory(a.gitDir(), a.projectRepo(proj), branch, after, first)
	if err != nil {
		return nil
	}
	nodes := make([]gin.H, 0, len(commits))
	for _, c := range commits {
		nodes = append(nodes, gin.H{
			"oid":     c.SHA,
			"sha":     c.SHA, // alias no query release-please: sha: oid
			"message": c.Message,
			"author": gin.H{
				"name":  c.AuthorName,
				"email": c.AuthorEmail,
				"user":  gin.H{"login": c.AuthorName},
			},
			"associatedPullRequests": gin.H{
				"nodes": a.ghGQLAssociatedPRs(proj, c, maxFiles),
			},
		})
	}
	endCursor := ""
	if len(commits) > 0 {
		endCursor = ghEncodeCursor(commits[len(commits)-1].SHA)
	}
	return gin.H{
		"name": qn,
		"target": gin.H{
			"history": gin.H{
				"nodes": nodes,
				"pageInfo": gin.H{
					"hasNextPage": hasNext,
					"endCursor":   endCursor,
				},
			},
		},
	}
}

func (a *App) ghGQLAssociatedPRs(proj store.Project, commit forge.CommitDetail, maxFiles int) []gin.H {
	var mrs []store.MergeRequest
	num := uint(0)
	if m := reMergePRNumber.FindStringSubmatch(commit.Message); len(m) == 2 {
		if n, err := strconv.ParseUint(m[1], 10, 64); err == nil {
			num = uint(n)
		}
	}
	if num > 0 {
		var mr store.MergeRequest
		if err := a.Store.DB.Where("project_id = ? AND number = ?", proj.ID, num).First(&mr).Error; err == nil {
			mrs = append(mrs, mr)
		}
	}
	// Também: PRs mergeadas cujo merge commit == este SHA
	var merged []store.MergeRequest
	_ = a.Store.DB.Where("project_id = ? AND status = ?", proj.ID, store.MRMerged).
		Order("number desc").Limit(50).Find(&merged).Error
	for _, mr := range merged {
		if num > 0 && mr.Number == num {
			continue
		}
		oid, err := forge.FindMergeCommitByPRNumber(a.gitDir(), a.projectRepo(proj), mr.TargetBranch, mr.Number)
		if err == nil && oid == commit.SHA {
			mrs = append(mrs, mr)
		}
	}
	out := make([]gin.H, 0, len(mrs))
	for _, mr := range mrs {
		out = append(out, a.ghGQLPullNode(proj, mr, maxFiles))
		if len(out) >= 10 {
			break
		}
	}
	return out
}

func ghGQLPullState(st store.MergeRequestStatus) string {
	switch st {
	case store.MROpen:
		return "OPEN"
	case store.MRMerged:
		return "MERGED"
	default:
		return "CLOSED"
	}
}

func (a *App) ghGQLPullNode(proj store.Project, mr store.MergeRequest, maxFiles int) gin.H {
	labels := make([]gin.H, 0, len(mr.Labels))
	for _, n := range mr.Labels {
		labels = append(labels, gin.H{"name": n})
	}
	var mergeOID any
	if mr.Status == store.MRMerged {
		if oid, err := forge.FindMergeCommitByPRNumber(a.gitDir(), a.projectRepo(proj), mr.TargetBranch, mr.Number); err == nil {
			mergeOID = gin.H{"oid": oid}
		}
	}
	files, hasMore := a.ghGQLPRFiles(proj, mr, maxFiles)
	fileNodes := make([]gin.H, 0, len(files))
	for _, p := range files {
		fileNodes = append(fileNodes, gin.H{"path": p})
	}
	node := gin.H{
		"number":      mr.Number,
		"title":       mr.Title,
		"body":        mr.Description,
		"baseRefName": mr.TargetBranch,
		"headRefName": mr.SourceBranch,
		"state":       ghGQLPullState(mr.Status),
		"merged":      mr.Status == store.MRMerged,
		"labels":      gin.H{"nodes": labels},
		"mergeCommit": mergeOID,
		"files": gin.H{
			"nodes": fileNodes,
			"pageInfo": gin.H{
				"endCursor":   "",
				"hasNextPage": hasMore,
			},
		},
	}
	if mr.Status == store.MRMerged && mr.MergedAt != nil {
		node["mergedAt"] = mr.MergedAt.UTC().Format(time.RFC3339)
	}
	return node
}

func (a *App) ghGQLPRFiles(proj store.Project, mr store.MergeRequest, limit int) ([]string, bool) {
	if limit <= 0 {
		limit = 64
	}
	repo := a.projectRepo(proj)
	root := a.gitDir()
	if mr.Status == store.MRMerged {
		if oid, err := forge.FindMergeCommitByPRNumber(root, repo, mr.TargetBranch, mr.Number); err == nil {
			files, err := forge.CommitChangedFiles(root, repo, oid, limit+1)
			if err == nil {
				more := len(files) > limit
				if more {
					files = files[:limit]
				}
				return files, more
			}
		}
	}
	files, err := forge.DiffNameOnly(root, repo, mr.TargetBranch, mr.SourceBranch, limit+1)
	if err != nil {
		return nil, false
	}
	more := len(files) > limit
	if more {
		files = files[:limit]
	}
	return files, more
}

func (a *App) ghGQLPullRequests(proj store.Project, vars map[string]any) gin.H {
	target := strings.TrimSpace(ghVarString(vars, "targetBranch"))
	if target == "" {
		target = a.ghDefaultBranch(proj)
	}
	first := ghVarInt(vars, "num", 25)
	if first > 50 {
		first = 50
	}
	maxFiles := ghVarInt(vars, "maxFilesChanged", 64)
	states := ghVarStates(vars)
	afterNum := uint(0)
	if cur := ghDecodeCursor(ghVarString(vars, "cursor")); cur != "" {
		if n, err := strconv.ParseUint(cur, 10, 64); err == nil {
			afterNum = uint(n)
		}
	}

	q := a.Store.DB.Where("project_id = ? AND target_branch = ?", proj.ID, target)
	want := map[string]bool{}
	for _, s := range states {
		want[s] = true
	}
	var statusFilter []store.MergeRequestStatus
	if want["OPEN"] {
		statusFilter = append(statusFilter, store.MROpen)
	}
	if want["MERGED"] {
		statusFilter = append(statusFilter, store.MRMerged)
	}
	if want["CLOSED"] {
		statusFilter = append(statusFilter, store.MRClosed)
	}
	if len(statusFilter) == 0 {
		statusFilter = []store.MergeRequestStatus{store.MRMerged}
	}
	q = q.Where("status IN ?", statusFilter)
	if afterNum > 0 {
		// orderBy CREATED_AT DESC → cursor = number da última página
		q = q.Where("number < ?", afterNum)
	}
	var rows []store.MergeRequest
	if err := q.Order("number desc").Limit(first + 1).Find(&rows).Error; err != nil {
		return gin.H{"pullRequests": gin.H{"nodes": []gin.H{}, "pageInfo": gin.H{"hasNextPage": false, "endCursor": ""}}}
	}
	hasNext := len(rows) > first
	if hasNext {
		rows = rows[:first]
	}
	nodes := make([]gin.H, 0, len(rows))
	for _, mr := range rows {
		nodes = append(nodes, a.ghGQLPullNode(proj, mr, maxFiles))
	}
	endCursor := ""
	if len(rows) > 0 {
		endCursor = ghEncodeCursor(strconv.FormatUint(uint64(rows[len(rows)-1].Number), 10))
	}
	return gin.H{
		"pullRequests": gin.H{
			"nodes": nodes,
			"pageInfo": gin.H{
				"hasNextPage": hasNext,
				"endCursor":   endCursor,
			},
		},
	}
}

func (a *App) ghGQLReleases(proj store.Project, vars map[string]any) gin.H {
	first := ghVarInt(vars, "num", 25)
	if first > 50 {
		first = 50
	}
	afterName := ghDecodeCursor(ghVarString(vars, "cursor"))
	tags, err := forge.ListTags(a.gitDir(), a.projectRepo(proj))
	if err != nil {
		tags = nil
	}
	// Tags mais recentes primeiro (for-each-ref costuma ser alfabético — reordenar por commit date seria ideal;
	// para o subset release-please, lista invertida aproximada).
	for i, j := 0, len(tags)-1; i < j; i, j = i+1, j-1 {
		tags[i], tags[j] = tags[j], tags[i]
	}
	start := 0
	if afterName != "" {
		for i, t := range tags {
			if t == afterName {
				start = i + 1
				break
			}
		}
	}
	nodes := make([]gin.H, 0, first)
	i := start
	for i < len(tags) && len(nodes) < first {
		name := tags[i]
		i++
		oid, err := forge.RevParseTag(a.gitDir(), a.projectRepo(proj), name)
		if err != nil || oid == "" {
			continue
		}
		nodes = append(nodes, gin.H{
			"name":        name,
			"tag":         gin.H{"name": name},
			"tagCommit":   gin.H{"oid": oid},
			"url":         a.ghHTMLURL(proj, "releases/tag/"+name),
			"description": "",
			"isDraft":     false,
		})
	}
	hasNext := i < len(tags)
	endCursor := ""
	if len(nodes) > 0 {
		tagName, _ := nodes[len(nodes)-1]["tag"].(gin.H)
		if tagName != nil {
			if n, ok := tagName["name"].(string); ok {
				endCursor = ghEncodeCursor(n)
			}
		}
	}
	return gin.H{
		"releases": gin.H{
			"nodes": nodes,
			"pageInfo": gin.H{
				"hasNextPage": hasNext,
				"endCursor":   endCursor,
			},
		},
	}
}

func (a *App) ghGQLDiscussions(proj store.Project, vars map[string]any) gin.H {
	first := ghVarInt(vars, "first", 25)
	if first <= 0 {
		first = 25
	}
	if first > 100 {
		first = 100
	}
	var rows []store.Discussion
	q := a.Store.DB.Where("project_id = ?", proj.ID).Order("pinned desc, updated_at desc").Limit(first + 1)
	if after := ghDecodeCursor(ghVarString(vars, "after")); after != "" {
		q = q.Where("number < ?", after)
	}
	_ = q.Find(&rows).Error
	hasNext := len(rows) > first
	if hasNext {
		rows = rows[:first]
	}
	nodes := make([]gin.H, 0, len(rows))
	for _, d := range rows {
		nodes = append(nodes, gin.H{
			"number":      d.Number,
			"title":       d.Title,
			"body":        d.Body,
			"category":    gin.H{"name": d.Category},
			"url":         a.ghHTMLURL(proj, fmt.Sprintf("discussions/%d", d.Number)),
			"createdAt":   d.CreatedAt.UTC().Format(time.RFC3339),
			"updatedAt":   d.UpdatedAt.UTC().Format(time.RFC3339),
			"isAnswered":  d.AnswerMessageID != nil && *d.AnswerMessageID > 0,
			"upvoteCount": a.discussionVoteCount(proj, d.Number),
		})
	}
	endCursor := ""
	if len(rows) > 0 {
		endCursor = ghEncodeCursor(strconv.FormatUint(uint64(rows[len(rows)-1].Number), 10))
	}
	return gin.H{
		"discussions": gin.H{
			"nodes": nodes,
			"pageInfo": gin.H{
				"hasNextPage": hasNext,
				"endCursor":   endCursor,
			},
		},
	}
}
