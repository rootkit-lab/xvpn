package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/rootkit-lab/xvpn/server/internal/auth"
	"github.com/rootkit-lab/xvpn/server/internal/ci"
	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

const (
	ciTriggerPush     = "push"
	ciTriggerMR       = "mr"
	ciTriggerDispatch = "dispatch"
	ciWorkflow        = "ci"
	ciWorkflowPath    = ".xvpn-ci.sh"
	maxCiLogBytes     = 2 << 20
	ciURLHint         = "http://10.66.66.1:8080"
)

var (
	ciSecretEnv = regexp.MustCompile(`(?i)(XVPN_PACKAGES_TOKEN|NPM_TOKEN|TWINE_PASSWORD|GEM_HOST_API_KEY)=[^\s]+`)
	ciBearerHdr = regexp.MustCompile(`(?i)(Authorization:\s*Bearer\s+)\S+`)
	ciJWEShape  = regexp.MustCompile(`\b[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\b`)
	ciAuthToken = regexp.MustCompile(`(?i)(_authToken=|--api-key\s+)\S+`)
)

func redactCiSecrets(s string) string {
	s = ciSecretEnv.ReplaceAllString(s, "${1}=[redacted]")
	s = ciBearerHdr.ReplaceAllString(s, "${1}[redacted]")
	s = ciAuthToken.ReplaceAllString(s, "${1}[redacted]")
	return ciJWEShape.ReplaceAllString(s, "[redacted]")
}

type ciJobStepJSON struct {
	ID     string   `json:"id,omitempty"`
	Name   string   `json:"name"`
	Status string   `json:"status"`
	Needs  []string `json:"needs,omitempty"`
}

// ciLogStepJSON é um step parseado do log act (job viewer).
type ciLogStepJSON struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	JobName    string `json:"job_name,omitempty"`
	DurationMs *int64 `json:"duration_ms,omitempty"`
	LogStart   int    `json:"log_start"`
	LogEnd     int    `json:"log_end"`
}

type ciFailFastJSON struct {
	StepName string `json:"step_name"`
	JobName  string `json:"job_name,omitempty"`
	LogStart int    `json:"log_start"`
	LogEnd   int    `json:"log_end"`
	Excerpt  string `json:"excerpt"`
}

type ciAnnotationJSON struct {
	Level       string `json:"level"`
	Message     string `json:"message"`
	Title       string `json:"title,omitempty"`
	Path        string `json:"path,omitempty"`
	StartLine   *int   `json:"start_line,omitempty"`
	EndLine     *int   `json:"end_line,omitempty"`
	StartColumn *int   `json:"start_column,omitempty"`
	EndColumn   *int   `json:"end_column,omitempty"`
	JobName     string `json:"job_name,omitempty"`
	StepName    string `json:"step_name,omitempty"`
}

type ciConcurrencyJSON struct {
	Group            string `json:"group,omitempty"`
	CancelInProgress bool   `json:"cancel_in_progress,omitempty"`
}

type ciGraphJSON struct {
	Jobs        []ciJobStepJSON    `json:"jobs"`
	Concurrency *ciConcurrencyJSON `json:"concurrency,omitempty"`
}

type ciWorkflowJSON struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type ciJobJSON struct {
	Number             uint               `json:"number"`
	Workflow           string             `json:"workflow"`
	WorkflowPath       string             `json:"workflow_path,omitempty"`
	Title              string             `json:"title"`
	Event              string             `json:"event"`
	Trigger            string             `json:"trigger"`
	Ref                string             `json:"ref"`
	Branch             string             `json:"branch"`
	SHA                string             `json:"sha"`
	Actor              string             `json:"actor,omitempty"`
	MergeRequestNumber *uint              `json:"merge_request_number,omitempty"`
	Status             store.CiJobStatus  `json:"status"`
	Runner             string             `json:"runner,omitempty"`
	HasLog             bool               `json:"has_log"`
	HasArtifact        bool               `json:"has_artifact"`
	Error              string             `json:"error,omitempty"`
	Jobs               []ciJobStepJSON    `json:"jobs"`
	Steps              []ciLogStepJSON    `json:"steps,omitempty"`
	FailFast           *ciFailFastJSON    `json:"fail_fast,omitempty"`
	Graph              *ciGraphJSON       `json:"graph,omitempty"`
	Annotations        []ciAnnotationJSON `json:"annotations,omitempty"`
	DurationMs         *int64             `json:"duration_ms,omitempty"`
	CanApprove         bool               `json:"can_approve,omitempty"`
	CanRerun           bool               `json:"can_rerun,omitempty"`
	CanCancel          bool               `json:"can_cancel,omitempty"`
	StartedAt          *time.Time         `json:"started_at,omitempty"`
	FinishedAt         *time.Time         `json:"finished_at,omitempty"`
	CreatedAt          time.Time          `json:"created_at"`
}

type ciRunnerJSON struct {
	Hostname string   `json:"hostname"`
	Name     string   `json:"name"`
	Status   string   `json:"status"`
	Labels   []string `json:"labels,omitempty"`
	WgIP     string   `json:"wg_ip,omitempty"`
}

type ciClaimJSON struct {
	ID uint `json:"id"`
	ciJobJSON
	Slug          string            `json:"slug"`
	CloneURL      string            `json:"clone_url"`
	WorkflowPath  string            `json:"workflow_path,omitempty"`
	ActEvent      string            `json:"act_event,omitempty"`
	PackagesToken string            `json:"packages_token,omitempty"`
	Secrets       map[string]string `json:"secrets,omitempty"`
	Variables     map[string]string `json:"variables,omitempty"`
	Inputs        map[string]string `json:"inputs,omitempty"`
	ActPlatforms  []string          `json:"act_platforms,omitempty"`
}

type ciFinishRequest struct {
	Status string `json:"status"`
	Log    string `json:"log"`
	Error  string `json:"error"`
}

func (a *App) RequireVPN() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := net.ParseIP(c.RemoteIP())
		if ip == nil || !a.overlayIPAllowed(ip) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "esta rota só responde na VPN"})
			return
		}
		c.Next()
	}
}

func ciEvent(trigger string) string {
	if trigger == ciTriggerMR {
		return "pull_request"
	}
	if trigger == ciTriggerDispatch {
		return "workflow_dispatch"
	}
	return "push"
}

func ciBranch(ref string) string {
	return strings.TrimPrefix(strings.TrimSpace(ref), "refs/heads/")
}

func (a *App) ciJobTitle(proj store.Project, job store.CiJob) string {
	if job.MergeRequestNumber != nil {
		var mr store.MergeRequest
		if a.Store.DB.Where("project_id = ? AND number = ?", proj.ID, *job.MergeRequestNumber).First(&mr).Error == nil && mr.Title != "" {
			return mr.Title
		}
	}
	if items, err := forge.ListCommits(a.gitDir(), a.projectRepo(proj), job.SHA, "", 1); err == nil && len(items) > 0 && items[0].Subject != "" {
		return items[0].Subject
	}
	if job.Trigger == ciTriggerMR && job.MergeRequestNumber != nil {
		return fmt.Sprintf("Pull request #%d", *job.MergeRequestNumber)
	}
	return fmt.Sprintf("ci #%d", job.Number)
}

