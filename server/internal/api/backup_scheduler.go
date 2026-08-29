package api

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// backupSchedState tracks VPN edge (off→on) for auto backups (#19).
type backupSchedState struct {
	mu        sync.Mutex
	wasOnline bool
}

func (a *App) backupState() *backupSchedState {
	a.backupSchedOnce.Do(func() {
		a.backupSched = &backupSchedState{}
	})
	return a.backupSched
}

// StartBackupScheduler runs VPN presence + daily cron triggers (#19).
func (a *App) StartBackupScheduler(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	slog.Info("backup scheduler started")
	for {
		select {
		case <-ctx.Done():
			slog.Info("backup scheduler stopped")
			return
		case <-ticker.C:
			a.tickBackupScheduler(ctx)
		}
	}
}

func (a *App) tickBackupScheduler(ctx context.Context) {
	settings, err := a.loadBackupSettings()
	if err != nil {
		slog.Warn("backup scheduler: settings", "err", err)
		return
	}
	if a.backupJobRunning() {
		return
	}

	if settings.AutoVPNEnabled {
		online, _, ok := a.triggerPeerStatus(settings.TriggerUsername)
		st := a.backupState()
		st.mu.Lock()
		was := st.wasOnline
		if ok {
			st.wasOnline = online
		}
		st.mu.Unlock()
		// Borda off→on + debounce desde o último auto.
		if ok && online && !was && a.vpnDebounceOK(settings) {
			a.runScheduledBackups(ctx, settings, "vpn")
			return // evita cron no mesmo tick
		}
	}

	if settings.CronEnabled {
		now := time.Now().UTC()
		today := now.Format("2006-01-02")
		if now.Hour() >= settings.CronHourUTC && settings.LastCronDateUTC != today {
			a.runScheduledBackups(ctx, settings, "cron")
		}
	}
}

func (a *App) vpnDebounceOK(s store.BackupSettings) bool {
	if s.LastAutoAt == nil {
		return true
	}
	min := s.VPNDebounceMin
	if min < 5 {
		min = 5
	}
	return time.Since(*s.LastAutoAt) >= time.Duration(min)*time.Minute
}

func (a *App) backupJobRunning() bool {
	var n int64
	_ = a.Store.DB.Model(&store.BackupJob{}).Where("status = ?", store.BackupJobRunning).Count(&n).Error
	return n > 0
}

func (a *App) runScheduledBackups(ctx context.Context, settings store.BackupSettings, trigger string) {
	var dests []store.BackupDestination
	if err := a.Store.DB.Where("enabled = ?", true).Order("id asc").Find(&dests).Error; err != nil || len(dests) == 0 {
		return
	}
	now := time.Now().UTC()
	settings.LastAutoAt = &now
	if trigger == "cron" {
		settings.LastCronDateUTC = now.Format("2006-01-02")
	}
	_ = a.Store.DB.Save(&settings)

	var failed []string
	for _, d := range dests {
		if d.Kind == store.BackupKindLocal {
			continue
		}
		job, err := a.executeBackupJob(ctx, d, false, trigger, "scheduler")
		if err != nil {
			msg := job.Error
			if msg == "" {
				msg = err.Error()
			}
			failed = append(failed, fmt.Sprintf("%s: %s", d.Name, msg))
			slog.Error("backup auto failed", "trigger", trigger, "dest", d.Name, "err", err)
		}
	}
	if len(failed) > 0 {
		body := fmt.Sprintf("Backup automático (%s) falhou:\n- %s", trigger, joinBackupFailLines(failed))
		if err := a.broadcastSystemMessage(body, "Sistema"); err != nil {
			slog.Warn("backup xbot notify failed", "err", err)
		}
	}
}

func joinBackupFailLines(items []string) string {
	out := ""
	for i, s := range items {
		if i > 0 {
			out += "\n- "
		}
		out += s
	}
	return out
}
