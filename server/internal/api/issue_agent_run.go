package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/provision"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

const (
	assignAgentWorkflow        = "assign-agent"
	assignAgentDefaultModel    = "composer-2.5"
	projectEnvPreferCodespace  = "ASSIGN_AGENT_PREFER_CODESPACE"
	projectEnvAssignAgentModel = "ASSIGN_AGENT_MODEL"
)

type issueAgentRunJSON struct {
	ID                string     `json:"id"`
	IssueNumber       uint       `json:"issue_number"`
	BotUsername       string     `json:"bot_username"`
	Status            string     `json:"status"`
	IdempotencyKey    string     `json:"idempotency_key,omitempty"`
	CodespacePublicID string     `json:"codespace_public_id,omitempty"`
	CiJobID           *uint      `json:"ci_job_id,omitempty"`
	CiJobNumber       *uint      `json:"ci_job_number,omitempty"`
	Error             string     `json:"error,omitempty"`
	AgentLabel        string     `json:"agent_label,omitempty"`
	PRNumber          *uint      `json:"pr_number,omitempty"`
	Model             string     `json:"model,omitempty"`
	TriggerActor      string     `json:"trigger_actor,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
	StartedAt         *time.Time `json:"started_at,omitempty"`
	FinishedAt        *time.Time `json:"finished_at,omitempty"`
}

type patchIssueAgentRunRequest struct {
	Status     *string `json:"status"`
	Error      *string `json:"error"`
	AgentLabel *string `json:"agent_label"`
	PRNumber   *uint   `json:"pr_number"`
	Model      *string `json:"model"`
	CiJobID    *uint   `json:"ci_job_id"`
}

func issueAgentRunIdempotencyKey(projectID, issueNumber, botUserID uint) string {
	return fmt.Sprintf("iar:%d:%d:%d", projectID, issueNumber, botUserID)
}

func (a *App) issueAgentRunJSON(run store.IssueAgentRun, botName string) issueAgentRunJSON {
	out := issueAgentRunJSON{
		ID:                run.PublicID,
		IssueNumber:       run.IssueNumber,
		BotUsername:       botName,
		Status:            run.Status,
		IdempotencyKey:    run.IdempotencyKey,
		CodespacePublicID: run.CodespacePublicID,
		CiJobID:           run.CiJobID,
		Error:             strings.TrimSpace(run.Error),
		AgentLabel:        strings.TrimSpace(run.AgentLabel),
		PRNumber:          run.PRNumber,
		Model:             strings.TrimSpace(run.Model),
		TriggerActor:      strings.TrimSpace(run.TriggerActor),
		CreatedAt:         run.CreatedAt,
		UpdatedAt:         run.UpdatedAt,
		StartedAt:         run.StartedAt,
		FinishedAt:        run.FinishedAt,
	}
	if run.CiJobID != nil && *run.CiJobID != 0 {
		var job store.CiJob
		if a.Store.DB.First(&job, *run.CiJobID).Error == nil {
			n := job.Number
			out.CiJobNumber = &n
		}
	}
	return out
}

func (a *App) botUsername(id uint) string {
	var u store.User
	if a.Store.DB.First(&u, id).Error == nil {
		return u.Username
	}
	return ""
}

func (a *App) listRecentIssueAgentRuns(proj store.Project, issueNumber uint, limit int) []issueAgentRunJSON {
	if limit <= 0 {
		limit = 10
	}
	var rows []store.IssueAgentRun
	_ = a.Store.DB.Where("project_id = ? AND issue_number = ?", proj.ID, issueNumber).
		Order("id desc").Limit(limit).Find(&rows).Error
	out := make([]issueAgentRunJSON, 0, len(rows))
	for _, r := range rows {
		out = append(out, a.issueAgentRunJSON(r, a.botUsername(r.BotUserID)))
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// maybeStartIssueAgentRun starts an IssueAgentRun for each RoleBot assignee.
// Humans are ignored. Failures never panic the assign path.
func (a *App) maybeStartIssueAgentRuns(proj store.Project, issue store.Issue, triggerActor string) {
	if len(issue.AssigneeIDs) == 0 || issue.Number == 0 || proj.ID == 0 {
		return
	}
	actor := strings.TrimSpace(triggerActor)
	for _, id := range issue.AssigneeIDs {
		if id == 0 {
			continue
		}
		var bot store.User
		if a.Store.DB.First(&bot, id).Error != nil {
			continue
		}
		if err := a.maybeStartIssueAgentRun(proj, issue, bot, actor); err != nil {
			_ = a.Store.LogAudit("system", "project.issue.agent_run.error",
				fmt.Sprintf("%s#%d bot=%s: %v", proj.Slug, issue.Number, bot.Username, err))
		}
	}
}

func (a *App) isAssignableAgentBot(bot store.User, proj store.Project) bool {
	if bot.ID == 0 {
		return false
	}
	if bot.Role != store.RoleBot && bot.Username != "xbot" {
		return false
	}
	if _, ok := a.projectMemberRole(bot, proj); !ok {
		// Forge product alone is enough for assignee resolution; for agent
		// dispatch require explicit project membership (least privilege).
		return false
	}
	return true
}

func (a *App) assignAgentModel(proj store.Project) string {
	var env store.ProjectEnv
	if a.Store.DB.Where("project_id = ? AND environment_id IS NULL AND name = ?", proj.ID, projectEnvAssignAgentModel).
		First(&env).Error == nil {
		if m := strings.TrimSpace(env.Value); m != "" {
			return m
		}
	}
	return assignAgentDefaultModel
}

func (a *App) preferAssignAgentCodespace(proj store.Project) bool {
	var env store.ProjectEnv
	if a.Store.DB.Where("project_id = ? AND environment_id IS NULL AND name = ?", proj.ID, projectEnvPreferCodespace).
		First(&env).Error != nil {
		return false
	}
	v := strings.ToLower(strings.TrimSpace(env.Value))
	return v == "1" || v == "true" || v == "yes"
}

func (a *App) maybeStartIssueAgentRun(proj store.Project, issue store.Issue, bot store.User, triggerActor string) error {
	if !a.isAssignableAgentBot(bot, proj) {
		return nil
	}
	key := issueAgentRunIdempotencyKey(proj.ID, issue.Number, bot.ID)
	var open int64
	_ = a.Store.DB.Model(&store.IssueAgentRun{}).
		Where("idempotency_key = ? AND status IN ?", key, store.IssueAgentRunOpenStatuses()).
		Count(&open).Error
	if open > 0 {
		return nil
	}

	pid, err := store.NewPublicID(store.PrefixIssueAgentRun)
	if err != nil {
		return err
	}
	model := a.assignAgentModel(proj)
	label := fmt.Sprintf("Cursor (%s)", model)
	now := time.Now()
	run := store.IssueAgentRun{
		PublicID:       pid,
		ProjectID:      proj.ID,
		IssueNumber:    issue.Number,
		BotUserID:      bot.ID,
		Status:         store.IssueAgentRunPending,
		IdempotencyKey: key,
		AgentLabel:     label,
		Model:          model,
		TriggerActor:   triggerActor,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := a.Store.DB.Create(&run).Error; err != nil {
		// Unique idempotency race — another request won.
		return nil
	}

	preferCS := a.preferAssignAgentCodespace(proj)
	if preferCS {
		if csID, csErr := a.tryAssignAgentCodespace(context.Background(), proj, issue, bot, &run); csErr == nil && csID != "" {
			started := time.Now()
			_ = a.Store.DB.Model(&run).Updates(map[string]any{
				"status":              store.IssueAgentRunRunning,
				"codespace_public_id": csID,
				"started_at":          started,
				"updated_at":          started,
				"error":               "",
			}).Error
			run.Status = store.IssueAgentRunRunning
			run.CodespacePublicID = csID
			_ = a.Store.LogAudit(triggerActor, "project.issue.agent_run.codespace",
				fmt.Sprintf("%s#%d %s cs=%s", proj.Slug, issue.Number, run.PublicID, csID))
			return nil
		} else if csErr != nil {
			run.Error = "codespace: " + csErr.Error() + "; fallback runner"
			_ = a.Store.DB.Model(&run).Update("error", run.Error).Error
		}
	}

	job, enqueueErr := a.enqueueAssignAgentWorkflow(proj, issue, bot, &run, triggerActor)
	if enqueueErr != nil {
		finished := time.Now()
		msg := enqueueErr.Error()
		if run.Error != "" {
			msg = run.Error + "; " + msg
		}
		_ = a.Store.DB.Model(&run).Updates(map[string]any{
			"status":      store.IssueAgentRunFailed,
			"error":       msg,
			"finished_at": finished,
			"updated_at":  finished,
		}).Error
		return enqueueErr
	}
	started := time.Now()
	jobID := job.ID
	_ = a.Store.DB.Model(&run).Updates(map[string]any{
		"status":     store.IssueAgentRunQueued,
		"ci_job_id":  jobID,
		"started_at": started,
		"updated_at": started,
		"error":      strings.TrimSpace(run.Error),
	}).Error
	_ = a.Store.LogAudit(triggerActor, "project.issue.agent_run.queued",
		fmt.Sprintf("%s#%d %s job=#%d", proj.Slug, issue.Number, run.PublicID, job.Number))
	return nil
}

func (a *App) enqueueAssignAgentWorkflow(proj store.Project, issue store.Issue, bot store.User, run *store.IssueAgentRun, actor string) (*store.CiJob, error) {
	ref := "main"
	sha, err := forge.RevParse(a.gitDir(), a.projectRepo(proj), ref)
	if err != nil {
		ref = "master"
		sha, err = forge.RevParse(a.gitDir(), a.projectRepo(proj), ref)
	}
	if err != nil {
		return nil, fmt.Errorf("ref default não encontrada: %w", err)
	}
	who := strings.TrimSpace(actor)
	if who == "" {
		who = bot.Username
	}
	job := a.enqueueCiJobAs(proj, ciTriggerDispatch, "refs/heads/"+ref, sha, nil, who, store.CiPending, assignAgentWorkflow)
	if job == nil {
		return nil, fmt.Errorf("falha ao enfileirar workflow %s", assignAgentWorkflow)
	}
	inputs := map[string]string{
		"issue_number":  strconv.FormatUint(uint64(issue.Number), 10),
		"run_public_id": run.PublicID,
		"bot_username":  bot.Username,
		"model":         run.Model,
	}
	if raw, err := json.Marshal(inputs); err == nil {
		job.InputsJSON = string(raw)
		_ = a.Store.DB.Model(job).Update("inputs_json", job.InputsJSON).Error
	}
	return job, nil
}

// tryAssignAgentCodespace provisions a remote codespace for the bot with
// headless bootstrap (existing agent-runner). Falls back to runner on error.
// TODO(#197): inject CURSOR_API_KEY into codespace and run Cursor CLI agent
// when ProjectEnv provides it — today headless uses xcodespaces LLM.
func (a *App) tryAssignAgentCodespace(ctx context.Context, proj store.Project, issue store.Issue, bot store.User, run *store.IssueAgentRun) (string, error) {
	prompt := fmt.Sprintf(
		"Implementa a issue #%d do repo %s.\nTítulo: %s\n\n%s\n\n"+
			"Abre branch feat/%d-…, faz commits e prepara PR. Não commits secrets.",
		issue.Number, proj.Slug, issue.Title, truncateRunes(issue.Body, 6000), issue.Number,
	)
	bootstrap := &provision.CsAgentBootstrap{
		Prompt: prompt,
		Model:  run.Model,
		Mode:   "agent",
	}
	cs, err := a.spawnRemoteCodespaceCtx(ctx, bot, proj, "main", bootstrap)
	if err != nil {
		return "", err
	}
	return cs.PublicID, nil
}

// spawnRemoteCodespaceCtx is the context-based twin of spawnRemoteCodespace
// (swarm) for assign→bot without a gin.Context.
func (a *App) spawnRemoteCodespaceCtx(ctx context.Context, user store.User, proj store.Project, branch string, bootstrap *provision.CsAgentBootstrap) (store.CodeSpace, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	branch = strings.TrimSpace(branch)
	if branch == "" {
		branch = "main"
	}
	var n int64
	_ = a.Store.DB.Model(&store.CodeSpace{}).Where("user_id = ?", user.ID).Count(&n).Error
	if n >= maxCodespacesPerUser {
		return store.CodeSpace{}, fmt.Errorf("limite de codespaces do usuário")
	}
	raw := make([]byte, 6)
	if _, err := rand.Read(raw); err != nil {
		return store.CodeSpace{}, fmt.Errorf("erro interno")
	}
	publicID := hex.EncodeToString(raw)
	rel := filepath.Join(sanitizePathPart(user.Username), proj.Slug, publicID)
	a.gcOrphanCodespaces(ctx)
	if a.runningCodespaceCount() >= 1 {
		return store.CodeSpace{}, fmt.Errorf("já existe um codespace em execução")
	}
	port, err := a.allocateCodespacePort()
	if err != nil {
		return store.CodeSpace{}, fmt.Errorf("sem porta livre")
	}
	tok, err := newCodespaceToken()
	if err != nil {
		return store.CodeSpace{}, fmt.Errorf("erro interno")
	}
	cs := store.CodeSpace{
		PublicID: publicID, UserID: user.ID, ProjectID: proj.ID, Branch: branch,
		RelPath: filepath.ToSlash(rel), Kind: store.CodespaceKindRemote,
		Status: store.CodespaceStarting, Image: provision.DefaultCodespaceImage,
		HostPort: port, DemoName: provision.DefaultDemoName(publicID),
		GitTokenHash: hashCodespaceToken(tok),
	}
	if err := a.Store.DB.Create(&cs).Error; err != nil {
		return store.CodeSpace{}, fmt.Errorf("erro interno")
	}
	cloneURL := a.projectCloneURL(proj)
	if err := a.applyCodespace(ctx, &cs, "create", port, tok, cloneURL, bootstrap); err != nil {
		_ = a.Store.DB.Delete(&cs)
		return store.CodeSpace{}, fmt.Errorf("%s", codespacePublicError(err))
	}
	now := time.Now()
	cs.Status = store.CodespaceRunning
	cs.LastActiveAt = &now
	_ = a.Store.DB.Model(&cs).Updates(map[string]any{"status": cs.Status, "last_active_at": now}).Error
	return cs, nil
}

func (a *App) handleListIssueAgentRuns(c *gin.Context) {
	proj, _, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	q := a.Store.DB.Where("project_id = ?", proj.ID)
	if n := strings.TrimSpace(c.Query("issue")); n != "" {
		num, err := strconv.ParseUint(n, 10, 64)
		if err != nil || num == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "issue inválida"})
			return
		}
		q = q.Where("issue_number = ?", uint(num))
	}
	if st := strings.TrimSpace(c.Query("status")); st != "" {
		q = q.Where("status = ?", st)
	}
	var rows []store.IssueAgentRun
	if err := q.Order("id desc").Limit(80).Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]issueAgentRunJSON, 0, len(rows))
	for _, r := range rows {
		items = append(items, a.issueAgentRunJSON(r, a.botUsername(r.BotUserID)))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleGetIssueAgentRun(c *gin.Context) {
	proj, _, run, ok := a.loadIssueAgentRun(c)
	if !ok {
		return
	}
	_ = proj
	c.JSON(http.StatusOK, a.issueAgentRunJSON(run, a.botUsername(run.BotUserID)))
}

func (a *App) handlePatchIssueAgentRun(c *gin.Context) {
	proj, user, run, ok := a.loadIssueAgentRun(c)
	if !ok {
		return
	}
	if !a.canPatchIssueAgentRun(user, proj, run) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	var req patchIssueAgentRunRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payload inválido"})
		return
	}
	updates := map[string]any{"updated_at": time.Now()}
	if req.Status != nil {
		st := strings.TrimSpace(*req.Status)
		switch st {
		case store.IssueAgentRunPending, store.IssueAgentRunQueued, store.IssueAgentRunRunning,
			store.IssueAgentRunSucceeded, store.IssueAgentRunFailed, store.IssueAgentRunSkipped, store.IssueAgentRunCancelled:
			updates["status"] = st
			if store.IssueAgentRunTerminal(st) {
				now := time.Now()
				updates["finished_at"] = now
			}
			if st == store.IssueAgentRunRunning && run.StartedAt == nil {
				now := time.Now()
				updates["started_at"] = now
			}
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "status inválido"})
			return
		}
	}
	if req.Error != nil {
		updates["error"] = truncateRunes(strings.TrimSpace(*req.Error), 4000)
	}
	if req.AgentLabel != nil {
		label, err := NormalizeCursorAgentLabel(*req.AgentLabel)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		updates["agent_label"] = label
	}
	if req.PRNumber != nil {
		updates["pr_number"] = *req.PRNumber
	}
	if req.Model != nil {
		updates["model"] = truncateRunes(strings.TrimSpace(*req.Model), 80)
	}
	if req.CiJobID != nil {
		updates["ci_job_id"] = *req.CiJobID
	}
	if err := a.Store.DB.Model(&run).Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.DB.First(&run, run.ID)
	_ = a.Store.LogAudit(callerUsername(c), "project.issue.agent_run.patch",
		fmt.Sprintf("%s %s %s", proj.Slug, run.PublicID, run.Status))
	c.JSON(http.StatusOK, a.issueAgentRunJSON(run, a.botUsername(run.BotUserID)))
}

func (a *App) handleRetryIssueAgentRun(c *gin.Context) {
	proj, user, run, ok := a.loadIssueAgentRun(c)
	if !ok {
		return
	}
	if !a.canMaintainerWrite(user, proj) && user.ID != run.BotUserID {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	if !store.IssueAgentRunTerminal(run.Status) {
		c.JSON(http.StatusConflict, gin.H{"error": "run ainda em curso"})
		return
	}
	var issue store.Issue
	if a.Store.DB.Where("project_id = ? AND number = ?", proj.ID, run.IssueNumber).First(&issue).Error != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "issue não encontrada"})
		return
	}
	var bot store.User
	if a.Store.DB.First(&bot, run.BotUserID).Error != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "bot não encontrado"})
		return
	}
	// Clear open-run gate by finishing key uniqueness: new key with retry suffix via new PublicID
	// but same logical idempotency — mark old as cancelled if somehow open, then start fresh
	// by using a new idempotency key for retries.
	run.IdempotencyKey = fmt.Sprintf("%s:retry:%d", run.IdempotencyKey, time.Now().UnixNano())
	_ = a.Store.DB.Model(&run).Update("idempotency_key", run.IdempotencyKey).Error
	if err := a.maybeStartIssueAgentRun(proj, issue, bot, callerUsername(c)); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	var latest store.IssueAgentRun
	_ = a.Store.DB.Where("project_id = ? AND issue_number = ? AND bot_user_id = ?", proj.ID, issue.Number, bot.ID).
		Order("id desc").First(&latest).Error
	c.JSON(http.StatusCreated, a.issueAgentRunJSON(latest, bot.Username))
}

func (a *App) canPatchIssueAgentRun(user store.User, proj store.Project, run store.IssueAgentRun) bool {
	if a.canMaintainerWrite(user, proj) {
		return true
	}
	if user.ID == run.BotUserID {
		return true
	}
	return false
}

func (a *App) loadIssueAgentRun(c *gin.Context) (store.Project, store.User, store.IssueAgentRun, bool) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return store.Project{}, store.User{}, store.IssueAgentRun{}, false
	}
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return proj, user, store.IssueAgentRun{}, false
	}
	var run store.IssueAgentRun
	if err := a.Store.DB.Where("project_id = ? AND public_id = ?", proj.ID, id).First(&run).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "agent run não encontrado"})
		return proj, user, store.IssueAgentRun{}, false
	}
	return proj, user, run, true
}
