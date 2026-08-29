package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/rootkit-lab/xvpn/server/internal/backup"
	"github.com/rootkit-lab/xvpn/server/internal/driver"
	"github.com/rootkit-lab/xvpn/server/internal/store"
	"github.com/rootkit-lab/xvpn/server/internal/wireguard"
)

type backupEngine interface {
	Backup(ctx context.Context, dest backup.Dest, inc backup.Include, staging string, dryRun bool) (backup.Result, error)
	Restore(ctx context.Context, dest backup.Dest, snapshotID, targetDir string, dryRun bool) (backup.Result, error)
}

type backupSettingsJSON struct {
	RetentionDays      int    `json:"retention_days"`
	IncludeMongo       bool   `json:"include_mongo"`
	IncludeMarketplace bool   `json:"include_marketplace"`
	IncludeGit         bool   `json:"include_git"`
	IncludeSocial      bool   `json:"include_social"`
	IncludeHost        bool   `json:"include_host"`
	AutoVPNEnabled     bool   `json:"auto_vpn_enabled"`
	TriggerUsername    string `json:"trigger_username"`
	VPNDebounceMin     int    `json:"vpn_debounce_min"`
	CronEnabled        bool   `json:"cron_enabled"`
	CronHourUTC        int    `json:"cron_hour_utc"`
	CopySharedMongo    bool   `json:"copy_shared_mongo"`
}

type backupStatusJSON struct {
	TriggerUsername   string `json:"trigger_username"`
	TriggerOnline     bool   `json:"trigger_online"`
	LastHandshake     string `json:"last_handshake,omitempty"`
	AutoVPNEnabled    bool   `json:"auto_vpn_enabled"`
	LastAutoAt        string `json:"last_auto_at,omitempty"`
	NextAutoAllowedAt string `json:"next_auto_allowed_at,omitempty"`
	CronEnabled       bool   `json:"cron_enabled"`
	CronHourUTC       int    `json:"cron_hour_utc"`
	DriveOAuthOK      bool   `json:"drive_oauth_ok"`
	SharedPath        string `json:"shared_path"`
}

