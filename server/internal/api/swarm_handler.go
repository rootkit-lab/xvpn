package api

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/provision"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

const swarmHostConcurrentCap = 1

type swarmMemberJSON struct {
	ID            uint   `json:"id,omitempty"`
	Sort          int    `json:"sort"`
	Org           string `json:"org"`
	Slug          string `json:"slug"`
	Branch        string `json:"branch"`
	Role          string `json:"role,omitempty"`
	InitialPrompt string `json:"initial_prompt,omitempty"`
	IssueNumber   *uint  `json:"issue_number,omitempty"`
	Provider      string `json:"provider,omitempty"`
	Model         string `json:"model,omitempty"`
}

type swarmRunJSON struct {
	MemberID          uint       `json:"member_id"`
	CodespacePublicID string     `json:"codespace_public_id,omitempty"`
	Status            string     `json:"status"`
	Error             string     `json:"error,omitempty"`
	StartedAt         *time.Time `json:"started_at,omitempty"`
	StoppedAt         *time.Time `json:"stopped_at,omitempty"`
	OpenURL           string     `json:"open_url,omitempty"`
	RuntimeURL        string     `json:"runtime_url,omitempty"`
}

type swarmJSON struct {
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Status        string            `json:"status"`
	MaxConcurrent int               `json:"max_concurrent"`
	HostCap       int               `json:"host_cap"`
	Members       []swarmMemberJSON `json:"members"`
	Runs          []swarmRunJSON    `json:"runs,omitempty"`
	LastError     string            `json:"last_error,omitempty"`
	Author        string            `json:"author"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
	StartedAt     *time.Time        `json:"started_at,omitempty"`
	StoppedAt     *time.Time        `json:"stopped_at,omitempty"`
	CanWrite      bool              `json:"can_write,omitempty"`
}

type createSwarmRequest struct {
	Name          string            `json:"name"`
	MaxConcurrent int               `json:"max_concurrent"`
	Members       []swarmMemberJSON `json:"members"`
}

type patchSwarmRequest struct {
	Name          *string            `json:"name"`
	MaxConcurrent *int               `json:"max_concurrent"`
	Members       *[]swarmMemberJSON `json:"members"`
}

func (a *App) handleListProjectSwarms(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	var rows []store.AgentSwarm
	if err := a.Store.DB.Preload("Members", func(db *gorm.DB) *gorm.DB {
		return db.Order("sort asc, id asc")
	}).Preload("CreatedByUser").Where("project_id = ?", proj.ID).Order("created_at desc").Limit(40).Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]swarmJSON, 0, len(rows))
	for _, row := range rows {
		items = append(items, a.swarmJSON(user, proj, row, false))
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "host_cap": swarmHostConcurrentCap})
}

func (a *App) handleCreateSwarm(c *gin.Context) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	var req createSwarmRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || utf8.RuneCountInString(name) > store.MaxSwarmNameRunes {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nome inválido"})
		return
	}
	maxConc := req.MaxConcurrent
	if maxConc <= 0 {
		maxConc = 1
	}
	if maxConc > store.MaxSwarmMembers {
		maxConc = store.MaxSwarmMembers
	}
	members, err := a.normalizeSwarmMembers(req.Members)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	swarm := store.AgentSwarm{
		PublicID:      hex.EncodeToString(raw),
		ProjectID:     proj.ID,
		Name:          name,
		MaxConcurrent: maxConc,
		Status:        store.SwarmStatusDraft,
		CreatedBy:     user.ID,
	}
	if err := a.Store.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&swarm).Error; err != nil {
			return err
		}
		for i := range members {
			members[i].SwarmID = swarm.ID
			members[i].Sort = i
			if err := tx.Create(&members[i]).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.DB.Preload("Members").Preload("CreatedByUser").First(&swarm, swarm.ID)
	_ = a.Store.LogAudit(callerUsername(c), "project.swarm.create", fmt.Sprintf("%s %s", proj.Slug, swarm.PublicID))
	c.JSON(http.StatusCreated, a.swarmJSON(user, proj, swarm, true))
}

func (a *App) handleGetSwarm(c *gin.Context) {
	proj, user, swarm, ok := a.loadSwarm(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, a.swarmJSON(user, proj, swarm, true))
}

func (a *App) handlePatchSwarm(c *gin.Context) {
	proj, user, swarm, ok := a.loadSwarm(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	if swarm.Status == store.SwarmStatusRunning {
		c.JSON(http.StatusConflict, gin.H{"error": "pare o swarm antes de editar"})
		return
	}
	var req patchSwarmRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	updates := map[string]any{}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" || utf8.RuneCountInString(name) > store.MaxSwarmNameRunes {
			c.JSON(http.StatusBadRequest, gin.H{"error": "nome inválido"})
			return
		}
		updates["name"] = name
	}
	if req.MaxConcurrent != nil {
		maxConc := *req.MaxConcurrent
		if maxConc <= 0 {
			maxConc = 1
		}
		if maxConc > store.MaxSwarmMembers {
			maxConc = store.MaxSwarmMembers
		}
		updates["max_concurrent"] = maxConc
	}
	if err := a.Store.DB.Transaction(func(tx *gorm.DB) error {
		if len(updates) > 0 {
			if err := tx.Model(&swarm).Updates(updates).Error; err != nil {
				return err
			}
		}
		if req.Members != nil {
			members, err := a.normalizeSwarmMembers(*req.Members)
			if err != nil {
				return err
			}
			if err := tx.Where("swarm_id = ?", swarm.ID).Delete(&store.AgentSwarmMember{}).Error; err != nil {
				return err
			}
			for i := range members {
				members[i].SwarmID = swarm.ID
				members[i].Sort = i
				if err := tx.Create(&members[i]).Error; err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		if strings.HasPrefix(err.Error(), "membro") || strings.Contains(err.Error(), "model") || strings.Contains(err.Error(), "branch") {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.DB.Preload("Members", func(db *gorm.DB) *gorm.DB {
		return db.Order("sort asc, id asc")
	}).Preload("CreatedByUser").First(&swarm, swarm.ID)
	c.JSON(http.StatusOK, a.swarmJSON(user, proj, swarm, true))
}

func (a *App) handleDeleteSwarm(c *gin.Context) {
	proj, user, swarm, ok := a.loadSwarm(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	if swarm.Status == store.SwarmStatusRunning {
		c.JSON(http.StatusConflict, gin.H{"error": "pare o swarm antes de apagar"})
		return
	}
	if err := a.Store.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("swarm_id = ?", swarm.ID).Delete(&store.AgentSwarmRun{}).Error; err != nil {
			return err
		}
		if err := tx.Where("swarm_id = ?", swarm.ID).Delete(&store.AgentSwarmMember{}).Error; err != nil {
			return err
		}
		return tx.Delete(&swarm).Error
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "project.swarm.delete", fmt.Sprintf("%s %s", proj.Slug, swarm.PublicID))
	c.Status(http.StatusNoContent)
}

func (a *App) handleStartSwarm(c *gin.Context) {
	proj, user, swarm, ok := a.loadSwarm(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	if len(swarm.Members) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "swarm sem membros"})
		return
	}
	cap := swarmEffectiveCap(swarm.MaxConcurrent)
	if a.runningCodespaceCount() >= int64(swarmHostConcurrentCap) {
		c.JSON(http.StatusConflict, gin.H{"error": "teto do host atingido — pare outro codespace remoto"})
		return
	}
	started := 0
	var lastErr error
	for _, member := range swarm.Members {
		if started >= cap {
			break
		}
		memberProj, found := a.findProject(strings.TrimSpace(member.Org), strings.TrimSpace(member.Slug))
		if !found || !a.canSeeProject(user, memberProj) {
			lastErr = fmt.Errorf("membro %s/%s inacessível", member.Org, member.Slug)
			a.recordSwarmRunError(swarm.ID, member.ID, lastErr.Error())
			continue
		}
		if !a.canGitPush(user, memberProj) {
			lastErr = fmt.Errorf("sem permissão em %s/%s", member.Org, member.Slug)
			a.recordSwarmRunError(swarm.ID, member.ID, lastErr.Error())
			continue
		}
		cs, err := a.spawnRemoteCodespace(c, user, memberProj, member.Branch)
		if err != nil {
			lastErr = err
			a.recordSwarmRunError(swarm.ID, member.ID, err.Error())
			continue
		}
		now := time.Now()
		run := store.AgentSwarmRun{
			SwarmID: swarm.ID, MemberID: member.ID,
			CodespacePublicID: cs.PublicID, Status: store.SwarmRunRunning, StartedAt: &now,
		}
		_ = a.Store.DB.Where("swarm_id = ? AND member_id = ?", swarm.ID, member.ID).Delete(&store.AgentSwarmRun{}).Error
		_ = a.Store.DB.Create(&run).Error
		started++
	}
	now := time.Now()
	status := store.SwarmStatusRunning
	lastError := ""
	if started == 0 {
		status = store.SwarmStatusError
		if lastErr != nil {
			lastError = lastErr.Error()
		} else {
			lastError = "nenhum membro iniciou"
		}
	}
	_ = a.Store.DB.Model(&swarm).Updates(map[string]any{
		"status": status, "last_error": lastError, "started_at": now, "stopped_at": nil,
	}).Error
	_ = a.Store.DB.Preload("Members", func(db *gorm.DB) *gorm.DB {
		return db.Order("sort asc, id asc")
	}).Preload("CreatedByUser").First(&swarm, swarm.ID)
	if started > 0 {
		_ = a.Store.LogAudit(callerUsername(c), "project.swarm.start", fmt.Sprintf("%s %s", proj.Slug, swarm.PublicID))
		c.JSON(http.StatusOK, a.swarmJSON(user, proj, swarm, true))
		return
	}
	c.JSON(http.StatusServiceUnavailable, gin.H{"error": lastError, "swarm": a.swarmJSON(user, proj, swarm, true)})
}

func (a *App) handleStopSwarm(c *gin.Context) {
	proj, user, swarm, ok := a.loadSwarm(c)
	if !ok {
		return
	}
	if !a.canGitPush(user, proj) {
		c.JSON(http.StatusForbidden, gin.H{"error": "sem permissão"})
		return
	}
	var runs []store.AgentSwarmRun
	_ = a.Store.DB.Where("swarm_id = ? AND status = ?", swarm.ID, store.SwarmRunRunning).Find(&runs).Error
	for _, run := range runs {
		if run.CodespacePublicID == "" {
			continue
		}
		var cs store.CodeSpace
		if err := a.Store.DB.Where("public_id = ?", run.CodespacePublicID).First(&cs).Error; err != nil {
			continue
		}
		if cs.Kind == store.CodespaceKindRemote && cs.Status == store.CodespaceRunning {
			_ = a.applyCodespace(c.Request.Context(), &cs, "stop", 0, "", "")
			cs.Status = store.CodespaceStopped
			cs.HostPort = 0
			cs.GitTokenHash = ""
			_ = a.Store.DB.Model(&cs).Updates(map[string]any{"status": cs.Status, "host_port": 0, "git_token_hash": ""}).Error
		}
		now := time.Now()
		_ = a.Store.DB.Model(&run).Updates(map[string]any{"status": store.SwarmRunStopped, "stopped_at": now}).Error
	}
	now := time.Now()
	_ = a.Store.DB.Model(&swarm).Updates(map[string]any{
		"status": store.SwarmStatusStopped, "stopped_at": now, "last_error": "",
	}).Error
	_ = a.Store.DB.Preload("Members", func(db *gorm.DB) *gorm.DB {
		return db.Order("sort asc, id asc")
	}).Preload("CreatedByUser").First(&swarm, swarm.ID)
	_ = a.Store.LogAudit(callerUsername(c), "project.swarm.stop", fmt.Sprintf("%s %s", proj.Slug, swarm.PublicID))
	c.JSON(http.StatusOK, a.swarmJSON(user, proj, swarm, true))
}

func (a *App) loadSwarm(c *gin.Context) (store.Project, store.User, store.AgentSwarm, bool) {
	proj, user, ok := a.loadProjectBySlug(c)
	if !ok {
		return store.Project{}, store.User{}, store.AgentSwarm{}, false
	}
	id := strings.TrimSpace(c.Param("id"))
	if id == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return proj, user, store.AgentSwarm{}, false
	}
	var swarm store.AgentSwarm
	q := a.Store.DB.Preload("Members", func(db *gorm.DB) *gorm.DB {
		return db.Order("sort asc, id asc")
	}).Preload("CreatedByUser").Where("project_id = ? AND public_id = ?", proj.ID, id)
	if err := q.First(&swarm).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "swarm não encontrado"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		}
		return proj, user, store.AgentSwarm{}, false
	}
	return proj, user, swarm, true
}

func (a *App) swarmJSON(user store.User, proj store.Project, swarm store.AgentSwarm, withRuns bool) swarmJSON {
	members := make([]swarmMemberJSON, 0, len(swarm.Members))
	for _, m := range swarm.Members {
		members = append(members, swarmMemberJSON{
			ID: m.ID, Sort: m.Sort, Org: m.Org, Slug: m.Slug, Branch: m.Branch,
			Role: m.Role, InitialPrompt: m.InitialPrompt, IssueNumber: m.IssueNumber,
			Provider: m.Provider, Model: m.Model,
		})
	}
	out := swarmJSON{
		ID: swarm.PublicID, Name: swarm.Name, Status: swarm.Status,
		MaxConcurrent: swarm.MaxConcurrent, HostCap: swarmHostConcurrentCap,
		Members: members, LastError: swarm.LastError,
		CreatedAt: swarm.CreatedAt, UpdatedAt: swarm.UpdatedAt,
		StartedAt: swarm.StartedAt, StoppedAt: swarm.StoppedAt,
		CanWrite: a.canGitPush(user, proj),
	}
	if swarm.CreatedByUser.Username != "" {
		out.Author = swarm.CreatedByUser.Username
	}
	if withRuns {
		var runs []store.AgentSwarmRun
		_ = a.Store.DB.Where("swarm_id = ?", swarm.ID).Order("id asc").Find(&runs).Error
		out.Runs = make([]swarmRunJSON, 0, len(runs))
		for _, r := range runs {
			item := swarmRunJSON{
				MemberID: r.MemberID, CodespacePublicID: r.CodespacePublicID,
				Status: r.Status, Error: r.Error, StartedAt: r.StartedAt, StoppedAt: r.StoppedAt,
			}
			if r.CodespacePublicID != "" {
				item.OpenURL = codespaceOpenURL(r.CodespacePublicID)
				var cs store.CodeSpace
				if a.Store.DB.Where("public_id = ?", r.CodespacePublicID).First(&cs).Error == nil && cs.HostPort > 0 {
					item.RuntimeURL = codespaceRuntimeURL(cs.PublicID)
				}
			}
			out.Runs = append(out.Runs, item)
		}
	}
	return out
}

func (a *App) normalizeSwarmMembers(in []swarmMemberJSON) ([]store.AgentSwarmMember, error) {
	if len(in) == 0 {
		return nil, fmt.Errorf("informe ao menos um membro")
	}
	if len(in) > store.MaxSwarmMembers {
		return nil, fmt.Errorf("máximo %d membros", store.MaxSwarmMembers)
	}
	out := make([]store.AgentSwarmMember, 0, len(in))
	for i, m := range in {
		org := strings.TrimSpace(m.Org)
		slug := strings.TrimSpace(m.Slug)
		if org == "" || slug == "" {
			return nil, fmt.Errorf("membro %d: org/slug obrigatórios", i+1)
		}
		branch := strings.TrimSpace(m.Branch)
		if branch == "" {
			branch = "main"
		}
		if !forge.ValidBranchName(branch) {
			return nil, fmt.Errorf("membro %d: branch inválida", i+1)
		}
		prompt := strings.TrimSpace(m.InitialPrompt)
		if utf8.RuneCountInString(prompt) > store.MaxSwarmPromptRunes {
			return nil, fmt.Errorf("membro %d: prompt longo demais", i+1)
		}
		provider := strings.ToLower(strings.TrimSpace(m.Provider))
		model := strings.TrimSpace(m.Model)
		if err := validateSwarmModel(provider, model); err != nil {
			return nil, fmt.Errorf("membro %d: %w", i+1, err)
		}
		out = append(out, store.AgentSwarmMember{
			Org: org, Slug: slug, Branch: branch, Role: strings.TrimSpace(m.Role),
			InitialPrompt: prompt, IssueNumber: m.IssueNumber, Provider: provider, Model: model,
		})
	}
	return out, nil
}

func validateSwarmModel(provider, model string) error {
	if provider == "" && model == "" {
		return nil
	}
	if provider == "" || model == "" {
		return fmt.Errorf("provider e model devem vir juntos ou vazios")
	}
	for _, opt := range llmModelCatalog()[provider] {
		if opt.ID == model {
			return nil
		}
	}
	return fmt.Errorf("model inválido para o provider")
}

func swarmEffectiveCap(maxConcurrent int) int {
	if maxConcurrent <= 0 {
		maxConcurrent = 1
	}
	if maxConcurrent > swarmHostConcurrentCap {
		maxConcurrent = swarmHostConcurrentCap
	}
	return maxConcurrent
}

func (a *App) recordSwarmRunError(swarmID, memberID uint, msg string) {
	run := store.AgentSwarmRun{
		SwarmID: swarmID, MemberID: memberID, Status: store.SwarmRunError, Error: msg,
	}
	_ = a.Store.DB.Where("swarm_id = ? AND member_id = ?", swarmID, memberID).Delete(&store.AgentSwarmRun{}).Error
	_ = a.Store.DB.Create(&run).Error
}

func (a *App) spawnRemoteCodespace(c *gin.Context, user store.User, proj store.Project, branch string) (store.CodeSpace, error) {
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
	if err := a.applyCodespace(c.Request.Context(), &cs, "create", port, tok, cloneURL); err != nil {
		_ = a.Store.DB.Delete(&cs)
		return store.CodeSpace{}, fmt.Errorf("não foi possível iniciar o codespace")
	}
	now := time.Now()
	cs.Status = store.CodespaceRunning
	cs.LastActiveAt = &now
	_ = a.Store.DB.Model(&cs).Updates(map[string]any{"status": cs.Status, "last_active_at": now}).Error
	return cs, nil
}
