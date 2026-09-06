package store

import "time"

// IssueAgentRun statuses (#195 — assign RoleBot → execute).
// Do not confuse with AgentSwarmRun (swarm sessions).
const (
	IssueAgentRunPending   = "pending"
	IssueAgentRunQueued    = "queued"
	IssueAgentRunRunning   = "running"
	IssueAgentRunSucceeded = "succeeded"
	IssueAgentRunFailed    = "failed"
	IssueAgentRunSkipped   = "skipped"
	IssueAgentRunCancelled = "cancelled"
)

// PrefixIssueAgentRun is the public id prefix (iar-…).
const PrefixIssueAgentRun = "iar"

// IssueAgentRun tracks one assign→bot execution for a forge issue (#194/#195).
type IssueAgentRun struct {
	ID                uint   `gorm:"primaryKey"`
	PublicID          string `gorm:"uniqueIndex;not null;size:64"`
	ProjectID         uint   `gorm:"index;not null"`
	IssueNumber       uint   `gorm:"index;not null"`
	BotUserID         uint   `gorm:"index;not null"`
	Status            string `gorm:"not null;default:pending;index;size:32"`
	IdempotencyKey    string `gorm:"uniqueIndex;not null;size:160"`
	CodespacePublicID string `gorm:"index;not null;default:'';size:64"`
	CiJobID           *uint  `gorm:"index"`
	Error             string `gorm:"type:text;not null;default:''"`
	AgentLabel        string `gorm:"not null;default:'';size:120"`
	PRNumber          *uint
	Model             string `gorm:"not null;default:'';size:80"`
	TriggerActor      string `gorm:"not null;default:'';size:64"`
	CreatedAt         time.Time
	UpdatedAt         time.Time
	StartedAt         *time.Time
	FinishedAt        *time.Time
}

// IssueAgentRunOpenStatuses are non-terminal statuses used for idempotency.
func IssueAgentRunOpenStatuses() []string {
	return []string{
		IssueAgentRunPending,
		IssueAgentRunQueued,
		IssueAgentRunRunning,
	}
}

// IssueAgentRunTerminal reports whether status is finished.
func IssueAgentRunTerminal(status string) bool {
	switch status {
	case IssueAgentRunSucceeded, IssueAgentRunFailed, IssueAgentRunSkipped, IssueAgentRunCancelled:
		return true
	default:
		return false
	}
}