func (a *App) ciJobDurationMs(job store.CiJob) *int64 {
	if job.StartedAt == nil {
		return nil
	}
	end := time.Now()
	if job.FinishedAt != nil {
		end = *job.FinishedAt
	}
	ms := end.Sub(*job.StartedAt).Milliseconds()
	if ms < 0 {
		ms = 0
	}
	return &ms
}

func (a *App) canApproveCi(user store.User, proj store.Project) bool {
	if store.HasProduct(user.Role, user.Products, store.ProductForge) {
		return true
	}
	role, ok := a.projectMemberRole(user, proj)
	return ok && role.Rank() >= store.ProjectRoleMaintainer.Rank()
}

func (a *App) ciJobJSON(job store.CiJob) ciJobJSON {
	return a.ciJobJSONFor(store.Project{}, store.User{}, job)
}

func (a *App) ciJobJSONFor(proj store.Project, user store.User, job store.CiJob) ciJobJSON {
	workflow := strings.TrimSpace(job.Workflow)
	if workflow == "" {
		workflow = ciWorkflow
	}
	out := ciJobJSON{
		Number:             job.Number,
		Workflow:           workflow,
		Event:              ciEvent(job.Trigger),
		Trigger:            job.Trigger,
		Ref:                job.Ref,
		Branch:             ciBranch(job.Ref),
		SHA:                job.SHA,
		Actor:              job.Actor,
		MergeRequestNumber: job.MergeRequestNumber,
		Status:             job.Status,
		HasLog:             job.LogRel != "",
		HasArtifact:        job.ArtifactRel != "",
		Error:              job.Error,
		Jobs:               []ciJobStepJSON{{Name: workflow, Status: string(job.Status)}},
		DurationMs:         a.ciJobDurationMs(job),
		StartedAt:          job.StartedAt,
		FinishedAt:         job.FinishedAt,
		CreatedAt:          job.CreatedAt,
	}
	if proj.ID != 0 {
		out.Title = a.ciJobTitle(proj, job)
		graph, steps := a.ciBuildGraph(proj, job)
		if graph != nil {
			out.Graph = graph
			out.Jobs = steps
		}
		out.WorkflowPath = a.ciWorkflowPath(proj, job)
		out.Annotations = a.ciAnnotationsJSON(job.ID)
		logBody := a.ciJobLogBody(proj, job)
		if logBody != "" {
			out.Steps = a.ciLogStepsJSON(logBody)
			out.FailFast = a.ciFailFastJSON(logBody, out.Steps)
		}
	} else {
		out.Title = fmt.Sprintf("ci #%d", job.Number)
	}
	if user.ID != 0 {
		ok := a.canApproveCi(user, proj)
		out.CanApprove = ok && job.Status == store.CiAwaitingApproval
		out.CanRerun = ok && job.Status.Terminal()
		out.CanCancel = ok && !job.Status.Terminal()
	}
	if job.RunnerID != nil {
		var s store.MeshServer
		if a.Store.DB.First(&s, *job.RunnerID).Error == nil {
			out.Runner = s.Hostname
		}
	}
	return out
}

func (a *App) ciBuildGraph(proj store.Project, job store.CiJob) (*ciGraphJSON, []ciJobStepJSON) {
	steps := a.ciJobStepsJSON(proj, job)
	if len(steps) == 0 {
		return nil, nil
	}
	out := &ciGraphJSON{Jobs: steps}
	path := a.ciWorkflowPath(proj, job)
	if path != "" && !strings.HasSuffix(path, ".sh") {
		if body, _, err := forge.ReadBlob(a.gitDir(), a.projectRepo(proj), job.SHA, path); err == nil {
			if g := ci.ParseWorkflowGraph(body); g.Concurrency != nil {
				out.Concurrency = &ciConcurrencyJSON{
					Group:            g.Concurrency.Group,
					CancelInProgress: g.Concurrency.CancelInProgress,
				}
			}
		}
	}
	return out, steps
}

func (a *App) ciJobStepsJSON(proj store.Project, job store.CiJob) []ciJobStepJSON {
	if persisted := ci.ParseJobStepsJSON(job.JobsJSON); len(persisted) > 0 {
		return jobStepsToJSON(persisted)
	}
	wf := strings.TrimSpace(job.Workflow)
	if wf == "" {
		wf = ciWorkflow
	}
	path := a.ciWorkflowPath(proj, job)
	if path == "" || strings.HasSuffix(path, ".sh") {
		return nil
	}
	body, _, err := forge.ReadBlob(a.gitDir(), a.projectRepo(proj), job.SHA, path)
	if err != nil || strings.TrimSpace(body) == "" {
		return nil
	}
	logBody := a.ciJobLogBody(proj, job)
	steps := ci.BuildJobSteps(body, logBody, string(job.Status))
	if len(steps) == 0 {
		return nil
	}
	return jobStepsToJSON(steps)
}

func jobStepsToJSON(steps []ci.JobStep) []ciJobStepJSON {
	out := make([]ciJobStepJSON, 0, len(steps))
	for _, j := range steps {
		st := strings.TrimSpace(j.Status)
		if st == "" {
			st = "pending"
		}
		out = append(out, ciJobStepJSON{
			ID: j.ID, Name: j.Name, Status: st, Needs: append([]string(nil), j.Needs...),
		})
	}
	return out
}

func (a *App) ciPersistJobSteps(proj store.Project, job *store.CiJob, logBody, runStatus string) {
	path := a.ciWorkflowPath(proj, *job)
	if path == "" || strings.HasSuffix(path, ".sh") {
		return
	}
	body, _, err := forge.ReadBlob(a.gitDir(), a.projectRepo(proj), job.SHA, path)
	if err != nil || strings.TrimSpace(body) == "" {
		return
	}
	steps := ci.BuildJobSteps(body, logBody, runStatus)
	job.JobsJSON = ci.MarshalJobSteps(steps)
}

func (a *App) ciRunSnapshots(proj store.Project, jobs []store.CiJob) []ci.RunSnapshot {
	latest := map[string]store.CiJob{}
	for _, j := range jobs {
		wf := strings.TrimSpace(j.Workflow)
		if wf == "" {
			wf = ciWorkflow
		}
		if _, seen := latest[wf]; !seen {
			latest[wf] = j
		}
	}
	out := make([]ci.RunSnapshot, 0, len(latest))
	for wf, j := range latest {
		steps := a.ciJobStepsJSON(proj, j)
		js := make([]ci.JobStep, 0, len(steps))
		for _, s := range steps {
			js = append(js, ci.JobStep{ID: s.ID, Name: s.Name, Status: s.Status, Needs: s.Needs})
		}
		out = append(out, ci.RunSnapshot{
			Workflow: wf,
			Status:   string(j.Status),
			Steps:    js,
		})
	}
	return out
}