type backupDestJSON struct {
	ID        uint   `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Endpoint  string `json:"endpoint"`
	Path      string `json:"path"`
	Enabled   bool   `json:"enabled"`
	HasSecret bool   `json:"has_secret"`
	Offsite   bool   `json:"offsite"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type backupJobJSON struct {
	ID            uint   `json:"id"`
	DestinationID uint   `json:"destination_id"`
	Destination   string `json:"destination"`
	DryRun        bool   `json:"dry_run"`
	Status        string `json:"status"`
	SnapshotID    string `json:"snapshot_id,omitempty"`
	Bytes         int64  `json:"bytes"`
	Error         string `json:"error,omitempty"`
	StartedAt     string `json:"started_at,omitempty"`
	FinishedAt    string `json:"finished_at,omitempty"`
	CreatedAt     string `json:"created_at"`
}

type upsertBackupDestRequest struct {
	Name     string           `json:"name"`
	Kind     store.BackupKind `json:"kind"`
	Endpoint string           `json:"endpoint"`
	Path     string           `json:"path"`
	Enabled  *bool            `json:"enabled"`
	Secret   *backup.Secret   `json:"secret"`
}

type patchBackupSettingsRequest struct {
	RetentionDays      *int    `json:"retention_days"`
	IncludeMongo       *bool   `json:"include_mongo"`
	IncludeMarketplace *bool   `json:"include_marketplace"`
	IncludeGit         *bool   `json:"include_git"`
	IncludeSocial      *bool   `json:"include_social"`
	IncludeHost        *bool   `json:"include_host"`
	AutoVPNEnabled     *bool   `json:"auto_vpn_enabled"`
	TriggerUsername    *string `json:"trigger_username"`
	VPNDebounceMin     *int    `json:"vpn_debounce_min"`
	CronEnabled        *bool   `json:"cron_enabled"`
	CronHourUTC        *int    `json:"cron_hour_utc"`
	CopySharedMongo    *bool   `json:"copy_shared_mongo"`
}

type runBackupRequest struct {
	DryRun bool `json:"dry_run"`
}

type restoreBackupRequest struct {
	DryRun    bool   `json:"dry_run"`
	Confirm   bool   `json:"confirm"`
	TargetDir string `json:"target_dir"`
}

func (a *App) backupEngine() backupEngine {
	if a.Backup != nil {
		return a.Backup
	}
	return &backup.Runner{}
}

func (a *App) backupStaging() string {
	if a.Config != nil && a.Config.BackupDir != "" {
		return a.Config.BackupDir
	}
	return "/opt/xvpn/data/backups"
}

func destJSON(d store.BackupDestination) backupDestJSON {
	return backupDestJSON{
		ID:        d.ID,
		Name:      d.Name,
		Kind:      string(d.Kind),
		Endpoint:  d.Endpoint,
		Path:      d.Path,
		Enabled:   d.Enabled,
		HasSecret: strings.TrimSpace(d.Secret) != "",
		Offsite:   d.Kind.Offsite(),
		CreatedAt: d.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: d.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

func jobJSON(j store.BackupJob) backupJobJSON {
	out := backupJobJSON{
		ID:            j.ID,
		DestinationID: j.DestinationID,
		DryRun:        j.DryRun,
		Status:        string(j.Status),
		SnapshotID:    j.SnapshotID,
		Bytes:         j.Bytes,
		Error:         j.Error,
		CreatedAt:     j.CreatedAt.UTC().Format(time.RFC3339),
	}
	if j.Destination != nil {
		out.Destination = j.Destination.Name
	}
	if j.StartedAt != nil {
		out.StartedAt = j.StartedAt.UTC().Format(time.RFC3339)
	}
	if j.FinishedAt != nil {
		out.FinishedAt = j.FinishedAt.UTC().Format(time.RFC3339)
	}
	return out
}

type backupJobJSONExt struct {
	backupJobJSON
	Restore bool   `json:"restore"`
	Trigger string `json:"trigger,omitempty"`
}

func jobJSONFull(j store.BackupJob) backupJobJSONExt {
	return backupJobJSONExt{backupJobJSON: jobJSON(j), Restore: j.Restore, Trigger: j.Trigger}
}

func (a *App) loadBackupSettings() (store.BackupSettings, error) {
	if err := store.SeedBackupSettings(a.Store.DB); err != nil {
		return store.BackupSettings{}, err
	}
	var row store.BackupSettings
	err := a.Store.DB.First(&row, 1).Error
	return row, err
}

func settingsJSON(row store.BackupSettings) backupSettingsJSON {
	return backupSettingsJSON{
		RetentionDays:      row.RetentionDays,
		IncludeMongo:       row.IncludeMongo,
		IncludeMarketplace: row.IncludeMarketplace,
		IncludeGit:         row.IncludeGit,
		IncludeSocial:      row.IncludeSocial,
		IncludeHost:        row.IncludeHost,
		AutoVPNEnabled:     row.AutoVPNEnabled,
		TriggerUsername:    row.TriggerUsername,
		VPNDebounceMin:     row.VPNDebounceMin,
		CronEnabled:        row.CronEnabled,
		CronHourUTC:        row.CronHourUTC,
		CopySharedMongo:    row.CopySharedMongo,
	}
}

func (a *App) handleGetBackupSettings(c *gin.Context) {
	row, err := a.loadBackupSettings()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, settingsJSON(row))
}

func (a *App) handlePatchBackupSettings(c *gin.Context) {
	row, err := a.loadBackupSettings()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	var req patchBackupSettingsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	if req.RetentionDays != nil {
		if *req.RetentionDays < 1 || *req.RetentionDays > 3650 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "retenção inválida"})
			return
		}
		row.RetentionDays = *req.RetentionDays
	}
	if req.IncludeMongo != nil {
		row.IncludeMongo = *req.IncludeMongo
	}
	if req.IncludeMarketplace != nil {
		row.IncludeMarketplace = *req.IncludeMarketplace
	}
	if req.IncludeGit != nil {
		row.IncludeGit = *req.IncludeGit
	}
	if req.IncludeSocial != nil {
		row.IncludeSocial = *req.IncludeSocial
	}
	if req.IncludeHost != nil {
		row.IncludeHost = *req.IncludeHost
	}
	if req.AutoVPNEnabled != nil {
		row.AutoVPNEnabled = *req.AutoVPNEnabled
	}
	if req.TriggerUsername != nil {
		u := strings.TrimSpace(*req.TriggerUsername)
		if u == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "trigger_username obrigatório"})
			return
		}
		row.TriggerUsername = u
	}
	if req.VPNDebounceMin != nil {
		if *req.VPNDebounceMin < 5 || *req.VPNDebounceMin > 7*24*60 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "vpn_debounce_min inválido (5–10080)"})
			return
		}
		row.VPNDebounceMin = *req.VPNDebounceMin
	}
	if req.CronEnabled != nil {
		row.CronEnabled = *req.CronEnabled
	}
	if req.CronHourUTC != nil {
		if *req.CronHourUTC < 0 || *req.CronHourUTC > 23 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "cron_hour_utc inválido (0–23)"})
			return
		}
		row.CronHourUTC = *req.CronHourUTC
	}
	if req.CopySharedMongo != nil {
		row.CopySharedMongo = *req.CopySharedMongo
	}
	if err := a.Store.DB.Save(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "backup.settings", "")
	c.JSON(http.StatusOK, settingsJSON(row))
}

