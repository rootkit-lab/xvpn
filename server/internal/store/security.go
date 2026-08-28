package store

import "time"

const (
	SecKindDeps   = "deps"
	SecKindCode   = "code"
	SecKindSecret = "secret"

	SecStatusOpen      = "open"
	SecStatusDismissed = "dismissed"

	SecVerificationDetected = "detected"
	SecVerificationVerified = "verified"
	SecVerificationSkipped  = "skipped"
	SecVerificationFailed   = "failed"
)

// SecAlert é um finding de Security and quality (Fase 62). Sem SaaS.
type SecAlert struct {
	ID           uint   `gorm:"primaryKey"`
	ProjectID    uint   `gorm:"index;not null"`
	Kind         string `gorm:"not null;index"`
	Severity     string `gorm:"not null"`
	Title        string `gorm:"not null"`
	Tool         string `gorm:"not null"`
	Status       string `gorm:"not null;default:open;index"`
	Verification string `gorm:"not null;default:detected;index"`
	Raw          string `gorm:"type:text"`
	JobNumber    *uint
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// ProjectSecTarget is an authorized verify probe host for a forge project (Fase 73.1).
type ProjectSecTarget struct {
	ID        uint   `gorm:"primaryKey"`
	ProjectID uint   `gorm:"uniqueIndex:idx_proj_sec_target;not null"`
	Host      string `gorm:"uniqueIndex:idx_proj_sec_target;not null;size:253"`
	CreatedAt time.Time
}
