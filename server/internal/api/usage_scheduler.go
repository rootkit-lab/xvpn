package api

import (
	"context"
	"log/slog"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// StartUsageAggregator runs once-per-UTC-day metering snapshots (Fase 78 / #86).
func (a *App) StartUsageAggregator(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	slog.Info("usage aggregator started")
	for {
		select {
		case <-ctx.Done():
			slog.Info("usage aggregator stopped")
			return
		case <-ticker.C:
			a.tickUsageAggregator()
		}
	}
}

func (a *App) tickUsageAggregator() {
	if a.Store == nil || a.Store.DB == nil {
		return
	}
	now := time.Now().UTC()
	if now.Hour() < 1 {
		return // wait past 01:00 UTC so the previous day is complete
	}
	// Prefer yesterday until at least one daily:* row exists for that day.
	yesterday := now.AddDate(0, 0, -1)
	if !a.hasAnyDailyUsage(yesterday) {
		clients, records, err := store.RunDailyUsageAggregation(a.Store.DB, yesterday)
		store.LogDailyUsageAggregation(clients, records, yesterday, err)
		return
	}
	if !a.hasAnyDailyUsage(now) {
		clients, records, err := store.RunDailyUsageAggregation(a.Store.DB, now)
		store.LogDailyUsageAggregation(clients, records, now, err)
	}
}

func (a *App) hasAnyDailyUsage(day time.Time) bool {
	var n int64
	_ = a.Store.DB.Model(&store.UsageRecord{}).
		Where("resource_id = ?", store.DailyUsageResourceID(day)).
		Limit(1).Count(&n).Error
	return n > 0
}