func (a *App) handleBackupStatus(c *gin.Context) {
	row, err := a.loadBackupSettings()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	out := backupStatusJSON{
		TriggerUsername: row.TriggerUsername,
		AutoVPNEnabled:  row.AutoVPNEnabled,
		CronEnabled:     row.CronEnabled,
		CronHourUTC:     row.CronHourUTC,
		SharedPath:      a.sharedBackupsRoot(),
		DriveOAuthOK:    a.driveOAuthConfigured(),
	}
	if row.LastAutoAt != nil {
		out.LastAutoAt = row.LastAutoAt.UTC().Format(time.RFC3339)
		next := row.LastAutoAt.Add(time.Duration(row.VPNDebounceMin) * time.Minute)
		out.NextAutoAllowedAt = next.UTC().Format(time.RFC3339)
	}
	online, hs, ok := a.triggerPeerStatus(row.TriggerUsername)
	if ok {
		out.TriggerOnline = online
		if !hs.IsZero() {
			out.LastHandshake = hs.UTC().Format(time.RFC3339)
		}
	}
	c.JSON(http.StatusOK, out)
}

func (a *App) driveOAuthConfigured() bool {
	if tok := strings.TrimSpace(os.Getenv("XVPN_RCLONE_DRIVE_TOKEN")); tok != "" {
		return true
	}
	var n int64
	_ = a.Store.DB.Model(&store.BackupDestination{}).
		Where("kind = ? AND enabled = ? AND secret <> ''", store.BackupKindDrive, true).
		Count(&n).Error
	return n > 0
}

func (a *App) triggerPeerStatus(username string) (online bool, handshake time.Time, ok bool) {
	if a.WG == nil || strings.TrimSpace(username) == "" {
		return false, time.Time{}, false
	}
	var u store.User
	if err := a.Store.DB.Where("username = ?", username).First(&u).Error; err != nil {
		return false, time.Time{}, false
	}
	var devices []store.Device
	if err := a.Store.DB.Where("user_id = ?", u.ID).Find(&devices).Error; err != nil {
		return false, time.Time{}, false
	}
	live, err := a.WG.ListPeers()
	if err != nil {
		return false, time.Time{}, false
	}
	byPub := map[string]wireguard.PeerStatus{}
	for _, p := range live {
		byPub[p.PublicKey] = p
	}
	cutoff := time.Now().UTC().Add(-5 * time.Minute)
	var best time.Time
	for _, d := range devices {
		info, found := byPub[d.PublicKey]
		if !found || info.LastHandshake == nil || info.LastHandshake.IsZero() {
			continue
		}
		if info.LastHandshake.After(best) {
			best = *info.LastHandshake
		}
	}
	if best.IsZero() {
		return false, time.Time{}, true
	}
	return !best.Before(cutoff), best, true
}

