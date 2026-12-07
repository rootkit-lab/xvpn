package api

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

const ciStaleRunnerLost = "runner lost contact (stale job reaper)"

// ReconcileStaleCiJobs marca jobs running sem actividade recente como failed.
func (a *App) ReconcileStaleCiJobs(ctx context.Context) (int, error) {
	if a == nil || a.Store == nil {
		return 0, nil
	}
	staleAfter := a.ciStaleAfter()
	cutoff := time.Now().Add(-staleAfter)
	var jobs []store.CiJob
	if err := a.Store.DB.WithContext(ctx).
		Where("status = ? AND updated_at < ?", store.CiRunning, cutoff).
		Find(&jobs).Error; err != nil {
		return 0, err
	}
	if len(jobs) == 0 {
		return 0, nil
	}
	now := time.Now()
	for i := range jobs {
		jobs[i].Status = store.CiFailed
		jobs[i].Error = ciStaleRunnerLost
		jobs[i].FinishedAt = &now
		if err := a.Store.DB.WithContext(ctx).Save(&jobs[i]).Error; err != nil {
			return i, err
		}
	}
	return len(jobs), nil
}

// StartCiReaper corre ReconcileStaleCiJobs periodicamente (best-effort).
func (a *App) StartCiReaper(ctx context.Context) {
	if a == nil {
		return
	}
	ticker := time.NewTicker(2 * time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			n, err := a.ReconcileStaleCiJobs(ctx)
			if err != nil {
				slog.Error("ci reaper falhou", "err", err)
				continue
			}
			if n > 0 {
				slog.Info("ci reaper marcou jobs stale como failed", "count", n)
			}
		}
	}
}

func (a *App) ciStaleAfter() time.Duration {
	if a == nil || a.Config == nil {
		return 30 * time.Minute
	}
	d := a.Config.CIStaleAfter
	if d < time.Minute {
		return 30 * time.Minute
	}
	return d
}

// reconcileRunnerJobs encerra runs running atribuídos a um runner (restart/crash).
func (a *App) reconcileRunnerJobs(runnerID uint, reason string) (int, error) {
	if a == nil || a.Store == nil || runnerID == 0 {
		return 0, nil
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "runner reconcile"
	}
	var jobs []store.CiJob
	if err := a.Store.DB.Where("runner_id = ? AND status = ?", runnerID, store.CiRunning).Find(&jobs).Error; err != nil {
		return 0, err
	}
	now := time.Now()
	for i := range jobs {
		jobs[i].Status = store.CiFailed
		jobs[i].Error = reason
		jobs[i].FinishedAt = &now
		if err := a.Store.DB.Save(&jobs[i]).Error; err != nil {
			return i, err
		}
	}
	return len(jobs), nil
}

func (a *App) handleCiRunnerReconcile(c *gin.Context) {
	srv, ok := a.authenticateRunner(c)
	if !ok {
		return
	}
	n, err := a.reconcileRunnerJobs(srv.ID, "runner process restarted")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"reconciled": n})
}
