package store

import (
	"errors"
	"fmt"

	"gorm.io/gorm"
)

// HostSafetyMaxServiceAccounts caps platform-scoped SAs (client_id IS NULL)
// when no commercial Client applies — host safety, not a Plan row.
const HostSafetyMaxServiceAccounts = 100

// ErrQuotaExceeded is returned when used >= plan/host limit.
var ErrQuotaExceeded = errors.New("quota_exceeded")

// AssertQuota checks used against an entitlement limit.
// limit 0 or UnlimitedEntitlement (-1) = no numeric cap (still must be entitled).
func AssertQuota(limit int, entitled bool, used int64) error {
	if !entitled {
		return ErrQuotaExceeded
	}
	if limit == UnlimitedEntitlement || limit == 0 {
		return nil
	}
	if used >= int64(limit) {
		return ErrQuotaExceeded
	}
	return nil
}

// CountActiveServiceAccounts counts non-disabled SAs for a client scope
// (nil clientID → platform-scoped only).
func CountActiveServiceAccounts(db *gorm.DB, clientID *uint) (int64, error) {
	if db == nil {
		return 0, gorm.ErrInvalidDB
	}
	q := db.Model(&ServiceAccount{}).Where("disabled = ?", false)
	if clientID == nil {
		q = q.Where("client_id IS NULL")
	} else {
		q = q.Where("client_id = ?", *clientID)
	}
	var n int64
	if err := q.Count(&n).Error; err != nil {
		return 0, err
	}
	return n, nil
}

// AssertServiceAccountQuota enforces Plan.Entitlements[service_accounts]
// for tenant SAs, or HostSafetyMaxServiceAccounts for platform-scoped ones.
func AssertServiceAccountQuota(db *gorm.DB, role Role, clientID *uint) error {
	used, err := CountActiveServiceAccounts(db, clientID)
	if err != nil {
		return err
	}
	if clientID == nil {
		return AssertQuota(HostSafetyMaxServiceAccounts, true, used)
	}
	lim, ok := PlanLimitForClient(db, role, *clientID, EntitlementServiceAccounts)
	return AssertQuota(lim, ok, used)
}

// QuotaExceededJSON is the stable API error payload.
func QuotaExceededJSON(product EntitlementProduct) map[string]any {
	return map[string]any{
		"error":   "quota exceeded",
		"code":    "quota_exceeded",
		"product": string(product),
	}
}

// EnsurePlanEntitlements merges missing catalog products into plan (seed repair).
func EnsurePlanEntitlements(db *gorm.DB, plan *Plan) error {
	if db == nil || plan == nil {
		return fmt.Errorf("plan inválido")
	}
	have := map[EntitlementProduct]struct{}{}
	for _, e := range plan.Entitlements {
		have[e.Product] = struct{}{}
	}
	changed := false
	for _, p := range AllEntitlementProducts {
		if _, ok := have[p]; ok {
			continue
		}
		plan.Entitlements = append(plan.Entitlements, Entitlement{Product: p, Limit: 1000})
		changed = true
	}
	if !changed {
		return nil
	}
	return db.Save(plan).Error
}
