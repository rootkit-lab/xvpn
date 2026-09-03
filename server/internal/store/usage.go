package store

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Canonical usage metrics (Fase 75.0). Emitters may add more later.
const (
	MetricContainerHours = "container.hours"
	MetricVPNPeers       = "vpn.peers"
	MetricStorageGBDays  = "storage.gb_days"
	MetricNetworkCount   = "network.count"
	MetricXEC2Hours      = "xec2.instance_hours"
)

// UsageRecord is one metering observation for a Client (PLAN §6.0 / Fase 75).
type UsageRecord struct {
	ID          uint               `gorm:"primaryKey"`
	PublicID    string             `gorm:"uniqueIndex;size:64;not null"`
	ClientID    uint               `gorm:"index;not null"`
	Product     EntitlementProduct `gorm:"size:32;index;not null"`
	Metric      string             `gorm:"size:64;index;not null"`
	Quantity    float64            `gorm:"not null"`
	WindowStart time.Time          `gorm:"index;not null"`
	WindowEnd   time.Time          `gorm:"index;not null"`
	ResourceID  string             `gorm:"size:64"` // optional opaque resource (xc-…, net-…)
	CreatedAt   time.Time
}

func (UsageRecord) TableName() string { return "usage_records" }

// RateCardEntry is unit price for a metric on a Plan (BRL cents).
type RateCardEntry struct {
	Product   EntitlementProduct `json:"product"`
	Metric    string             `json:"metric"`
	UnitCents int64              `json:"unit_cents"`
}

// UsageAggregate is summed quantity for product+metric in a window.
type UsageAggregate struct {
	Product  EntitlementProduct `json:"product"`
	Metric   string             `json:"metric"`
	Quantity float64            `json:"quantity"`
}

// ErrInvalidUsage is returned for bad metering input.
var ErrInvalidUsage = errors.New("usage inválido")

// RecordUsage inserts a UsageRecord with a fresh PublicID.
func RecordUsage(db *gorm.DB, clientID uint, product EntitlementProduct, metric string, quantity float64, start, end time.Time, resourceID string) (*UsageRecord, error) {
	if db == nil {
		return nil, gorm.ErrInvalidDB
	}
	if clientID == 0 || !product.Valid() {
		return nil, ErrInvalidUsage
	}
	metric = strings.TrimSpace(metric)
	if metric == "" || quantity < 0 {
		return nil, ErrInvalidUsage
	}
	if end.Before(start) {
		return nil, fmt.Errorf("%w: window_end antes de window_start", ErrInvalidUsage)
	}
	var client Client
	if err := db.First(&client, clientID).Error; err != nil {
		return nil, err
	}
	pid, err := NewPublicID(PrefixUsage)
	if err != nil {
		return nil, err
	}
	row := &UsageRecord{
		PublicID:    pid,
		ClientID:    clientID,
		Product:     product,
		Metric:      metric,
		Quantity:    quantity,
		WindowStart: start.UTC(),
		WindowEnd:   end.UTC(),
		ResourceID:  strings.TrimSpace(resourceID),
	}
	if err := db.Create(row).Error; err != nil {
		return nil, err
	}
	return row, nil
}

// ListUsageForClient returns records for one client (newest first), optional filters.
func ListUsageForClient(db *gorm.DB, clientID uint, product EntitlementProduct, metric string, limit int) ([]UsageRecord, error) {
	if db == nil {
		return nil, gorm.ErrInvalidDB
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := db.Model(&UsageRecord{}).Where("client_id = ?", clientID)
	if product.Valid() {
		q = q.Where("product = ?", product)
	}
	if m := strings.TrimSpace(metric); m != "" {
		q = q.Where("metric = ?", m)
	}
	var rows []UsageRecord
	err := q.Order("id desc").Limit(limit).Find(&rows).Error
	return rows, err
}

// AggregateUsage sums quantities per product+metric overlapping [from, to).
func AggregateUsage(db *gorm.DB, clientID uint, from, to time.Time) ([]UsageAggregate, error) {
	if db == nil {
		return nil, gorm.ErrInvalidDB
	}
	if !to.After(from) {
		return nil, fmt.Errorf("%w: janela de agregação inválida", ErrInvalidUsage)
	}
	type row struct {
		Product  EntitlementProduct
		Metric   string
		Quantity float64
	}
	var rows []row
	err := db.Model(&UsageRecord{}).
		Select("product, metric, SUM(quantity) as quantity").
		Where("client_id = ? AND window_start < ? AND window_end > ?", clientID, to.UTC(), from.UTC()).
		Group("product, metric").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]UsageAggregate, 0, len(rows))
	for _, r := range rows {
		out = append(out, UsageAggregate{Product: r.Product, Metric: r.Metric, Quantity: r.Quantity})
	}
	return out, nil
}

// RateCentsFor returns unit price from plan rate card (0 if missing).
func RateCentsFor(plan *Plan, product EntitlementProduct, metric string) (int64, bool) {
	if plan == nil {
		return 0, false
	}
	metric = strings.TrimSpace(metric)
	for _, e := range plan.RateCard {
		if e.Product == product && e.Metric == metric {
			return e.UnitCents, true
		}
	}
	return 0, false
}
