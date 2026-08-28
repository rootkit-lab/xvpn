package store

import "time"

const (
	SwarmStatusDraft   = "draft"
	SwarmStatusRunning = "running"
	SwarmStatusStopped = "stopped"
	SwarmStatusError   = "error"

	SwarmRunPending = "pending"
	SwarmRunRunning = "running"
	SwarmRunStopped = "stopped"
	SwarmRunError   = "error"

	SwarmModeStandard  = "standard"
	SwarmModeOffensive = "offensive"

	SwarmAllowlistProject = "project"

	MaxSwarmMembers     = 8
	MaxSwarmNameRunes   = 80
	MaxSwarmPromptRunes = 4000
)

// AgentSwarm agrupa N agentes (codespaces) num repositório forge (#20).
type AgentSwarm struct {
	ID            uint   `gorm:"primaryKey"`
	PublicID      string `gorm:"uniqueIndex;not null"`
	ProjectID     uint   `gorm:"index;not null"`
	Name          string `gorm:"not null"`
	MaxConcurrent int    `gorm:"not null;default:1"`
	Mode          string `gorm:"not null;default:standard"` // standard | offensive (#39)
	AllowlistRef  string `gorm:"not null;default:''"`       // project → ProjectSecTarget
	Status        string `gorm:"not null;default:draft"`
	CreatedBy     uint   `gorm:"index;not null"`
	LastError     string `gorm:"not null;default:''"`
	CreatedAt     time.Time
	UpdatedAt     time.Time
	StartedAt     *time.Time
	StoppedAt     *time.Time
	Members       []AgentSwarmMember `gorm:"foreignKey:SwarmID"`
	CreatedByUser User               `gorm:"foreignKey:CreatedBy"`
}

// AgentSwarmMember aponta para um repo/branch do swarm.
type AgentSwarmMember struct {
	ID            uint   `gorm:"primaryKey"`
	SwarmID       uint   `gorm:"index;not null"`
	Sort          int    `gorm:"not null;default:0"`
	Org           string `gorm:"not null"`
	Slug          string `gorm:"not null"`
	Branch        string `gorm:"not null"`
	Role          string `gorm:"not null;default:''"`
	InitialPrompt string `gorm:"not null;default:''"`
	IssueNumber   *uint
	Provider      string `gorm:"not null;default:''"`
	Model         string `gorm:"not null;default:''"`
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// AgentSwarmRun liga um membro a uma sessão codespace.
type AgentSwarmRun struct {
	ID                uint   `gorm:"primaryKey"`
	SwarmID           uint   `gorm:"index;not null"`
	MemberID          uint   `gorm:"index;not null"`
	CodespacePublicID string `gorm:"index;not null;default:''"`
	Status            string `gorm:"not null;default:pending"`
	Error             string `gorm:"not null;default:''"`
	StartedAt         *time.Time
	StoppedAt         *time.Time
	CreatedAt         time.Time
	UpdatedAt         time.Time
}
