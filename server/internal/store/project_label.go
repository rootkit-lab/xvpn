package store

import "time"

// ProjectLabel is a repo-scoped issue label with a stable color (#102).
type ProjectLabel struct {
	ID          uint   `gorm:"primaryKey"`
	ProjectID   uint   `gorm:"uniqueIndex:idx_project_label;not null;index"`
	Name        string `gorm:"uniqueIndex:idx_project_label;not null;size:64"`
	Color       string `gorm:"not null;size:7"` // #RRGGBB
	Description string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
