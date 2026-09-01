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

const (
	maxDiscussionPollOptions = 10
	minDiscussionPollOptions = 2
)

type discussionJSON struct {
	Number             uint                   `json:"number"`
	Title              string                 `json:"title"`
	Body               string                 `json:"body"`
	Category           string                 `json:"category"`
	Status             store.DiscussionStatus `json:"status"`
	AuthorID           uint                   `json:"author_id"`
	Author             string                 `json:"author"`
	ThreadID           uint                   `json:"thread_id"`
	RelatedIssueNumber *uint                  `json:"related_issue_number,omitempty"`
	RelatedIssueTitle  string                 `json:"related_issue_title,omitempty"`
	AnswerMessageID    *uint                  `json:"answer_message_id,omitempty"`
	Answered           bool                   `json:"answered,omitempty"`
	Pinned             bool                   `json:"pinned"`
	Locked             bool                   `json:"locked"`
	VoteCount          int                    `json:"vote_count"`
	UserVoted          bool                   `json:"user_voted,omitempty"`
	CommentCount       int                    `json:"comment_count,omitempty"`
	PollOptions        []discussionPollJSON   `json:"poll_options,omitempty"`
	UserPollOptionID   *uint                  `json:"user_poll_option_id,omitempty"`
	ClosedAt           *time.Time             `json:"closed_at,omitempty"`
	ClosedBy           string                 `json:"closed_by,omitempty"`
	CreatedAt          time.Time              `json:"created_at"`
	UpdatedAt          time.Time              `json:"updated_at"`
	CanUpdate          bool                   `json:"can_update,omitempty"`
	CanClose           bool                   `json:"can_close,omitempty"`
	CanReopen          bool                   `json:"can_reopen,omitempty"`
	CanPin             bool                   `json:"can_pin,omitempty"`
	CanLock            bool                   `json:"can_lock,omitempty"`
	CanMarkAnswer      bool                   `json:"can_mark_answer,omitempty"`
}

type discussionPollJSON struct {
	ID          uint   `json:"id"`
	Position    uint   `json:"position"`
	Label       string `json:"label"`
	VoteCount   int    `json:"vote_count"`
	VotePercent int    `json:"vote_percent,omitempty"`
}

type discussionCategoryJSON struct {
	Slug  string `json:"slug"`
	Label string `json:"label"`
	Emoji string `json:"emoji"`
}

var discussionCategoryMeta = []discussionCategoryJSON{
	{Slug: store.DiscussionCategoryGeneral, Label: "Discussão", Emoji: "💬"},
	{Slug: store.DiscussionCategoryIdeas, Label: "Ideias", Emoji: "💡"},
	{Slug: store.DiscussionCategoryQAndA, Label: "Perguntas e Respostas", Emoji: "❔"},
	{Slug: store.DiscussionCategoryShowAndTell, Label: "Mostre seu trabalho", Emoji: "🙌"},
	{Slug: store.DiscussionCategoryPoll, Label: "Polls", Emoji: "🗳️"},
}

type createDiscussionRequest struct {
	Title              string   `json:"title"`
	Body               string   `json:"body"`
	Category           string   `json:"category"`
	RelatedIssueNumber *uint    `json:"related_issue_number"`
	PollOptions        []string `json:"poll_options"`
}

type patchDiscussionRequest struct {
	Title              *string `json:"title"`
	Body               *string `json:"body"`
	Category           *string `json:"category"`
	Status             *string `json:"status"`
	RelatedIssueNumber *uint   `json:"related_issue_number"`
	Pinned             *bool   `json:"pinned"`
	Locked             *bool   `json:"locked"`
	ClearRelatedIssue  *bool   `json:"clear_related_issue"`
}

type createDiscussionCommentRequest struct {
	Body       string `json:"body"`
	AgentLabel string `json:"agent_label"`
}

func normalizeDiscussionAgentLabel(label string) (string, error) {
	label = strings.TrimSpace(label)
	if label == "" {
		return "", nil
	}
	if !strings.HasPrefix(label, "Cursor (") || !strings.HasSuffix(label, ")") {
		return "", fmt.Errorf("agent_label deve ser Cursor (<modelo>)")
	}
	if utf8.RuneCountInString(label) > 80 {
		return "", fmt.Errorf("agent_label longo demais")
	}
	return label, nil
}

