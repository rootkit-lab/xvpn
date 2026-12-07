package store

import (
	"strings"

	"gorm.io/gorm"
)

type llmSeedModel struct {
	ExternalID string
	Label      string
}

type llmSeedProvider struct {
	Slug        string
	DisplayName string
	Protocol    string
	BaseURL     string
	Sort        int
	Models      []llmSeedModel
}

func llmCatalogSeed() []llmSeedProvider {
	return []llmSeedProvider{
		{
			Slug: "glm", DisplayName: "GLM (Zhipu)", Protocol: LLMProtocolOpenAICompat,
			BaseURL: "https://open.bigmodel.cn/api/paas/v4", Sort: 10,
			Models: []llmSeedModel{
				{ExternalID: "glm-4.7-flash", Label: "GLM-4.7 Flash (gratuito)"},
				{ExternalID: "glm-4-flash-250414", Label: "GLM-4-Flash-250414 (gratuito)"},
				{ExternalID: "glm-4.5-flash", Label: "GLM-4.5 Flash (sai de linha)"},
				{ExternalID: "glm-4.7", Label: "GLM-4.7"},
				{ExternalID: "glm-4.6", Label: "GLM-4.6"},
				{ExternalID: "glm-4.5-air", Label: "GLM-4.5 Air"},
				{ExternalID: "glm-5-turbo", Label: "GLM-5 Turbo"},
				{ExternalID: "glm-5", Label: "GLM-5"},
			},
		},
		{
			Slug: "openai", DisplayName: "OpenAI", Protocol: LLMProtocolOpenAICompat,
			BaseURL: "https://api.openai.com/v1", Sort: 20,
			Models: []llmSeedModel{
				{ExternalID: "gpt-4o-mini", Label: "GPT-4o mini"},
				{ExternalID: "gpt-4.1-mini", Label: "GPT-4.1 mini"},
				{ExternalID: "gpt-4.1", Label: "GPT-4.1"},
				{ExternalID: "gpt-4o", Label: "GPT-4o"},
			},
		},
		{
			Slug: "anthropic", DisplayName: "Anthropic", Protocol: LLMProtocolAnthropic,
			BaseURL: "https://api.anthropic.com", Sort: 30,
			Models: []llmSeedModel{
				{ExternalID: "claude-3-5-haiku-20241022", Label: "Claude 3.5 Haiku"},
				{ExternalID: "claude-haiku-4-5", Label: "Claude Haiku 4.5"},
				{ExternalID: "claude-sonnet-4-5", Label: "Claude Sonnet 4.5"},
				{ExternalID: "claude-opus-4-6", Label: "Claude Opus 4.6"},
			},
		},
		{
			Slug: "groq", DisplayName: "Groq", Protocol: LLMProtocolOpenAICompat,
			BaseURL: "https://api.groq.com/openai/v1", Sort: 40,
			Models: []llmSeedModel{
				{ExternalID: "llama-3.3-70b-versatile", Label: "Llama 3.3 70B"},
				{ExternalID: "openai/gpt-oss-20b", Label: "GPT-OSS 20B"},
			},
		},
		{
			Slug: "openrouter", DisplayName: "OpenRouter", Protocol: LLMProtocolOpenAICompat,
			BaseURL: "https://openrouter.ai/api/v1", Sort: 50,
			Models: []llmSeedModel{
				{ExternalID: "openai/gpt-4o-mini", Label: "GPT-4o mini (via OpenRouter)"},
				{ExternalID: "anthropic/claude-sonnet-4", Label: "Claude Sonnet 4"},
			},
		},
		{
			Slug: "deepseek", DisplayName: "DeepSeek", Protocol: LLMProtocolOpenAICompat,
			BaseURL: "https://api.deepseek.com/v1", Sort: 60,
			Models: []llmSeedModel{
				{ExternalID: "deepseek-chat", Label: "DeepSeek Chat"},
				{ExternalID: "deepseek-reasoner", Label: "DeepSeek Reasoner"},
			},
		},
		{
			Slug: "gemini", DisplayName: "Google Gemini", Protocol: LLMProtocolOpenAICompat,
			BaseURL: "https://generativelanguage.googleapis.com/v1beta/openai", Sort: 70,
			Models: []llmSeedModel{
				{ExternalID: "gemini-2.0-flash", Label: "Gemini 2.0 Flash"},
				{ExternalID: "gemini-2.5-pro", Label: "Gemini 2.5 Pro"},
			},
		},
		{
			Slug: "compatible", DisplayName: "OpenAI-compatível", Protocol: LLMProtocolOpenAICompat,
			BaseURL: "", Sort: 90,
			Models: nil,
		},
	}
}

// EnsureLLMCatalog seeds providers/models once and migrates CodespaceSettings.
func EnsureLLMCatalog(db *gorm.DB) error {
	var n int64
	if err := db.Model(&LLMProvider{}).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		for _, seed := range llmCatalogSeed() {
			p := LLMProvider{
				Slug: seed.Slug, DisplayName: seed.DisplayName, Protocol: seed.Protocol,
				BaseURL: seed.BaseURL, Enabled: true, Sort: seed.Sort,
			}
			if err := db.Create(&p).Error; err != nil {
				return err
			}
			for i, m := range seed.Models {
				row := LLMModel{
					ProviderID: p.ID, ExternalID: m.ExternalID, Label: m.Label,
					Enabled: true, IsDefault: i == 0, Sort: (i + 1) * 10,
				}
				if err := db.Create(&row).Error; err != nil {
					return err
				}
			}
		}
	}
	return MigrateCodespaceSettingsToLLM(db)
}

// MigrateCodespaceSettingsToLLM copies the singleton key/default into LLMProvider.
func MigrateCodespaceSettingsToLLM(db *gorm.DB) error {
	var cs CodespaceSettings
	if err := db.First(&cs, 1).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil
		}
		return err
	}
	slug := strings.ToLower(strings.TrimSpace(cs.Provider))
	if slug == "" {
		slug = "glm"
	}
	var p LLMProvider
	if err := db.Where("slug = ?", slug).First(&p).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil
		}
		return err
	}
	updates := map[string]any{}
	if strings.TrimSpace(cs.APIKey) != "" && strings.TrimSpace(p.APIKey) == "" {
		updates["api_key"] = cs.APIKey
	}
	if strings.TrimSpace(cs.BaseURL) != "" && strings.TrimSpace(p.BaseURL) == "" {
		updates["base_url"] = strings.TrimSpace(cs.BaseURL)
	}
	if len(updates) > 0 {
		if err := db.Model(&p).Updates(updates).Error; err != nil {
			return err
		}
	}
	modelID := strings.TrimSpace(cs.Model)
	if modelID == "" {
		return nil
	}
	var m LLMModel
	err := db.Where("provider_id = ? AND external_id = ?", p.ID, modelID).First(&m).Error
	if err == gorm.ErrRecordNotFound {
		m = LLMModel{
			ProviderID: p.ID, ExternalID: modelID, Label: modelID + " (migrated)",
			Enabled: true, IsDefault: true, Sort: 1,
		}
		if err := db.Create(&m).Error; err != nil {
			return err
		}
	} else if err != nil {
		return err
	} else if !m.IsDefault {
		_ = db.Model(&LLMModel{}).Where("provider_id = ?", p.ID).Update("is_default", false).Error
		_ = db.Model(&m).Update("is_default", true).Error
	}
	return nil
}
