package store

import "time"

// UserAchievement records unlock / progress for a catalog badge (#85).
type UserAchievement struct {
	ID            uint   `gorm:"primaryKey"`
	UserID        uint   `gorm:"uniqueIndex:idx_user_achievement;not null;index"`
	AchievementID string `gorm:"uniqueIndex:idx_user_achievement;not null;size:64"`
	Progress      int    `gorm:"not null;default:0"`
	UnlockedAt    *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}