type discussionCommentJSON struct {
	ID         uint      `json:"id"`
	Body       string    `json:"body"`
	AuthorID   uint      `json:"author_id"`
	Author     string    `json:"author"`
	AgentLabel string    `json:"agent_label,omitempty"`
	VoteCount  int       `json:"vote_count"`
	UserVoted  bool      `json:"user_voted,omitempty"`
	IsAnswer   bool      `json:"is_answer,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type pollVoteRequest struct {
	OptionID uint `json:"option_id"`
}

type markAnswerRequest struct {
	MessageID uint `json:"message_id"`
}

func discussionOpenBootstrapBody(number uint) string {
	return fmt.Sprintf("Discussion #%d aberta", number)
}

func (a *App) canManageDiscussion(user store.User, proj store.Project, disc store.Discussion) bool {
	if user.ID == disc.AuthorID {
		return true
	}
	return a.canMaintainerWrite(user, proj)
}

func (a *App) loadDiscussion(c *gin.Context) (store.Project, store.User, store.Discussion, bool) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return store.Project{}, store.User{}, store.Discussion{}, false
	}
	var n uint
	if _, err := parseUintParam(c, "n", &n); err != nil || n == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "discussion inválida"})
		return proj, user, store.Discussion{}, false
	}
	var disc store.Discussion
	if err := a.Store.DB.Where("project_id = ? AND number = ?", proj.ID, n).First(&disc).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "discussion não encontrada"})
		return proj, user, store.Discussion{}, false
	}
	return proj, user, disc, true
}

func (a *App) validateRelatedIssue(proj store.Project, issueNum uint) error {
	if issueNum == 0 {
		return fmt.Errorf("issue inválida")
	}
	var issue store.Issue
	if err := a.Store.DB.Where("project_id = ? AND number = ?", proj.ID, issueNum).First(&issue).Error; err != nil {
		return fmt.Errorf("issue relacionada não encontrada")
	}
	return nil
}

func (a *App) discussionVoteCount(proj store.Project, number uint) int {
	var n int64
	_ = a.Store.DB.Model(&store.DiscussionVote{}).
		Where("project_id = ? AND discussion_number = ?", proj.ID, number).
		Count(&n).Error
	return int(n)
}

func (a *App) userDiscussionVoted(proj store.Project, number, userID uint) bool {
	if userID == 0 {
		return false
	}
	var n int64
	_ = a.Store.DB.Model(&store.DiscussionVote{}).
		Where("project_id = ? AND discussion_number = ? AND user_id = ?", proj.ID, number, userID).
		Count(&n).Error
	return n > 0
}

func (a *App) discussionCommentCount(disc store.Discussion) int {
	if disc.ThreadID == 0 {
		return 0
	}
	bootstrap := discussionOpenBootstrapBody(disc.Number)
	var n int64
	_ = a.Store.DB.Model(&store.Message{}).
		Where("thread_kind = ? AND thread_id = ?", store.ThreadKindDM, disc.ThreadID).
		Where("body <> ?", bootstrap).
		Count(&n).Error
	return int(n)
}

func (a *App) discussionPollOptionsJSON(proj store.Project, disc store.Discussion, userID uint) ([]discussionPollJSON, *uint) {
	var opts []store.DiscussionPollOption
	if err := a.Store.DB.Where("project_id = ? AND discussion_number = ?", proj.ID, disc.Number).
		Order("position asc, id asc").Find(&opts).Error; err != nil || len(opts) == 0 {
		return nil, nil
	}
	totalVotes := int64(0)
	type row struct {
		OptionID uint
		Cnt      int64
	}
	var counts []row
	_ = a.Store.DB.Model(&store.DiscussionPollVote{}).
		Select("option_id, count(*) as cnt").
		Where("project_id = ? AND discussion_number = ?", proj.ID, disc.Number).
		Group("option_id").Scan(&counts).Error
	countMap := map[uint]int{}
	for _, r := range counts {
		countMap[r.OptionID] = int(r.Cnt)
		totalVotes += r.Cnt
	}
	var userOpt *uint
	if userID > 0 {
		var pv store.DiscussionPollVote
		if a.Store.DB.Where("project_id = ? AND discussion_number = ? AND user_id = ?", proj.ID, disc.Number, userID).
			First(&pv).Error == nil {
			userOpt = &pv.OptionID
		}
	}
	out := make([]discussionPollJSON, 0, len(opts))
	for _, o := range opts {
		cnt := countMap[o.ID]
		pct := 0
		if totalVotes > 0 {
			pct = int(float64(cnt) / float64(totalVotes) * 100)
		}
		out = append(out, discussionPollJSON{
			ID: o.ID, Position: o.Position, Label: o.Label,
			VoteCount: cnt, VotePercent: pct,
		})
	}
	return out, userOpt
}

func (a *App) discussionJSON(proj store.Project, user store.User, disc store.Discussion, withPoll bool) discussionJSON {
	out := discussionJSON{
		Number:             disc.Number,
		Title:              disc.Title,
		Body:               disc.Body,
		Category:           disc.Category,
		Status:             disc.Status,
		AuthorID:           disc.AuthorID,
		ThreadID:           disc.ThreadID,
		RelatedIssueNumber: disc.RelatedIssueNumber,
		AnswerMessageID:    disc.AnswerMessageID,
		Answered:           disc.AnswerMessageID != nil && *disc.AnswerMessageID > 0,
		Pinned:             disc.Pinned,
		Locked:             disc.Locked,
		VoteCount:          a.discussionVoteCount(proj, disc.Number),
		CommentCount:       a.discussionCommentCount(disc),
		ClosedAt:           disc.ClosedAt,
		CreatedAt:          disc.CreatedAt,
		UpdatedAt:          disc.UpdatedAt,
	}
	if user.ID != 0 {
		out.UserVoted = a.userDiscussionVoted(proj, disc.Number, user.ID)
	}
	var author store.User
	if a.Store.DB.First(&author, disc.AuthorID).Error == nil {
		out.Author = author.Username
	}
	if disc.RelatedIssueNumber != nil && *disc.RelatedIssueNumber > 0 {
		var issue store.Issue
		if a.Store.DB.Where("project_id = ? AND number = ?", proj.ID, *disc.RelatedIssueNumber).First(&issue).Error == nil {
			out.RelatedIssueTitle = issue.Title
		}
	}
	if disc.ClosedByID != nil {
		var closer store.User
		if a.Store.DB.First(&closer, *disc.ClosedByID).Error == nil {
			out.ClosedBy = closer.Username
		}
	}
	if user.ID != 0 {
		canManage := a.canManageDiscussion(user, proj, disc)
		out.CanUpdate = canManage
		out.CanClose = canManage && disc.Status == store.DiscussionOpen
		out.CanReopen = canManage && disc.Status == store.DiscussionClosed
		out.CanPin = a.canMaintainerWrite(user, proj)
		out.CanLock = a.canMaintainerWrite(user, proj)
		out.CanMarkAnswer = canManage && disc.Category == store.DiscussionCategoryQAndA
	}
	if withPoll && disc.Category == store.DiscussionCategoryPoll {
		opts, userOpt := a.discussionPollOptionsJSON(proj, disc, user.ID)
		out.PollOptions = opts
		out.UserPollOptionID = userOpt
	}
	return out
}

func (a *App) insertDiscussion(proj store.Project, user store.User, title, body, category string, relatedIssue *uint, pollOptions []string) (store.Discussion, error) {
	category = store.NormalizeDiscussionCategory(category)
	if category == "" {
		return store.Discussion{}, fmt.Errorf("categoria inválida")
	}
	if relatedIssue != nil && *relatedIssue > 0 {
		if err := a.validateRelatedIssue(proj, *relatedIssue); err != nil {
			return store.Discussion{}, err
		}
	}
	if category == store.DiscussionCategoryPoll {
		if len(pollOptions) < minDiscussionPollOptions || len(pollOptions) > maxDiscussionPollOptions {
			return store.Discussion{}, fmt.Errorf("poll requer entre %d e %d opções", minDiscussionPollOptions, maxDiscussionPollOptions)
		}
	}
	var disc store.Discussion
	err := a.Store.DB.Transaction(func(tx *gorm.DB) error {
		var last store.Discussion
		number := uint(1)
		if err := tx.Where("project_id = ?", proj.ID).Order("number desc").First(&last).Error; err == nil {
			number = last.Number + 1
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		tid, pid, err := a.createProjectThread(tx, proj, user, store.ThreadKindDiscussion,
			fmt.Sprintf("#%d %s", number, title),
			discussionOpenBootstrapBody(number),
			fmt.Sprintf("Discussion #%d: %s", number, title))
		if err != nil {
			return err
		}
		disc = store.Discussion{
			ProjectID:          proj.ID,
			Number:             number,
			Title:              title,
			Body:               body,
			Category:           category,
			Status:             store.DiscussionOpen,
			AuthorID:           user.ID,
			ThreadID:           tid,
			SocialPostID:       &pid,
			RelatedIssueNumber: relatedIssue,
		}
		if err := tx.Create(&disc).Error; err != nil {
			return err
		}
		if category == store.DiscussionCategoryPoll {
			for i, label := range pollOptions {
				label = strings.TrimSpace(label)
				if label == "" {
					return fmt.Errorf("opção de poll vazia")
				}
				opt := store.DiscussionPollOption{
					ProjectID: proj.ID, DiscussionNumber: number,
					Position: uint(i + 1), Label: label,
				}
				if err := tx.Create(&opt).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	return disc, err
}

func (a *App) handleListDiscussionCategories(c *gin.Context) {
	if _, _, ok := a.loadProjectBySlug(c); !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": discussionCategoryMeta})
}

func (a *App) handleListDiscussions(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	q := a.Store.DB.Where("project_id = ?", proj.ID)
	if cat := strings.TrimSpace(c.Query("category")); cat != "" {
		if !store.ValidDiscussionCategory(cat) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "categoria inválida"})
			return
		}
		q = q.Where("category = ?", cat)
	}
	if qstr := strings.TrimSpace(c.Query("q")); qstr != "" {
		q = q.Where("title LIKE ?", "%"+qstr+"%")
	}
	if author, ok := a.resolveUserQuery(c, user, "author"); ok && author != nil {
		q = q.Where("author_id = ?", author.ID)
	}
	if ans := strings.TrimSpace(c.Query("answered")); ans == "true" {
		q = q.Where("answer_message_id IS NOT NULL AND answer_message_id > 0")
	} else if ans == "false" {
		q = q.Where("answer_message_id IS NULL OR answer_message_id = 0")
	}
	var rows []store.Discussion
	if err := q.Order("pinned desc, updated_at desc").Limit(500).Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	status := strings.TrimSpace(c.Query("status"))
	filtered := rows[:0]
	for _, it := range rows {
		if status != "" {
			if !store.DiscussionStatus(status).Valid() {
				c.JSON(http.StatusBadRequest, gin.H{"error": "status inválido"})
				return
			}
			if string(it.Status) != status {
				continue
			}
		}
		filtered = append(filtered, it)
	}
	sort := strings.TrimSpace(c.Query("sort"))
	switch sort {
	case "oldest":
		for i, j := 0, len(filtered)-1; i < j; i, j = i+1, j-1 {
			filtered[i], filtered[j] = filtered[j], filtered[i]
		}
	case "top":
		// sort by vote count desc (stable for pinned first already in query)
		for i := 0; i < len(filtered); i++ {
			for j := i + 1; j < len(filtered); j++ {
				if a.discussionVoteCount(proj, filtered[j].Number) > a.discussionVoteCount(proj, filtered[i].Number) {
					filtered[i], filtered[j] = filtered[j], filtered[i]
				}
			}
		}
	}
	if len(filtered) > 80 {
		filtered = filtered[:80]
	}
	openCount, closedCount := 0, 0
	for _, it := range filtered {
		if it.Status == store.DiscussionOpen {
			openCount++
		} else {
			closedCount++
		}
	}
	items := make([]discussionJSON, 0, len(filtered))
	for _, it := range filtered {
		items = append(items, a.discussionJSON(proj, user, it, false))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "open_count": openCount, "closed_count": closedCount})
}

func (a *App) handleGetDiscussion(c *gin.Context) {
	proj, user, disc, ok := a.loadDiscussion(c)
	if !ok {
		return
	}
	a.ensureMRThreadMember(proj, user, disc.ThreadID)
	c.JSON(http.StatusOK, a.discussionJSON(proj, user, disc, true))
}

func (a *App) handleCreateDiscussion(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	if !a.canReporterWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para criar discussion"})
		return
	}
	var req createDiscussionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" || utf8.RuneCountInString(title) > maxIssueTitleRunes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "título inválido"})
		return
	}
	body := strings.TrimSpace(req.Body)
	if utf8.RuneCountInString(body) > maxIssueBodyRunes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo longo demais"})
		return
	}
	var related *uint
	if req.RelatedIssueNumber != nil && *req.RelatedIssueNumber > 0 {
		related = req.RelatedIssueNumber
	}
	disc, err := a.insertDiscussion(proj, user, title, body, req.Category, related, req.PollOptions)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.discussion.open", fmt.Sprintf("%s#%d", proj.Slug, disc.Number))
	c.JSON(http.StatusCreated, a.discussionJSON(proj, user, disc, true))
}

func (a *App) handlePatchDiscussion(c *gin.Context) {
	proj, user, disc, ok := a.loadDiscussion(c)
	if !ok {
		return
	}
	var req patchDiscussionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	maintainer := a.canMaintainerWrite(user, proj)
	canManage := a.canManageDiscussion(user, proj, disc)

	if req.Title != nil || req.Body != nil || req.Category != nil || req.RelatedIssueNumber != nil || req.ClearRelatedIssue != nil {
		if !canManage {
			c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para editar"})
			return
		}
	}
	if req.Pinned != nil || req.Locked != nil {
		if !maintainer {
			c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para pin/lock"})
			return
		}
	}
	if req.Status != nil && !canManage {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para alterar status"})
		return
	}

	if req.Title != nil {
		title := strings.TrimSpace(*req.Title)
		if title == "" || utf8.RuneCountInString(title) > maxIssueTitleRunes {
			c.JSON(http.StatusBadRequest, gin.H{"error": "título inválido"})
			return
		}
		disc.Title = title
	}
	if req.Body != nil {
		body := strings.TrimSpace(*req.Body)
		if utf8.RuneCountInString(body) > maxIssueBodyRunes {
			c.JSON(http.StatusBadRequest, gin.H{"error": "corpo longo demais"})
			return
		}
		disc.Body = body
	}
	if req.Category != nil {
		cat := store.NormalizeDiscussionCategory(*req.Category)
		if cat == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "categoria inválida"})
			return
		}
		disc.Category = cat
	}
	if req.ClearRelatedIssue != nil && *req.ClearRelatedIssue {
		disc.RelatedIssueNumber = nil
	} else if req.RelatedIssueNumber != nil {
		if *req.RelatedIssueNumber == 0 {
			disc.RelatedIssueNumber = nil
		} else {
			if err := a.validateRelatedIssue(proj, *req.RelatedIssueNumber); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			disc.RelatedIssueNumber = req.RelatedIssueNumber
		}
	}
	if req.Pinned != nil {
		disc.Pinned = *req.Pinned
	}
	if req.Locked != nil {
		disc.Locked = *req.Locked
	}
	if req.Status != nil {
		st := store.DiscussionStatus(strings.TrimSpace(*req.Status))
		if !st.Valid() {
			c.JSON(http.StatusBadRequest, gin.H{"error": "status inválido"})
			return
		}
		if st == store.DiscussionClosed && disc.Status == store.DiscussionOpen {
			now := time.Now()
			uid := user.ID
			disc.Status = store.DiscussionClosed
			disc.ClosedAt = &now
			disc.ClosedByID = &uid
		}
		if st == store.DiscussionOpen && disc.Status == store.DiscussionClosed {
			disc.Status = store.DiscussionOpen
			disc.ClosedAt = nil
			disc.ClosedByID = nil
		}
	}
	if err := a.Store.DB.Save(&disc).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if disc.Status == store.DiscussionOpen && disc.ClosedAt == nil {
		_ = a.Store.DB.Model(&disc).Updates(map[string]any{"closed_at": nil, "closed_by_id": nil}).Error
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.discussion.patch", fmt.Sprintf("%s#%d", proj.Slug, disc.Number))
	c.JSON(http.StatusOK, a.discussionJSON(proj, user, disc, true))
}

func (a *App) handleToggleDiscussionVote(c *gin.Context) {
	proj, user, disc, ok := a.loadDiscussion(c)
	if !ok {
		return
	}
	if !a.canReporterWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	var existing store.DiscussionVote
	err := a.Store.DB.Where("project_id = ? AND discussion_number = ? AND user_id = ?",
		proj.ID, disc.Number, user.ID).First(&existing).Error
	if err == nil {
		if err := a.Store.DB.Delete(&existing).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"voted": false, "vote_count": a.discussionVoteCount(proj, disc.Number)})
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	v := store.DiscussionVote{ProjectID: proj.ID, DiscussionNumber: disc.Number, UserID: user.ID}
	if err := a.Store.DB.Create(&v).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"voted": true, "vote_count": a.discussionVoteCount(proj, disc.Number)})
}

func (a *App) commentVoteCount(proj store.Project, discNum, msgID uint) int {
	var n int64
	_ = a.Store.DB.Model(&store.DiscussionCommentVote{}).
		Where("project_id = ? AND discussion_number = ? AND message_id = ?", proj.ID, discNum, msgID).
		Count(&n).Error
	return int(n)
}

func (a *App) userCommentVoted(proj store.Project, discNum, msgID, userID uint) bool {
	if userID == 0 {
		return false
	}
	var n int64
	_ = a.Store.DB.Model(&store.DiscussionCommentVote{}).
		Where("project_id = ? AND discussion_number = ? AND message_id = ? AND user_id = ?",
			proj.ID, discNum, msgID, userID).
		Count(&n).Error
	return n > 0
}

func (a *App) discussionCommentsFromMessages(proj store.Project, disc store.Discussion, user store.User, msgs []store.Message) []discussionCommentJSON {
	if len(msgs) == 0 {
		return []discussionCommentJSON{}
	}
	seen := map[uint]struct{}{}
	ids := make([]uint, 0, len(msgs))
	for _, m := range msgs {
		if _, ok := seen[m.AuthorID]; ok {
			continue
		}
		seen[m.AuthorID] = struct{}{}
		ids = append(ids, m.AuthorID)
	}
	names := map[uint]string{}
	var users []store.User
	_ = a.Store.DB.Where("id IN ?", ids).Find(&users).Error
	for _, u := range users {
		names[u.ID] = u.Username
	}
	items := make([]discussionCommentJSON, 0, len(msgs))
	for _, m := range msgs {
		isAnswer := disc.AnswerMessageID != nil && *disc.AnswerMessageID == m.ID
		items = append(items, discussionCommentJSON{
			ID: m.ID, Body: m.Body, AuthorID: m.AuthorID,
			Author: names[m.AuthorID], AgentLabel: strings.TrimSpace(m.AgentLabel),
			VoteCount: a.commentVoteCount(proj, disc.Number, m.ID),
			UserVoted: a.userCommentVoted(proj, disc.Number, m.ID, user.ID),
			IsAnswer:  isAnswer, CreatedAt: m.CreatedAt,
		})
	}
	return items
}

func (a *App) handleListDiscussionComments(c *gin.Context) {
	proj, user, disc, ok := a.loadDiscussion(c)
	if !ok {
		return
	}
	if disc.ThreadID == 0 {
		writePage(c, []discussionCommentJSON{}, 0, parsePage(c))
		return
	}
	p := parsePage(c)
	bootstrap := discussionOpenBootstrapBody(disc.Number)
	q := a.Store.DB.Model(&store.Message{}).
		Where("thread_kind = ? AND thread_id = ?", store.ThreadKindDM, disc.ThreadID).
		Where("body <> ?", bootstrap)
	var total int64
	if err := q.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	var msgs []store.Message
	if err := p.apply(q.Order("id asc")).Find(&msgs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	writePage(c, a.discussionCommentsFromMessages(proj, disc, user, msgs), total, p)
}

func (a *App) handleCreateDiscussionComment(c *gin.Context) {
	proj, user, disc, ok := a.loadDiscussion(c)
	if !ok {
		return
	}
	if disc.Locked {
		c.JSON(http.StatusForbidden, gin.H{"error": "discussion bloqueada"})
		return
	}
	if !a.canReporterWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para comentar"})
		return
	}
	var req createDiscussionCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	body := strings.TrimSpace(req.Body)
	if body == "" || utf8.RuneCountInString(body) > maxIssueBodyRunes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "comentário inválido"})
		return
	}
	agentLabel, err := normalizeDiscussionAgentLabel(req.AgentLabel)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if disc.ThreadID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "discussion sem thread"})
		return
	}
	msg := store.Message{
		ThreadKind: store.ThreadKindDM,
		ThreadID:   disc.ThreadID,
		AuthorID:   user.ID,
		Kind:       "text",
		Body:       body,
		AgentLabel: agentLabel,
	}
	if err := a.Store.DB.Create(&msg).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.DB.Model(&disc).Update("updated_at", time.Now()).Error
	_ = a.Store.LogAudit(callerUsername(c), "project.discussion.comment", fmt.Sprintf("%s#%d", proj.Slug, disc.Number))
	c.JSON(http.StatusCreated, discussionCommentJSON{
		ID: msg.ID, Body: msg.Body, AuthorID: user.ID, Author: user.Username,
		AgentLabel: agentLabel, VoteCount: 0, CreatedAt: msg.CreatedAt,
	})
}

func (a *App) handleToggleDiscussionCommentVote(c *gin.Context) {
	proj, user, disc, ok := a.loadDiscussion(c)
	if !ok {
		return
	}
	if !a.canReporterWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	var msgID uint
	if _, err := parseUintParam(c, "cid", &msgID); err != nil || msgID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "comentário inválido"})
		return
	}
	var msg store.Message
	if err := a.Store.DB.Where("id = ? AND thread_kind = ? AND thread_id = ?",
		msgID, store.ThreadKindDM, disc.ThreadID).First(&msg).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "comentário não encontrado"})
		return
	}
	var existing store.DiscussionCommentVote
	err := a.Store.DB.Where("message_id = ? AND user_id = ?", msgID, user.ID).First(&existing).Error
	if err == nil {
		_ = a.Store.DB.Delete(&existing).Error
		c.JSON(http.StatusOK, gin.H{"voted": false, "vote_count": a.commentVoteCount(proj, disc.Number, msgID)})
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	v := store.DiscussionCommentVote{
		ProjectID: proj.ID, DiscussionNumber: disc.Number,
		MessageID: msgID, UserID: user.ID,
	}
	if err := a.Store.DB.Create(&v).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"voted": true, "vote_count": a.commentVoteCount(proj, disc.Number, msgID)})
}

func (a *App) handleMarkDiscussionAnswer(c *gin.Context) {
	proj, user, disc, ok := a.loadDiscussion(c)
	if !ok {
		return
	}
	if disc.Category != store.DiscussionCategoryQAndA {
		c.JSON(http.StatusBadRequest, gin.H{"error": "só discussions Q&A aceitam resposta"})
		return
	}
	if !a.canManageDiscussion(user, proj, disc) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para marcar resposta"})
		return
	}
	var req markAnswerRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.MessageID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "message_id inválido"})
		return
	}
	var msg store.Message
	if err := a.Store.DB.Where("id = ? AND thread_kind = ? AND thread_id = ?",
		req.MessageID, store.ThreadKindDM, disc.ThreadID).First(&msg).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "comentário não encontrado"})
		return
	}
	disc.AnswerMessageID = &req.MessageID
	if err := a.Store.DB.Save(&disc).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, a.discussionJSON(proj, user, disc, true))
}

func (a *App) handleVoteDiscussionPoll(c *gin.Context) {
	proj, user, disc, ok := a.loadDiscussion(c)
	if !ok {
		return
	}
	if disc.Category != store.DiscussionCategoryPoll {
		c.JSON(http.StatusBadRequest, gin.H{"error": "não é uma poll"})
		return
	}
	if disc.Locked {
		c.JSON(http.StatusForbidden, gin.H{"error": "discussion bloqueada"})
		return
	}
	if !a.canReporterWrite(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	var req pollVoteRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.OptionID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "option_id inválido"})
		return
	}
	var opt store.DiscussionPollOption
	if err := a.Store.DB.Where("id = ? AND project_id = ? AND discussion_number = ?",
		req.OptionID, proj.ID, disc.Number).First(&opt).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "opção não encontrada"})
		return
	}
	var existing store.DiscussionPollVote
	err := a.Store.DB.Where("project_id = ? AND discussion_number = ? AND user_id = ?",
		proj.ID, disc.Number, user.ID).First(&existing).Error
	if err == nil {
		existing.OptionID = req.OptionID
		if err := a.Store.DB.Save(&existing).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
			return
		}
	} else if errors.Is(err, gorm.ErrRecordNotFound) {
		v := store.DiscussionPollVote{
			ProjectID: proj.ID, DiscussionNumber: disc.Number,
			UserID: user.ID, OptionID: req.OptionID,
		}
		if err := a.Store.DB.Create(&v).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
			return
		}
	} else {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, a.discussionJSON(proj, user, disc, true))
}