func (a *App) ciWorkflowPath(proj store.Project, job store.CiJob) string {
	wf := strings.TrimSpace(job.Workflow)
	if wf == "" {
		wf = ciWorkflow
	}
	return ci.ResolveWorkflowPath(a.gitDir(), a.projectRepo(proj), job.SHA, wf)
}

func (a *App) ciJobLogBody(proj store.Project, job store.CiJob) string {
	if job.LogRel == "" {
		return ""
	}
	b, err := a.readCiFile(a.projectRepo(proj), job.LogRel)
	if err != nil {
		return ""
	}
	return b
}

func (a *App) ciLogStepsJSON(logBody string) []ciLogStepJSON {
	parsed := ci.ParseLogSteps(logBody)
	out := make([]ciLogStepJSON, 0, len(parsed))
	for _, s := range parsed {
		out = append(out, ciLogStepJSON{
			Name: s.Name, Status: s.Status, JobName: s.JobName,
			DurationMs: s.Duration, LogStart: s.LogStart, LogEnd: s.LogEnd,
		})
	}
	return out
}

func (a *App) ciFailFastJSON(logBody string, steps []ciLogStepJSON) *ciFailFastJSON {
	parsed := make([]ci.LogStep, 0, len(steps))
	for _, s := range steps {
		parsed = append(parsed, ci.LogStep{
			Name: s.Name, Status: s.Status, JobName: s.JobName,
			Duration: s.DurationMs, LogStart: s.LogStart, LogEnd: s.LogEnd,
		})
	}
	failed := ci.LastFailedStep(parsed)
	if failed == nil {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(logBody, "\r\n", "\n"), "\n")
	start := failed.LogStart
	end := failed.LogEnd
	if start < 0 {
		start = 0
	}
	if end > len(lines) {
		end = len(lines)
	}
	// ~30 linhas finais do step falho.
	excerptStart := start
	if end-excerptStart > 30 {
		excerptStart = end - 30
	}
	excerpt := strings.Join(lines[excerptStart:end], "\n")
	return &ciFailFastJSON{
		StepName: failed.Name,
		JobName:  failed.JobName,
		LogStart: excerptStart,
		LogEnd:   end,
		Excerpt:  excerpt,
	}
}

func (a *App) ciAnnotationsJSON(jobID uint) []ciAnnotationJSON {
	var rows []store.CiAnnotation
	if err := a.Store.DB.Where("ci_job_id = ?", jobID).Order("id asc").Limit(ci.MaxAnnotations).Find(&rows).Error; err != nil {
		return nil
	}
	out := make([]ciAnnotationJSON, 0, len(rows))
	for _, r := range rows {
		out = append(out, ciAnnotationJSON{
			Level: r.Level, Message: r.Message, Title: r.Title, Path: r.Path,
			StartLine: r.StartLine, EndLine: r.EndLine, StartColumn: r.StartColumn, EndColumn: r.EndColumn,
			JobName: r.JobName, StepName: r.StepName,
		})
	}
	return out
}

func (a *App) persistCiAnnotations(job store.CiJob, log string) {
	parsed := ci.ParseLogAnnotations(log)
	_ = a.Store.DB.Where("ci_job_id = ?", job.ID).Delete(&store.CiAnnotation{}).Error
	if len(parsed) == 0 {
		return
	}
	rows := make([]store.CiAnnotation, 0, len(parsed))
	for _, p := range parsed {
		rows = append(rows, store.CiAnnotation{
			CiJobID: job.ID, Level: string(p.Level), Message: p.Message, Title: p.Title,
			Path: p.Path, StartLine: p.StartLine, EndLine: p.EndLine,
			StartColumn: p.StartColumn, EndColumn: p.EndColumn,
			JobName: p.JobName, StepName: p.StepName, Raw: p.Raw,
		})
	}
	_ = a.Store.DB.Create(&rows).Error
}

func (a *App) enqueuePushJobs(proj store.Project, updates []forge.RefUpdate, actor string) {
	for _, u := range updates {
		if forge.IsZeroOID(u.NewHex) {
			continue
		}
		trigger := ciTriggerPush
		switch {
		case strings.HasPrefix(u.Ref, "refs/heads/"):
			trigger = ciTriggerPush
		case strings.HasPrefix(u.Ref, "refs/tags/"):
			trigger = ciTriggerPush // Matches trata tag via OnTag
		default:
			continue
		}
		branch := strings.TrimPrefix(u.Ref, "refs/heads/")
		mrNumber := a.openMRNumberForBranch(proj, branch)
		if mrNumber != nil {
			a.enqueueMatchingWorkflows(proj, ciTriggerMR, u.Ref, u.NewHex, mrNumber, actor, store.CiPending)
			continue
		}
		a.enqueueMatchingWorkflows(proj, trigger, u.Ref, u.NewHex, nil, actor, store.CiPending)
	}
	a.applyBranchStarted(proj, updates)
	a.dispatchPushWebhooks(proj, updates, actor)
}

func (a *App) dispatchPushWebhooks(proj store.Project, updates []forge.RefUpdate, actor string) {
	for _, u := range updates {
		if forge.IsZeroOID(u.NewHex) && forge.IsZeroOID(u.OldHex) {
			continue
		}
		if !strings.HasPrefix(u.Ref, "refs/heads/") && !strings.HasPrefix(u.Ref, "refs/tags/") {
			continue
		}
		a.dispatchWebhooks(proj, store.WebhookEventPush, map[string]any{
			"ref":    u.Ref,
			"before": u.OldHex,
			"after":  u.NewHex,
			"pusher": strings.TrimSpace(actor),
		})
	}
}

func (a *App) enqueueCiJob(proj store.Project, trigger, ref, sha string, mrNumber *uint) {
	a.enqueueMatchingWorkflows(proj, trigger, ref, sha, mrNumber, "", store.CiPending)
}

type dispatchWorkflowRequest struct {
	Ref    string            `json:"ref"`
	Inputs map[string]string `json:"inputs"`
}

