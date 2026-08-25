package store

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	MaxProjectEnvironments    = 20
	projectEnvironmentNameMax = 64
)

var projectEnvironmentNameRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_-]{0,63}$`)

// ProjectEnvironment é um ambiente de deploy do repo (Settings → Environments).
// Secrets/vars do ambiente ficam em ProjectEnv com EnvironmentID setado.
type ProjectEnvironment struct {
	ID                uint     `gorm:"primaryKey"`
	ProjectID         uint     `gorm:"uniqueIndex:idx_project_environment;not null"`
	Name              string   `gorm:"uniqueIndex:idx_project_environment;not null;size:64"`
	RequiredReviewers []string `gorm:"serializer:json"`
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

func ValidEnvironmentName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > projectEnvironmentNameMax {
		return false
	}
	return projectEnvironmentNameRe.MatchString(name)
}

func NormalizeEnvironmentName(name string) string {
	return strings.TrimSpace(name)
}