func (a *App) handleListBackupDestinations(c *gin.Context) {
	var rows []store.BackupDestination
	if err := a.Store.DB.Order("id asc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]backupDestJSON, 0, len(rows))
	for _, d := range rows {
		items = append(items, destJSON(d))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleCreateBackupDestination(c *gin.Context) {
	var req upsertBackupDestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || !req.Kind.Valid() {
		c.JSON(http.StatusBadRequest, gin.H{"error": "nome ou tipo inválido"})
		return
	}
	if req.Kind == store.BackupKindLocal {
		c.JSON(http.StatusBadRequest, gin.H{"error": "destino local só para testes"})
		return
	}
	row := store.BackupDestination{
		Name:     name,
		Kind:     req.Kind,
		Endpoint: strings.TrimSpace(req.Endpoint),
		Path:     strings.TrimSpace(req.Path),
		Enabled:  true,
	}
	if req.Enabled != nil {
		row.Enabled = *req.Enabled
	}
	if req.Secret != nil {
		row.Secret = req.Secret.Encode()
	}
	if err := a.validateBackupDest(row); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := a.Store.DB.Create(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "backup.dest.create", row.Name)
	c.JSON(http.StatusCreated, destJSON(row))
}

func (a *App) handlePatchBackupDestination(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}
	var row store.BackupDestination
	if err := a.Store.DB.First(&row, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "destino não encontrado"})
		return
	}
	var req upsertBackupDestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "corpo inválido"})
		return
	}
	if name := strings.TrimSpace(req.Name); name != "" {
		row.Name = name
	}
	if req.Kind != "" {
		if !req.Kind.Valid() || req.Kind == store.BackupKindLocal {
			c.JSON(http.StatusBadRequest, gin.H{"error": "tipo inválido"})
			return
		}
		row.Kind = req.Kind
	}
	if req.Endpoint != "" || c.Request.ContentLength > 0 {
		row.Endpoint = strings.TrimSpace(req.Endpoint)
	}
	if req.Path != "" {
		row.Path = strings.TrimSpace(req.Path)
	}
	if req.Enabled != nil {
		row.Enabled = *req.Enabled
	}
	if req.Secret != nil {
		row.Secret = req.Secret.Encode()
	}
	if err := a.validateBackupDest(row); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := a.Store.DB.Save(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "backup.dest.patch", row.Name)
	c.JSON(http.StatusOK, destJSON(row))
}

func (a *App) handleDeleteBackupDestination(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}
	var row store.BackupDestination
	if err := a.Store.DB.First(&row, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "destino não encontrado"})
		return
	}
	if err := a.Store.DB.Delete(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "backup.dest.delete", row.Name)
	c.Status(http.StatusNoContent)
}

func (a *App) handleListBackupJobs(c *gin.Context) {
	var rows []store.BackupJob
	q := a.Store.DB.Preload("Destination").Order("id desc").Limit(40)
	if err := q.Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	items := make([]backupJobJSONExt, 0, len(rows))
	for _, j := range rows {
		items = append(items, jobJSONFull(j))
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (a *App) handleRunBackup(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}
	var dest store.BackupDestination
	if err := a.Store.DB.First(&dest, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "destino não encontrado"})
		return
	}
	if !dest.Enabled {
		c.JSON(http.StatusConflict, gin.H{"error": "destino desabilitado"})
		return
	}
	var req runBackupRequest
	_ = c.ShouldBindJSON(&req)
	job, runErr := a.executeBackupJob(c.Request.Context(), dest, req.DryRun, "manual", callerUsername(c))
	if runErr != nil && job.ID == 0 {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	if runErr != nil {
		c.JSON(http.StatusBadGateway, jobJSONFull(job))
		return
	}
	c.JSON(http.StatusOK, jobJSONFull(job))
}