func (a *App) handleDispatchWorkflow(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para executar workflow"})
		return
	}
	name := strings.TrimSpace(c.Param("workflow"))
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workflow obrigatório"})
		return
	}
	var req dispatchWorkflowRequest
	if c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "payload inválido"})
			return
		}
	}
	ref := strings.TrimSpace(req.Ref)
	if ref == "" {
		ref = "main"
	}
	sha, err := forge.RevParse(a.gitDir(), a.projectRepo(proj), ref)
	if err != nil && ref == "main" {
		ref = "master"
		sha, err = forge.RevParse(a.gitDir(), a.projectRepo(proj), ref)
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ref não encontrada"})
		return
	}
	all, err := ci.Discover(a.gitDir(), a.projectRepo(proj), sha)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "falha ao ler workflows"})
		return
	}
	var selected *ci.Workflow
	for i := range all {
		if all[i].Name == name {
			selected = &all[i]
			break
		}
	}
	if selected == nil || !selected.OnDispatch {
		c.JSON(http.StatusBadRequest, gin.H{"error": "workflow não aceita workflow_dispatch"})
		return
	}
	job := a.enqueueCiJobAs(proj, ciTriggerDispatch, "refs/heads/"+ref, sha, nil, user.Username, store.CiPending, name)
	if job == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao enfileirar workflow"})
		return
	}
	if len(req.Inputs) > 0 {
		cleaned := make(map[string]string, len(req.Inputs))
		for k, v := range req.Inputs {
			k = strings.TrimSpace(k)
			if k == "" {
				continue
			}
			cleaned[k] = v
		}
		if len(cleaned) > 0 {
			raw, err := json.Marshal(cleaned)
			if err == nil {
				job.InputsJSON = string(raw)
				_ = a.Store.DB.Model(job).Update("inputs_json", job.InputsJSON).Error
			}
		}
	}
	c.JSON(http.StatusCreated, a.ciJobJSONFor(proj, user, *job))
}

// enqueueMatchingWorkflows cria um CiJob por workflow cujo on: casa (Fase 69).
func (a *App) enqueueMatchingWorkflows(proj store.Project, trigger, ref, sha string, mrNumber *uint, actor string, status store.CiJobStatus) []*store.CiJob {
	sha = strings.TrimSpace(sha)
	ref = strings.TrimSpace(ref)
	if sha == "" || ref == "" || forge.IsZeroOID(sha) {
		return nil
	}
	all, err := ci.Discover(a.gitDir(), a.projectRepo(proj), sha)
	if err != nil || len(all) == 0 {
		if j := a.enqueueCiJobAs(proj, trigger, ref, sha, mrNumber, actor, status, ciWorkflow); j != nil {
			return []*store.CiJob{j}
		}
		return nil
	}
	matched := ci.Matching(all, trigger, ref)
	if len(matched) == 0 {
		return nil
	}
	out := make([]*store.CiJob, 0, len(matched))
	for _, wf := range matched {
		if j := a.enqueueCiJobAs(proj, trigger, ref, sha, mrNumber, actor, status, wf.Name); j != nil {
			out = append(out, j)
		}
	}
	return out
}

func (a *App) enqueueCiJobAs(proj store.Project, trigger, ref, sha string, mrNumber *uint, actor string, status store.CiJobStatus, workflow ...string) *store.CiJob {
	sha = strings.TrimSpace(sha)
	ref = strings.TrimSpace(ref)
	if sha == "" || ref == "" || forge.IsZeroOID(sha) {
		return nil
	}
	if !status.Valid() {
		status = store.CiPending
	}
	wfName := ciWorkflow
	if len(workflow) > 0 && strings.TrimSpace(workflow[0]) != "" {
		wfName = strings.TrimSpace(workflow[0])
	}
	concurrencyGroup := a.ciConcurrencyGroup(proj, sha, ref, wfName)
	a.cancelConcurrencyInProgress(proj, concurrencyGroup, sha, ref, wfName)
	var last store.CiJob
	number := uint(1)
	if err := a.Store.DB.Where("project_id = ?", proj.ID).Order("number desc").First(&last).Error; err == nil {
		number = last.Number + 1
	}
	job := store.CiJob{
		ProjectID:          proj.ID,
		Number:             number,
		Trigger:            trigger,
		Ref:                ref,
		SHA:                sha,
		MergeRequestNumber: mrNumber,
		Workflow:           wfName,
		Actor:              strings.TrimSpace(actor),
		Status:             status,
		ConcurrencyGroup:   concurrencyGroup,
	}
	if err := a.Store.DB.Create(&job).Error; err != nil {
		return nil
	}
	_ = a.ensureProjectFilesDir(a.projectRepo(proj))
	_ = a.Store.LogAudit("system", "project.ci.enqueue", fmt.Sprintf("%s#%d %s %s", proj.Slug, job.Number, wfName, trigger))
	return &job
}

func (a *App) ciConcurrencyGroup(proj store.Project, sha, ref, wfName string) string {
	if a.gitDir() == "" {
		return ""
	}
	path := ci.ResolveWorkflowPath(a.gitDir(), a.projectRepo(proj), sha, wfName)
	if path == "" || strings.HasSuffix(path, ".sh") {
		return ""
	}
	body, _, err := forge.ReadBlob(a.gitDir(), a.projectRepo(proj), sha, path)
	if err != nil {
		return ""
	}
	group, _ := ci.ConcurrencyPolicy(string(body), ref, wfName)
	return group
}

func (a *App) cancelConcurrencyInProgress(proj store.Project, group, sha, ref, wfName string) {
	if group == "" || a.gitDir() == "" {
		return
	}
	path := ci.ResolveWorkflowPath(a.gitDir(), a.projectRepo(proj), sha, wfName)
	if path == "" {
		return
	}
	body, _, err := forge.ReadBlob(a.gitDir(), a.projectRepo(proj), sha, path)
	if err != nil {
		return
	}
	_, cancel := ci.ConcurrencyPolicy(string(body), ref, wfName)
	if !cancel {
		return
	}
	var stale []store.CiJob
	if err := a.Store.DB.Where(
		"project_id = ? AND concurrency_group = ? AND status IN ?",
		proj.ID, group,
		[]store.CiJobStatus{store.CiPending, store.CiRunning},
	).Find(&stale).Error; err != nil || len(stale) == 0 {
		return
	}
	now := time.Now()
	for i := range stale {
		stale[i].Status = store.CiCanceled
		stale[i].FinishedAt = &now
		stale[i].Error = "superseded by newer run (concurrency cancel-in-progress)"
		_ = a.Store.DB.Save(&stale[i]).Error
	}
}

func (a *App) runnerMatchesProject(srv store.MeshServer, proj store.Project) bool {
	if srv.Role != store.ServerRoleRunner {
		return false
	}
	wanted := proj.Runners
	if len(wanted) == 0 {
		return true
	}
	labels := append([]string{}, srv.Labels...)
	labels = append(labels, srv.Hostname, srv.Name)
	have := map[string]struct{}{}
	for _, l := range labels {
		have[strings.ToLower(strings.TrimSpace(l))] = struct{}{}
	}
	for _, w := range wanted {
		w = strings.ToLower(strings.TrimSpace(w))
		if w == "" {
			continue
		}
		if _, ok := have[w]; ok {
			return true
		}
	}
	return false
}

