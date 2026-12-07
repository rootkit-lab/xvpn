package store

import "time"

const (
	LLMProtocolOpenAICompat = "openai_compat"
	LLMProtocolAnthropic    = "anthropic"
	LLMProtocolGoogle       = "google"
)

// LLMProvider is an admin-managed LLM API endpoint (keys stay on the VPS).
type LLMProvider struct {
	ID          uint   `gorm:"primaryKey"`
	Slug        string `gorm:"uniqueIndex;not null"`
	DisplayName string `gorm:"not null"`
	Protocol    string `gorm:"not null;default:openai_compat"`
	BaseURL     string `gorm:"not null;default:''"`
	APIKey      string `gorm:"type:text" json:"-"`
	Enabled     bool   `gorm:"not null;default:true"`
	Sort        int    `gorm:"not null;default:0"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Models      []LLMModel `gorm:"foreignKey:ProviderID"`
}

// LLMModel is a selectable chat model under an LLMProvider.
type LLMModel struct {
	ID           uint   `gorm:"primaryKey"`
	ProviderID   uint   `gorm:"index;not null"`
	ExternalID   string `gorm:"not null"`
	Label        string `gorm:"not null"`
	Capabilities string `gorm:"not null;default:''"`
	Enabled      bool   `gorm:"not null;default:true"`
	IsDefault    bool   `gorm:"not null;default:false"`
	Sort         int    `gorm:"not null;default:0"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}
