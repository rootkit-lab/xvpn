package store

import (
	"fmt"
	"log/slog"
	"time"

	"gorm.io/gorm"
)

// DailyUsageResourceID is the idempotency key for a UTC calendar day snapshot (Fase 78).
func DailyUsageResourceID(day time.Time) string {
	return "daily:" + day.UTC().Format("2006-01-02")
}

// UTCDayBounds returns [start, end) for the UTC calendar day containing t.
func UTCDayBounds(t time.Time) (start, end time.Time) {
	u := t.UTC()
	start = time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
	end = start.Add(24 * time.Hour)
	return start, end
}

// hasDailyUsage reports whether client already has a record for metric+resourceID.
func hasDailyUsage(db *gorm.DB, clientID uint, metric, resourceID string) (bool, error) {
	var n int64
	err := db.Model(&UsageRecord{}).
		Where("client_id = ? AND metric = ? AND resource_id = ?", clientID, metric, resourceID).
		Count(&n).Error
	return n > 0, err
}

// CountVPNPeersForClient counts Device rows whose user is a member of client.
func CountVPNPeersForClient(db *gorm.DB, clientID uint) (int64, error) {
	if db == nil {
		return 0, gorm.ErrInvalidDB
	}
	var n int64
	err := db.Model(&Device{}).
		Joins("JOIN client_members ON client_members.user_id = devices.user_id AND client_members.client_id = ?", clientID).
		Count(&n).Error
	return n, err
}

// CountRunningContainersForClient counts XContainer with status=running for tenant.
func CountRunningContainersForClient(db *gorm.DB, clientID uint) (int64, error) {
	if db == nil {
		return 0, gorm.ErrInvalidDB
	}
	var n int64
	err := db.Model(&XContainer{}).
		Where("client_id = ? AND status = ?", clientID, XContainerRunning).
		Count(&n).Error
	return n, err
}

// CountRunningXEC2InstancesForClient counts XEC2Instance with status=running for tenant.
func CountRunningXEC2InstancesForClient(db *gorm.DB, clientID uint) (int64, error) {
	if db == nil {
		return 0, gorm.ErrInvalidDB
	}
	var n int64
	err := db.Model(&XEC2Instance{}).
		Where("client_id = ? AND status = ?", clientID, XEC2StatusRunning).
		Count(&n).Error
	return n, err
}

// SnapshotDailyUsageForClient emits idempotent daily UsageRecords for one client.
// Metrics: vpn.peers, container.hours (running×24), xec2.instance_hours (running×24).
// storage.gb_days skipped (no meter yet).
func SnapshotDailyUsageForClient(db *gorm.DB, clientID uint, day time.Time) (created int, err error) {
	if db == nil {
		return 0, gorm.ErrInvalidDB
	}
	if clientID == 0 {
		return 0, ErrInvalidUsage
	}
	start, end := UTCDayBounds(day)
	rid := DailyUsageResourceID(start)

	peers, err := CountVPNPeersForClient(db, clientID)
	if err != nil {
		return 0, err
	}
	ok, err := hasDailyUsage(db, clientID, MetricVPNPeers, rid)
	if err != nil {
		return 0, err
	}
	if !ok {
		if _, err := RecordUsage(db, clientID, EntitlementXVPN, MetricVPNPeers, float64(peers), start, end, rid); err != nil {
			return created, err
		}
		created++
	}

	running, err := CountRunningContainersForClient(db, clientID)
	if err != nil {
		return created, err
	}
	hours := float64(running) * 24
	ok, err = hasDailyUsage(db, clientID, MetricContainerHours, rid)
	if err != nil {
		return created, err
	}
	if !ok {
		if _, err := RecordUsage(db, clientID, EntitlementXContainers, MetricContainerHours, hours, start, end, rid); err != nil {
			return created, err
		}
		created++
	}

	xec2Running, err := CountRunningXEC2InstancesForClient(db, clientID)
	if err != nil {
		return created, err
	}
	xec2Hours := float64(xec2Running) * 24
	ok, err = hasDailyUsage(db, clientID, MetricXEC2Hours, rid)
	if err != nil {
		return created, err
	}
	if !ok {
		if _, err := RecordUsage(db, clientID, EntitlementXEC2, MetricXEC2Hours, xec2Hours, start, end, rid); err != nil {
			return created, err
		}
		created++
	}
	return created, nil
}

// RunDailyUsageAggregation snapshots all active clients for the given UTC day.
func RunDailyUsageAggregation(db *gorm.DB, day time.Time) (clients int, records int, err error) {
	if db == nil {
		return 0, 0, gorm.ErrInvalidDB
	}
	var list []Client
	if err := db.Where("status = ?", ClientStatusActive).Order("id asc").Find(&list).Error; err != nil {
		return 0, 0, err
	}
	for _, c := range list {
		n, err := SnapshotDailyUsageForClient(db, c.ID, day)
		if err != nil {
			return clients, records, fmt.Errorf("client %d (%s): %w", c.ID, c.Slug, err)
		}
		clients++
		records += n
	}
	return clients, records, nil
}

// ListUsagePublicIDs returns public IDs of records overlapping [from, to) for product+metric.
func ListUsagePublicIDs(db *gorm.DB, clientID uint, product EntitlementProduct, metric string, from, to time.Time) ([]string, error) {
	if db == nil {
		return nil, gorm.ErrInvalidDB
	}
	var ids []string
	err := db.Model(&UsageRecord{}).
		Where("client_id = ? AND product = ? AND metric = ? AND window_start < ? AND window_end > ?",
			clientID, product, metric, to.UTC(), from.UTC()).
		Order("id asc").
		Pluck("public_id", &ids).Error
	return ids, err
}

// LogDailyUsageAggregation is a slog helper for the scheduler.
func LogDailyUsageAggregation(clients, records int, day time.Time, err error) {
	if err != nil {
		slog.Error("usage aggregator failed", "day", day.UTC().Format("2006-01-02"), "err", err)
		return
	}
	slog.Info("usage aggregator ok",
		"day", day.UTC().Format("2006-01-02"),
		"clients", clients,
		"records", records,
	)
}