func (a *App) runnerByToken(token string) (store.MeshServer, bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return store.MeshServer{}, false
	}
	var rows []store.MeshServer
	if err := a.Store.DB.Where("role = ? AND runner_token_hash <> ''", store.ServerRoleRunner).Find(&rows).Error; err != nil {
		return store.MeshServer{}, false
	}
	for _, s := range rows {
		ok, err := auth.VerifyPassword(s.RunnerTokenHash, token)
		if err == nil && ok {
			return s, true
		}
	}
	return store.MeshServer{}, false
}

func (a *App) authenticateRunner(c *gin.Context) (store.MeshServer, bool) {
	raw := strings.TrimSpace(c.GetHeader("Authorization"))
	token := ""
	if strings.HasPrefix(strings.ToLower(raw), "bearer ") {
		token = strings.TrimSpace(raw[7:])
	}
	if token == "" {
		if _, pass, ok := c.Request.BasicAuth(); ok {
			token = pass
		}
	}
	srv, ok := a.runnerByToken(token)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "credenciais inválidas"})
		return store.MeshServer{}, false
	}
	ip := net.ParseIP(c.RemoteIP())
	if ip == nil || !a.runnerIPOK(srv, ip) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "runner fora do peer esperado"})
		return store.MeshServer{}, false
	}
	return srv, true
}

func (a *App) runnerIPOK(srv store.MeshServer, ip net.IP) bool {
	if wg := net.ParseIP(strings.TrimSpace(srv.WgIP)); wg != nil && wg.Equal(ip) {
		return true
	}
	if srv.DeviceID == nil {
		return false
	}
	var d store.Device
	if err := a.Store.DB.First(&d, *srv.DeviceID).Error; err != nil {
		return false
	}
	host, _, _ := net.ParseCIDR(d.AllowedIP)
	if host == nil {
		host = net.ParseIP(strings.TrimSuffix(d.AllowedIP, "/32"))
	}
	return host != nil && host.Equal(ip)
}

func (a *App) authenticateGitRunner(c *gin.Context) (store.MeshServer, bool) {
	user, pass, ok := c.Request.BasicAuth()
	if !ok || !strings.EqualFold(user, "runner") {
		return store.MeshServer{}, false
	}
	return a.runnerByToken(pass)
}

func (a *App) handleListCiJobs(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	q := a.Store.DB.Where("project_id = ?", proj.ID)
	if raw := strings.TrimSpace(c.Query("mr")); raw != "" {
		n, err := strconv.ParseUint(raw, 10, 32)
		if err != nil || n == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "mr inválido"})
			return
		}
		q = q.Where("merge_request_number = ?", n)
		// land-pr / watch: ignorar runs de SHAs antigos no mesmo MR (reruns obsoletos).
		var mr store.MergeRequest
		if err := a.Store.DB.Where("project_id = ? AND number = ?", proj.ID, n).First(&mr).Error; err == nil {
			if headSHA, err := forge.RevParse(a.gitDir(), a.projectRepo(proj), mr.SourceBranch); err == nil && headSHA != "" {
				q = q.Where("sha = ?", headSHA)
			}
		}
	}
	if wf := strings.TrimSpace(c.Query("workflow")); wf != "" {
		q = q.Where("workflow = ?", wf)
	}
	if branch := strings.TrimSpace(c.Query("branch")); branch != "" {
		q = q.Where("ref = ? OR ref = ?", "refs/heads/"+branch, branch)
	}
	if event := strings.TrimSpace(c.Query("event")); event != "" {
		switch event {
		case "push":
			q = q.Where("trigger = ?", ciTriggerPush)
		case "pull_request", "mr":
			q = q.Where("trigger = ?", ciTriggerMR)
		case "workflow_dispatch", "dispatch":
			q = q.Where("trigger = ?", ciTriggerDispatch)
		}
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		switch status {
		case "in_progress", "running":
			q = q.Where("status IN ?", []store.CiJobStatus{store.CiPending, store.CiRunning, store.CiAwaitingApproval})
		case "failed":
			q = q.Where("status = ?", store.CiFailed)
		case "success":
			q = q.Where("status = ?", store.CiSuccess)
		default:
			q = q.Where("status = ?", store.CiJobStatus(status))
		}
	}
	if v := c.Query("exclude_in_progress"); v == "1" || strings.EqualFold(v, "true") {
		q = q.Where("status NOT IN ?", []store.CiJobStatus{store.CiPending, store.CiRunning, store.CiAwaitingApproval})
	}
	pg := parsePage(c)
	var total int64
	if err := q.Model(&store.CiJob{}).Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	var rows []store.CiJob
	if err := pg.apply(q.Order("number desc")).Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]ciJobJSON, 0, len(rows))
	for _, j := range rows {
		items = append(items, a.ciJobJSONFor(proj, user, j))
	}
	c.JSON(http.StatusOK, gin.H{
		"items":     items,
		"workflows": a.listWorkflowJSON(proj, nil),
		"total":     total,
		"page":      pg.Page,
		"per_page":  pg.PerPage,
	})
}

func (a *App) listWorkflowJSON(proj store.Project, jobs []store.CiJob) []ciWorkflowJSON {
	seen := map[string]ciWorkflowJSON{}
	sha := ""
	for _, j := range jobs {
		if sha == "" && j.SHA != "" {
			sha = j.SHA
		}
		name := strings.TrimSpace(j.Workflow)
		if name == "" {
			name = ciWorkflow
		}
		if _, ok := seen[name]; !ok {
			path := ci.ResolveWorkflowPath(a.gitDir(), a.projectRepo(proj), sha, name)
			if path == "" {
				path = ".github/workflows/" + name + ".yml"
			}
			seen[name] = ciWorkflowJSON{Name: name, Path: path}
		}
	}
	if sha == "" {
		for _, branch := range []string{"main", "master"} {
			if resolved, err := forge.RevParse(a.gitDir(), a.projectRepo(proj), branch); err == nil {
				sha = resolved
				break
			}
		}
	}
	if discovered, err := ci.Discover(a.gitDir(), a.projectRepo(proj), sha); err == nil {
		for _, wf := range discovered {
			seen[wf.Name] = ciWorkflowJSON{Name: wf.Name, Path: wf.Path}
		}
	}
	if len(seen) == 0 {
		return []ciWorkflowJSON{{Name: ciWorkflow, Path: ciWorkflowPath}}
	}
	out := make([]ciWorkflowJSON, 0, len(seen))
	for _, w := range seen {
		out = append(out, w)
	}
	return out
}

func (a *App) loadCiJob(c *gin.Context) (store.Project, store.User, store.CiJob, bool) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return store.Project{}, store.User{}, store.CiJob{}, false
	}
	var n uint
	if _, err := parseUintParam(c, "n", &n); err != nil || n == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "job inválido"})
		return proj, user, store.CiJob{}, false
	}
	var job store.CiJob
	if err := a.Store.DB.Where("project_id = ? AND number = ?", proj.ID, n).First(&job).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "job não encontrado"})
		return proj, user, store.CiJob{}, false
	}
	return proj, user, job, true
}