func (a *App) handleRestoreBackup(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "id inválido"})
		return
	}
	var src store.BackupJob
	if err := a.Store.DB.Preload("Destination").First(&src, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "job não encontrado"})
		return
	}
	if src.SnapshotID == "" || src.Status != store.BackupJobOK {
		c.JSON(http.StatusConflict, gin.H{"error": "job sem snapshot ok"})
		return
	}
	if src.Destination == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "destino ausente"})
		return
	}
	var req restoreBackupRequest
	_ = c.ShouldBindJSON(&req)
	if !req.DryRun && !req.Confirm {
		c.JSON(http.StatusBadRequest, gin.H{"error": "confirm obrigatório (ou dry_run)"})
		return
	}
	target := strings.TrimSpace(req.TargetDir)
	stagingAbs, _ := filepath.Abs(a.backupStaging())
	if target == "" {
		target = filepath.Join(stagingAbs, "restore")
	}
	cleanTarget, err := filepath.Abs(target)
	if err != nil || (!req.DryRun && stagingAbs != "" && cleanTarget != stagingAbs && !strings.HasPrefix(cleanTarget, stagingAbs+string(os.PathSeparator))) {
		if !req.DryRun {
			c.JSON(http.StatusBadRequest, gin.H{"error": "target_dir deve ficar sob o staging de backup"})
			return
		}
		cleanTarget = filepath.Join(stagingAbs, "restore-dry")
	}

	now := time.Now()
	job := store.BackupJob{
		DestinationID: src.DestinationID,
		DryRun:        req.DryRun,
		Restore:       true,
		Trigger:       "restore",
		Status:        store.BackupJobRunning,
		SnapshotID:    src.SnapshotID,
		StartedAt:     &now,
	}
	if err := a.Store.DB.Create(&job).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	runDest := backup.Dest{
		Kind:     string(src.Destination.Kind),
		Endpoint: src.Destination.Endpoint,
		Path:     src.Destination.Path,
		Secret:   backup.ParseSecret(src.Destination.Secret),
	}
	if src.Destination.Kind == store.BackupKindXDriver {
		runDest.Path = a.xdriverBackupPath(*src.Destination)
	}
	if src.Destination.Kind == store.BackupKindShared {
		runDest.Path = a.sharedBackupPath(*src.Destination)
	}
	if src.Destination.Kind == store.BackupKindHost {
		runDest.Path = a.hostBackupPath(*src.Destination)
	}
	res, runErr := a.backupEngine().Restore(c.Request.Context(), runDest, src.SnapshotID, cleanTarget, req.DryRun)
	done := time.Now()
	job.FinishedAt = &done
	job.Bytes = res.Bytes
	if runErr != nil {
		job.Status = store.BackupJobError
		job.Error = runErr.Error()
	} else {
		job.Status = store.BackupJobOK
	}
	_ = a.Store.DB.Save(&job)
	job.Destination = src.Destination
	_ = a.Store.LogAudit(callerUsername(c), "backup.restore", src.SnapshotID)
	if runErr != nil {
		c.JSON(http.StatusBadGateway, jobJSONFull(job))
		return
	}
	c.JSON(http.StatusOK, jobJSONFull(job))
}

// executeBackupJob cria e corre um job (manual, vpn ou cron).
func (a *App) executeBackupJob(ctx context.Context, dest store.BackupDestination, dryRun bool, trigger, actor string) (store.BackupJob, error) {
	settings, err := a.loadBackupSettings()
	if err != nil {
		return store.BackupJob{}, err
	}
	job := store.BackupJob{
		DestinationID: dest.ID,
		DryRun:        dryRun,
		Trigger:       trigger,
		Status:        store.BackupJobRunning,
	}
	now := time.Now()
	job.StartedAt = &now
	if err := a.Store.DB.Create(&job).Error; err != nil {
		return store.BackupJob{}, err
	}
	inc := a.buildBackupInclude(settings, dest.Kind)
	runDest := backup.Dest{
		Kind:     string(dest.Kind),
		Endpoint: dest.Endpoint,
		Path:     dest.Path,
		Secret:   backup.ParseSecret(dest.Secret),
	}
	switch dest.Kind {
	case store.BackupKindXDriver:
		runDest.Path = a.xdriverBackupPath(dest)
	case store.BackupKindShared:
		runDest.Path = a.sharedBackupPath(dest)
	case store.BackupKindHost:
		runDest.Path = a.hostBackupPath(dest)
	}
	res, runErr := a.backupEngine().Backup(ctx, runDest, inc, a.backupStaging(), dryRun)
	done := time.Now()
	job.FinishedAt = &done
	job.SnapshotID = res.SnapshotID
	job.Bytes = res.Bytes
	if runErr != nil {
		job.Status = store.BackupJobError
		job.Error = runErr.Error()
	} else {
		job.Status = store.BackupJobOK
	}
	_ = a.Store.DB.Save(&job)
	job.Destination = &dest
	if actor != "" {
		_ = a.Store.LogAudit(actor, "backup.run", dest.Name+"/"+trigger)
	}
	return job, runErr
}

