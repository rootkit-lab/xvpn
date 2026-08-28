package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/auth"
	"github.com/rootkit-lab/xvpn/server/internal/provision"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

type xcontainerSettingsJSON struct {
	MaxPerUser      int      `json:"max_per_user"`
	MaxPerUserSuper int      `json:"max_per_user_super"`
	MaxTotal        int      `json:"max_total"`
	Images          []string `json:"images"`
	ExtraPorts      []int    `json:"extra_ports"`
	HasServiceToken bool     `json:"has_service_token"`
}

func (a *App) loadOrInitXContainerSettings() (store.XContainerSettings, error) {
	var s store.XContainerSettings
	err := a.Store.DB.First(&s, 1).Error
	if err == nil {
		if strings.TrimSpace(s.ServiceTokenHash) == "" {
			if err := a.migrateServiceTokenFromCodespace(&s); err != nil {
				return s, err
			}
			if strings.TrimSpace(s.ServiceTokenHash) != "" {
				if err := a.Store.DB.Save(&s).Error; err != nil {
					return s, err
				}
			}
		}
		return s, nil
	}
	if err != gorm.ErrRecordNotFound {
		return s, err
	}
	s = store.XContainerSettings{ID: 1}
	if err := a.migrateServiceTokenFromCodespace(&s); err != nil {
		return s, err
	}
	if err := a.Store.DB.Create(&s).Error; err != nil {
		return s, err
	}
	return s, nil
}

// migrateServiceTokenFromCodespace copia o hash legado para o struct
// (caller persiste com Save/Create).
func (a *App) migrateServiceTokenFromCodespace(dst *store.XContainerSettings) error {
	if strings.TrimSpace(dst.ServiceTokenHash) != "" {
		return nil
	}
	var cs store.CodespaceSettings
	if err := a.Store.DB.First(&cs, 1).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil
		}
		return err
	}
	if strings.TrimSpace(cs.ServiceTokenHash) == "" {
		return nil
	}
	dst.ServiceTokenHash = cs.ServiceTokenHash
	return nil
}

func (a *App) handleGetXContainerSettings(c *gin.Context) {
	row, err := a.loadOrInitXContainerSettings()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao ler settings"})
		return
	}
	c.JSON(http.StatusOK, xcontainerSettingsJSON{
		MaxPerUser:      store.MaxXContainersPerUser,
		MaxPerUserSuper: store.MaxXContainersPerUserSuper,
		MaxTotal:        store.MaxXContainersTotal,
		Images:          provision.AllowedXContainerImages(),
		ExtraPorts:      store.XContainerExtraPortAllowlist(),
		HasServiceToken: strings.TrimSpace(row.ServiceTokenHash) != "",
	})
}

// handleIssueXContainerServiceToken rotaciona o Bearer de /api/services/llm/*.
// Alias legado: POST /config/xcodespaces/service-token.
func (a *App) handleIssueXContainerServiceToken(c *gin.Context) {
	plain, err := auth.GenerateRandomPassword()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	hash, err := auth.HashPassword(plain)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	row, err := a.loadOrInitXContainerSettings()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	row.ServiceTokenHash = hash
	if err := a.Store.DB.Save(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "erro interno"})
		return
	}
	_ = a.Store.LogAudit(callerUsername(c), "xcontainers.service-token", "rotate")
	c.JSON(http.StatusOK, gin.H{
		"service_token": plain,
		"chat_url":      "https://xadmin.corp.ihuull.com/api/services/llm/chat",
		"models_url":    "https://xadmin.corp.ihuull.com/api/services/llm/models",
	})
}