func (a *App) handleGetCiJob(c *gin.Context) {
	proj, user, job, ok := a.loadCiJob(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, a.ciJobJSONFor(proj, user, job))
}

func (a *App) handleGetCiJobAnnotations(c *gin.Context) {
	_, _, job, ok := a.loadCiJob(c)
	if !ok {
		return
	}
	items := a.ciAnnotationsJSON(job.ID)
	if len(items) == 0 && job.LogRel != "" {
		// Fallback: parse log for jobs antigos sem persistência.
		var proj store.Project
		_ = a.Store.DB.First(&proj, job.ProjectID)
		if body, err := a.readCiFile(a.projectRepo(proj), job.LogRel); err == nil {
			for _, p := range ci.ParseLogAnnotations(string(body)) {
				items = append(items, ciAnnotationJSON{
					Level: string(p.Level), Message: p.Message, Title: p.Title, Path: p.Path,
					StartLine: p.StartLine, EndLine: p.EndLine, StartColumn: p.StartColumn, EndColumn: p.EndColumn,
					JobName: p.JobName, StepName: p.StepName,
				})
			}
		}
	}
	errors, warnings := 0, 0
	for _, it := range items {
		switch it.Level {
		case "error":
			errors++
		case "warning":
			warnings++
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "error_count": errors, "warning_count": warnings})
}

func (a *App) handleGetCiJobLog(c *gin.Context) {
	proj, _, job, ok := a.loadCiJob(c)
	if !ok {
		return
	}
	body, err := a.readCiFile(a.projectRepo(proj), job.LogRel)
	if err != nil {
		if strings.TrimSpace(c.Query("since")) != "" || c.Query("stream") == "1" || wantsSSE(c) {
			c.JSON(http.StatusOK, gin.H{
				"content":  "",
				"offset":   0,
				"next":     0,
				"complete": job.Status.Terminal(),
				"size":     0,
			})
			return
		}
		c.JSON(http.StatusNotFound, gin.H{"error": "log indisponível"})
		return
	}
	if wantsSSE(c) || c.Query("stream") == "1" {
		a.streamCiJobLog(c, proj, job, body)
		return
	}
	if raw := strings.TrimSpace(c.Query("since")); raw != "" {
		since, err := strconv.Atoi(raw)
		if err != nil || since < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "since inválido"})
			return
		}
		if since > len(body) {
			since = len(body)
		}
		chunk := body[since:]
		c.JSON(http.StatusOK, gin.H{
			"content":  chunk,
			"offset":   since,
			"next":     len(body),
			"complete": job.Status.Terminal(),
			"size":     len(body),
		})
		return
	}
	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.String(http.StatusOK, body)
}

func wantsSSE(c *gin.Context) bool {
	accept := strings.ToLower(c.GetHeader("Accept"))
	return strings.Contains(accept, "text/event-stream")
}

func (a *App) streamCiJobLog(c *gin.Context, proj store.Project, job store.CiJob, initial string) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Status(http.StatusOK)
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "stream indisponível"})
		return
	}
	writeEvent := func(event string, payload any) {
		b, _ := json.Marshal(payload)
		_, _ = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event, b)
		flusher.Flush()
	}
	next := 0
	if initial != "" {
		writeEvent("log", gin.H{"content": initial, "offset": 0, "next": len(initial)})
		next = len(initial)
	}
	if job.Status.Terminal() {
		writeEvent("done", gin.H{"complete": true, "next": next})
		return
	}
	ticker := time.NewTicker(1500 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(5 * time.Minute)
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-deadline:
			writeEvent("done", gin.H{"complete": false, "next": next})
			return
		case <-ticker.C:
			var fresh store.CiJob
			if err := a.Store.DB.First(&fresh, job.ID).Error; err != nil {
				writeEvent("done", gin.H{"complete": true, "next": next})
				return
			}
			body, err := a.readCiFile(a.projectRepo(proj), fresh.LogRel)
			if err == nil && len(body) > next {
				chunk := body[next:]
				writeEvent("log", gin.H{"content": chunk, "offset": next, "next": len(body)})
				next = len(body)
			}
			logBody := body
			if err != nil {
				logBody = ""
			}
			writeEvent("meta", gin.H{
				"status":      string(fresh.Status),
				"steps":       a.ciLogStepsJSON(logBody),
				"annotations": a.ciAnnotationsJSON(fresh.ID),
			})
			if fresh.Status.Terminal() {
				writeEvent("done", gin.H{"complete": true, "next": next, "status": string(fresh.Status)})
				return
			}
		}
	}
}

func (a *App) handleGetCiJobSteps(c *gin.Context) {
	proj, _, job, ok := a.loadCiJob(c)
	if !ok {
		return
	}
	logBody := a.ciJobLogBody(proj, job)
	steps := a.ciLogStepsJSON(logBody)
	jobName := strings.TrimSpace(c.Param("jobName"))
	if jobName == "" {
		jobName = strings.TrimSpace(c.Query("job"))
	}
	if jobName != "" {
		filtered := ci.StepsForJob(toCILogSteps(steps), jobName)
		steps = make([]ciLogStepJSON, 0, len(filtered))
		for _, s := range filtered {
			steps = append(steps, ciLogStepJSON{
				Name: s.Name, Status: s.Status, JobName: s.JobName,
				DurationMs: s.Duration, LogStart: s.LogStart, LogEnd: s.LogEnd,
			})
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": steps, "fail_fast": a.ciFailFastJSON(logBody, steps)})
}

func toCILogSteps(in []ciLogStepJSON) []ci.LogStep {
	out := make([]ci.LogStep, 0, len(in))
	for _, s := range in {
		out = append(out, ci.LogStep{
			Name: s.Name, Status: s.Status, JobName: s.JobName,
			Duration: s.DurationMs, LogStart: s.LogStart, LogEnd: s.LogEnd,
		})
	}
	return out
}

func (a *App) handleGetCiJobArtifact(c *gin.Context) {
	proj, _, job, ok := a.loadCiJob(c)
	if !ok {
		return
	}
	path, err := a.ciAbs(a.projectRepo(proj), job.ArtifactRel)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "artifact indisponível"})
		return
	}
	c.FileAttachment(path, filepath.Base(path))
}

func (a *App) handleCancelCiJob(c *gin.Context) {
	proj, user, job, ok := a.loadCiJob(c)
	if !ok {
		return
	}
	if !store.HasProduct(user.Role, user.Products, store.ProductForge) {
		role, member := a.projectMemberRole(user, proj)
		if !member || role.Rank() < store.ProjectRoleMaintainer.Rank() {
			c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para cancelar"})
			return
		}
	}
	if job.Status.Terminal() {
		c.JSON(http.StatusConflict, gin.H{"error": "job já encerrado"})
		return
	}
	now := time.Now()
	job.Status = store.CiCanceled
	job.FinishedAt = &now
	if err := a.Store.DB.Save(&job).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.ci.cancel", fmt.Sprintf("%s#%d", proj.Slug, job.Number))
	c.JSON(http.StatusOK, a.ciJobJSONFor(proj, user, job))
}