func (a *App) buildBackupInclude(settings store.BackupSettings, kind store.BackupKind) backup.Include {
	inc := backup.Include{
		Mongo:          settings.IncludeMongo,
		Marketplace:    settings.IncludeMarketplace,
		Git:            settings.IncludeGit,
		Social:         settings.IncludeSocial,
		Host:           settings.IncludeHost,
		HostPaths:      backup.DefaultHostPaths(),
		MongoURI:       a.mongoURI(),
		MarketplaceDir: a.marketplaceDir(),
		GitDir:         a.gitDir(),
		SocialDir:      a.socialDir(),
	}
	switch kind {
	case store.BackupKindXDriver:
		inc.Mongo = false
		inc.MongoURI = ""
	case store.BackupKindShared:
		if !settings.CopySharedMongo {
			inc.Mongo = false
			inc.MongoURI = ""
		}
	case store.BackupKindHost:
		inc.Host = true
	}
	return inc
}

func (a *App) validateBackupDest(d store.BackupDestination) error {
	switch d.Kind {
	case store.BackupKindXDriver:
		if a.xdriverBackupPath(d) == "" {
			return errBackupXDriverPath
		}
	case store.BackupKindShared:
		if a.sharedBackupPath(d) == "" {
			return errBackupSharedPath
		}
	case store.BackupKindHost:
		if a.hostBackupPath(d) == "" {
			return errBackupHostPath
		}
	}
	return nil
}

var (
	errBackupXDriverPath = errString("path XDRIVER inválido")
	errBackupSharedPath  = errString("path shared inválido")
	errBackupHostPath    = errString("path host inválido")
)

type errString string

func (e errString) Error() string { return string(e) }

func (a *App) sharedBackupsRoot() string {
	root := "/srv/xvpn/shared"
	if a.Config != nil && a.Config.DriverSharedDir != "" {
		root = a.Config.DriverSharedDir
	}
	return filepath.Join(root, "backups")
}

func (a *App) sharedBackupPath(d store.BackupDestination) string {
	base := a.sharedBackupsRoot()
	name := sanitizePathPart(d.Name)
	if d.Path != "" {
		name = sanitizePathPart(d.Path)
	}
	return a.safeUnderBase(base, name)
}

func (a *App) hostBackupPath(d store.BackupDestination) string {
	base := filepath.Join(a.backupStaging(), "host")
	name := sanitizePathPart(d.Name)
	if d.Path != "" {
		name = sanitizePathPart(d.Path)
	}
	return a.safeUnderBase(base, name)
}

func (a *App) safeUnderBase(base, name string) string {
	if name == "" {
		name = "default"
	}
	full := filepath.Join(base, name)
	cleanBase, err := filepath.Abs(base)
	if err != nil {
		return ""
	}
	cleanFull, err := filepath.Abs(full)
	if err != nil {
		return ""
	}
	if cleanFull != cleanBase && !strings.HasPrefix(cleanFull, cleanBase+string(os.PathSeparator)) {
		return ""
	}
	if _, err := os.Lstat(cleanBase); err == nil {
		if err := driver.RejectSymlinks(cleanBase, cleanBase); err != nil {
			return ""
		}
	} else if os.IsNotExist(err) {
		if err := os.MkdirAll(cleanBase, 0o750); err != nil {
			return ""
		}
	} else {
		return ""
	}
	if err := driver.RejectSymlinks(cleanBase, cleanFull); err != nil {
		return ""
	}
	return cleanFull
}

func (a *App) xdriverBackupPath(d store.BackupDestination) string {
	// Fora do [shared] guest — peers VPN não plantam symlink aqui.
	base := filepath.Join(a.backupStaging(), "xdriver")
	name := sanitizePathPart(d.Name)
	if d.Path != "" {
		name = sanitizePathPart(d.Path)
	}
	return a.safeUnderBase(base, name)
}

func (a *App) mongoURI() string {
	if a.Config != nil {
		return a.Config.MongoURI
	}
	return os.Getenv("XVPN_MONGO_URI")
}

func (a *App) marketplaceDir() string {
	if a.Config != nil && a.Config.MarketplaceDataDir != "" {
		return a.Config.MarketplaceDataDir
	}
	return ""
}

func (a *App) socialDir() string {
	if a.Config != nil && a.Config.SocialMediaDir != "" {
		return a.Config.SocialMediaDir
	}
	return ""
}