func (a *App) handleApproveCiJob(c *gin.Context) {
	proj, user, job, ok := a.loadCiJob(c)
	if !ok {
		return
	}
	if !a.canApproveCi(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para aprovar"})
		return
	}
	if job.Status != store.CiAwaitingApproval {
		c.JSON(http.StatusConflict, gin.H{"error": "run não está aguardando aprovação"})
		return
	}
	job.Status = store.CiPending
	if err := a.Store.DB.Save(&job).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.ci.approve", fmt.Sprintf("%s#%d", proj.Slug, job.Number))
	c.JSON(http.StatusOK, a.ciJobJSONFor(proj, user, job))
}

func (a *App) handleRerunCiJob(c *gin.Context) {
	proj, user, job, ok := a.loadCiJob(c)
	if !ok {
		return
	}
	if !a.canApproveCi(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão para reexecutar"})
		return
	}
	if !job.Status.Terminal() {
		c.JSON(http.StatusConflict, gin.H{"error": "só é possível reexecutar um run encerrado"})
		return
	}
	next := a.enqueueCiJobAs(proj, job.Trigger, job.Ref, job.SHA, job.MergeRequestNumber, user.Username, store.CiPending, job.Workflow)
	if next == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.ci.rerun", fmt.Sprintf("%s#%d→%d", proj.Slug, job.Number, next.Number))
	c.JSON(http.StatusCreated, a.ciJobJSONFor(proj, user, *next))
}

func (a *App) handleListProjectRunners(c *gin.Context) {
	proj, _, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	var rows []store.MeshServer
	if err := a.Store.DB.Where("role = ?", store.ServerRoleRunner).Order("hostname").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]ciRunnerJSON, 0)
	for _, s := range rows {
		if !a.runnerMatchesProject(s, proj) {
			continue
		}
		items = append(items, ciRunnerJSON{
			Hostname: s.Hostname,
			Name:     s.Name,
			Status:   s.Status,
			Labels:   s.Labels,
			WgIP:     s.WgIP,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleCiClaim(c *gin.Context) {
	srv, ok := a.authenticateRunner(c)
	if !ok {
		return
	}
	var pending []store.CiJob
	if err := a.Store.DB.Where("status = ?", store.CiPending).Order("id").Limit(50).Find(&pending).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	for _, job := range pending {
		var proj store.Project
		if err := a.Store.DB.First(&proj, job.ProjectID).Error; err != nil {
			continue
		}
		if !a.runnerMatchesProject(srv, proj) {
			continue
		}
		now := time.Now()
		rid := srv.ID
		result := a.Store.DB.Model(&store.CiJob{}).
			Where("id = ? AND status = ?", job.ID, store.CiPending).
			Updates(map[string]any{
				"status":     store.CiRunning,
				"runner_id":  rid,
				"started_at": now,
			})
		if result.Error != nil || result.RowsAffected == 0 {
			continue
		}
		job.Status = store.CiRunning
		job.RunnerID = &rid
		job.StartedAt = &now
		token := ""
		wfPath := ci.ResolveWorkflowPath(a.gitDir(), a.projectRepo(proj), job.SHA, job.Workflow)
		if a.ciScriptWantsPackagesToken(proj, job.SHA, wfPath) {
			token = a.issuePackagesTokenForJob(job, proj)
		}
		c.JSON(http.StatusOK, ciClaimJSON{
			ID:            job.ID,
			ciJobJSON:     a.ciJobJSON(job),
			Slug:          a.projectRepo(proj),
			CloneURL:      a.projectCloneURL(proj),
			WorkflowPath:  wfPath,
			ActEvent:      ci.ActEvent(job.Trigger),
			PackagesToken: token,
			Secrets:       a.projectCiEnvs(proj.ID, job.Environment, true),
			Variables:     a.projectCiEnvs(proj.ID, job.Environment, false),
			Inputs:        ciJobDispatchInputs(job),
			ActPlatforms:  proj.ActPlatforms,
		})
		return
	}
	c.JSON(http.StatusNoContent, nil)
}

func ciJobDispatchInputs(job store.CiJob) map[string]string {
	raw := strings.TrimSpace(job.InputsJSON)
	if raw == "" {
		return nil
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(raw), &m); err != nil || len(m) == 0 {
		return nil
	}
	return m
}

// projectCiEnvs entrega secrets/vars de repositório (environment_id IS NULL).
// Se environmentName for não-vazio e existir ProjectEnvironment homônimo, mescla
// os ENVs desse ambiente (override). O runner/act ainda não preenche
// CiJob.Environment — sem nome no job, secrets de environment são omitidos.
func (a *App) projectCiEnvs(projectID uint, environmentName string, secret bool) map[string]string {
	out := map[string]string{}
	var rows []store.ProjectEnv
	if err := a.Store.DB.Where("project_id = ? AND secret = ? AND environment_id IS NULL", projectID, secret).Find(&rows).Error; err != nil {
		return nil
	}
	for _, e := range rows {
		if store.ValidProjectEnvName(e.Name) && !store.BlockedProjectEnvName(e.Name) && store.ValidProjectEnvValue(e.Value) {
			out[e.Name] = e.Value
		}
	}
	name := store.NormalizeEnvironmentName(environmentName)
	if name == "" || !store.ValidEnvironmentName(name) {
		return out
	}
	var env store.ProjectEnvironment
	if err := a.Store.DB.Where("project_id = ? AND name = ?", projectID, name).First(&env).Error; err != nil {
		return out
	}
	var envRows []store.ProjectEnv
	if err := a.Store.DB.Where("project_id = ? AND secret = ? AND environment_id = ?", projectID, secret, env.ID).Find(&envRows).Error; err != nil {
		return out
	}
	for _, e := range envRows {
		if store.ValidProjectEnvName(e.Name) && !store.BlockedProjectEnvName(e.Name) && store.ValidProjectEnvValue(e.Value) {
			out[e.Name] = e.Value
		}
	}
	return out
}

// issuePackagesTokenForJob emite um JWE curto amarrado ao <org>/<slug>
// do job, só se o actor existir. Sem fallback para owner.
func (a *App) issuePackagesTokenForJob(job store.CiJob, proj store.Project) string {
	if a == nil || a.Tokens == nil {
		return ""
	}
	var u store.User
	name := strings.TrimSpace(job.Actor)
	if name == "" {
		return ""
	}
	if err := a.Store.DB.Where("username = ?", name).First(&u).Error; err != nil {
		return ""
	}
	repo := a.projectRepo(proj)
	if repo == "" {
		return ""
	}
	tok, err := a.Tokens.IssuePackages(u.ID, u.Username, u.Role, repo)
	if err != nil {
		return ""
	}
	return tok
}

func (a *App) ciScriptWantsPackagesToken(proj store.Project, sha, scriptPath string) bool {
	if a.gitDir() == "" || strings.TrimSpace(sha) == "" {
		return false
	}
	path := strings.TrimSpace(scriptPath)
	if path == "" {
		path = ciWorkflowPath
	}
	body, _, err := forge.ReadBlob(a.gitDir(), a.projectRepo(proj), sha, path)
	if err != nil {
		return false
	}
	return strings.Contains(string(body), "XVPN_PACKAGES_TOKEN")
}

func (a *App) loadRunnerJob(c *gin.Context, srv store.MeshServer) (store.Project, store.CiJob, bool) {
	var id uint
	if _, err := parseUintParam(c, "id", &id); err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return store.Project{}, store.CiJob{}, false
	}
	var job store.CiJob
	if err := a.Store.DB.First(&job, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "job não encontrado"})
		return store.Project{}, store.CiJob{}, false
	}
	if job.RunnerID == nil || *job.RunnerID != srv.ID || job.Status != store.CiRunning {
		c.JSON(http.StatusForbidden, gin.H{"error": "job de outro runner"})
		return store.Project{}, store.CiJob{}, false
	}
	var proj store.Project
	if err := a.Store.DB.First(&proj, job.ProjectID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "projeto não encontrado"})
		return store.Project{}, store.CiJob{}, false
	}
	return proj, job, true
}

func (a *App) handleCiLog(c *gin.Context) {
	srv, ok := a.authenticateRunner(c)
	if !ok {
		return
	}
	proj, job, ok := a.loadRunnerJob(c, srv)
	if !ok {
		return
	}
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, maxCiLogBytes+1))
	if err != nil || len(body) > maxCiLogBytes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "log inválido"})
		return
	}
	rel := fmt.Sprintf("ci/%d/job.log", job.Number)
	chunk := redactCiSecrets(string(body))
	appendMode := c.Query("append") == "1" ||
		strings.EqualFold(c.GetHeader("X-CI-Log-Append"), "1") ||
		strings.EqualFold(c.GetHeader("X-CI-Log-Mode"), "append")
	var final string
	if appendMode {
		existing, _ := a.readCiFile(a.projectRepo(proj), rel)
		final = existing + chunk
		if len(final) > maxCiLogBytes {
			final = final[len(final)-maxCiLogBytes:]
		}
		if err := a.writeCiFile(a.projectRepo(proj), rel, []byte(final)); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
			return
		}
	} else {
		final = chunk
		if err := a.writeCiFile(a.projectRepo(proj), rel, []byte(final)); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
			return
		}
	}
	job.LogRel = rel
	_ = a.Store.DB.Save(&job).Error
	a.persistCiAnnotations(job, final)
	c.JSON(http.StatusOK, gin.H{"ok": true, "size": len(final), "append": appendMode})
}

func (a *App) handleCiFinish(c *gin.Context) {
	srv, ok := a.authenticateRunner(c)
	if !ok {
		return
	}
	proj, job, ok := a.loadRunnerJob(c, srv)
	if !ok {
		return
	}
	var req ciFinishRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	st := store.CiJobStatus(strings.TrimSpace(req.Status))
	if st != store.CiSuccess && st != store.CiFailed {
		c.JSON(http.StatusBadRequest, gin.H{"error": "status inválido"})
		return
	}
	if req.Log != "" {
		rel := fmt.Sprintf("ci/%d/job.log", job.Number)
		if err := a.writeCiFile(a.projectRepo(proj), rel, []byte(redactCiSecrets(req.Log))); err == nil {
			job.LogRel = rel
		}
	}
	now := time.Now()
	job.Status = st
	job.FinishedAt = &now
	job.Error = redactCiSecrets(strings.TrimSpace(req.Error))
	logBody := redactCiSecrets(req.Log)
	if logBody == "" && job.LogRel != "" {
		logBody = a.ciJobLogBody(proj, job)
	}
	a.ciPersistJobSteps(proj, &job, logBody, string(st))
	if err := a.Store.DB.Save(&job).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if req.Log != "" {
		a.persistCiAnnotations(job, redactCiSecrets(req.Log))
		a.recordSecAlerts(proj, &job, req.Log)
	}
	c.JSON(http.StatusOK, a.ciJobJSONFor(proj, store.User{}, job))
}

func (a *App) handleCiArtifact(c *gin.Context) {
	srv, ok := a.authenticateRunner(c)
	if !ok {
		return
	}
	proj, job, ok := a.loadRunnerJob(c, srv)
	if !ok {
		return
	}
	fh, err := c.FormFile("file")
	if err != nil || fh == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "arquivo obrigatório"})
		return
	}
	src, err := fh.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "arquivo inválido"})
		return
	}
	defer src.Close()
	body, err := io.ReadAll(io.LimitReader(src, 32<<20+1))
	if err != nil || len(body) > 32<<20 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "artifact grande demais"})
		return
	}
	name := filepath.Base(fh.Filename)
	if name == "." || name == "/" || strings.Contains(name, "..") {
		name = "artifact.bin"
	}
	rel := fmt.Sprintf("ci/%d/%s", job.Number, name)
	if err := a.writeCiFile(a.projectRepo(proj), rel, body); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	job.ArtifactRel = rel
	_ = a.Store.DB.Save(&job).Error
	switch strings.ToLower(name) {
	case "pages.tar.gz", "pages.tgz", "pages.zip":
		_ = a.publishPagesBytes(a.projectOrgSlug(proj), proj.Slug, name, body)
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (a *App) handleIssueRunnerToken(c *gin.Context) {
	s, ok := a.loadMeshServer(c)
	if !ok {
		return
	}
	if s.Role != store.ServerRoleRunner {
		c.JSON(http.StatusBadRequest, gin.H{"error": "só host com papel runner"})
		return
	}
	plain, err := auth.GenerateRandomPassword()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	hash, err := auth.HashPassword(plain)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	s.RunnerTokenHash = hash
	if err := a.Store.DB.Save(&s).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "compute.runner-token", s.Hostname)
	c.JSON(http.StatusOK, gin.H{"runner_token": plain, "ci_url": ciURLHint})
}

func (a *App) ciAbs(slug, rel string) (string, error) {
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return "", errors.New("vazio")
	}
	return a.driverRoots().ResolveProject(slug, rel)
}

func (a *App) readCiFile(slug, rel string) (string, error) {
	path, err := a.ciAbs(slug, rel)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func (a *App) writeCiFile(slug, rel string, body []byte) error {
	path, err := a.ciAbs(slug, rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}
	return os.WriteFile(path, body, 0o640)
}
