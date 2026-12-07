package store

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// API key secret prefix — high-entropy random after this marker.
const APIKeySecretPrefix = "xvpn_"

const apiKeySecretBytes = 24

// ScopeForge / ScopeGit — ApiKey scopes for forge API and git Smart HTTP (#186).
const (
	ScopeForge = "forge"
	ScopeGit   = "git"
)

// ServiceAccount is a non-human identity for /api/v1 (PLAN.md §6.0).
// Optional UserID links a RoleBot forge user so the same ApiKey can call
// /api/projects/… and git Smart HTTP (docs/areas/xgit-agents.md, #186).
type ServiceAccount struct {
	ID        uint   `gorm:"primaryKey"`
	PublicID  string `gorm:"uniqueIndex;size:64;not null"`
	ClientID  *uint  `gorm:"index"` // nil = platform-scoped
	Name      string `gorm:"size:128;not null"`
	CreatedBy uint   `gorm:"not null"`
	UserID    *uint  `gorm:"index"` // linked forge bot user (RoleBot); nil = platform-only
	Disabled  bool   `gorm:"not null;default:false"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

func (ServiceAccount) TableName() string { return "service_accounts" }

// ApiKey is a hashed credential for a ServiceAccount. The plaintext secret
// is returned once at creation and never stored.
type ApiKey struct {
	ID               uint     `gorm:"primaryKey"`
	PublicID         string   `gorm:"uniqueIndex;size:64;not null"`
	ServiceAccountID uint     `gorm:"index;not null"`
	Prefix           string   `gorm:"size:16;not null"` // UI hint (not secret)
	Hash             string   `gorm:"size:128;not null"`
	Scopes           []string `gorm:"serializer:json"`
	LastUsedAt       *time.Time
	ExpiresAt        *time.Time
	Disabled         bool `gorm:"not null;default:false"`
	CreatedAt        time.Time
}

func (ApiKey) TableName() string { return "api_keys" }

// ErrAPIKeyInvalid is returned when lookup/verify fails.
var ErrAPIKeyInvalid = errors.New("api key inválida")

// HashAPIKeySecret stores a SHA-256 hex digest of the full secret.
func HashAPIKeySecret(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// GenerateAPIKeySecret returns a new plaintext secret (xvpn_…).
func GenerateAPIKeySecret() (string, error) {
	buf := make([]byte, apiKeySecretBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("gerando api key: %w", err)
	}
	return APIKeySecretPrefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

// APIKeyPrefixForUI returns a short non-secret prefix for listings.
func APIKeyPrefixForUI(secret string) string {
	if len(secret) <= 12 {
		return secret
	}
	return secret[:12]
}

// CreateServiceAccount inserts a SA with a fresh PublicID.
func CreateServiceAccount(db *gorm.DB, name string, createdBy uint, clientID *uint) (*ServiceAccount, error) {
	if db == nil {
		return nil, gorm.ErrInvalidDB
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("nome obrigatório")
	}
	pid, err := NewPublicID(PrefixServiceAccount)
	if err != nil {
		return nil, err
	}
	sa := &ServiceAccount{
		PublicID:  pid,
		ClientID:  clientID,
		Name:      name,
		CreatedBy: createdBy,
	}
	if err := db.Create(sa).Error; err != nil {
		return nil, err
	}
	return sa, nil
}

// CreateAPIKeyForSA creates a key; returns the plaintext secret once.
func CreateAPIKeyForSA(db *gorm.DB, saID uint, scopes []string, expiresAt *time.Time) (*ApiKey, string, error) {
	if db == nil {
		return nil, "", gorm.ErrInvalidDB
	}
	secret, err := GenerateAPIKeySecret()
	if err != nil {
		return nil, "", err
	}
	pid, err := NewPublicID(PrefixAPIKey)
	if err != nil {
		return nil, "", err
	}
	if scopes == nil {
		scopes = []string{}
	}
	k := &ApiKey{
		PublicID:         pid,
		ServiceAccountID: saID,
		Prefix:           APIKeyPrefixForUI(secret),
		Hash:             HashAPIKeySecret(secret),
		Scopes:           scopes,
		ExpiresAt:        expiresAt,
	}
	if err := db.Create(k).Error; err != nil {
		return nil, "", err
	}
	return k, secret, nil
}

// APIKeyHasAnyScope reports whether scopes include any wanted value or "*".
func APIKeyHasAnyScope(scopes []string, wanted ...string) bool {
	want := make(map[string]struct{}, len(wanted))
	for _, s := range wanted {
		want[s] = struct{}{}
	}
	for _, s := range scopes {
		if s == "*" {
			return true
		}
		if _, ok := want[s]; ok {
			return true
		}
	}
	return false
}

// LookupAPIKeyBySecret finds an active key matching the secret.
func LookupAPIKeyBySecret(db *gorm.DB, secret string) (*ApiKey, *ServiceAccount, error) {
	if db == nil {
		return nil, nil, gorm.ErrInvalidDB
	}
	secret = strings.TrimSpace(secret)
	if !strings.HasPrefix(secret, APIKeySecretPrefix) {
		return nil, nil, ErrAPIKeyInvalid
	}
	hash := HashAPIKeySecret(secret)
	var key ApiKey
	if err := db.Where("hash = ? AND disabled = ?", hash, false).First(&key).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, ErrAPIKeyInvalid
		}
		return nil, nil, err
	}
	// Defense in depth: constant-time compare of hash strings.
	if subtle.ConstantTimeCompare([]byte(key.Hash), []byte(hash)) != 1 {
		return nil, nil, ErrAPIKeyInvalid
	}
	if key.ExpiresAt != nil && time.Now().After(*key.ExpiresAt) {
		return nil, nil, ErrAPIKeyInvalid
	}
	var sa ServiceAccount
	if err := db.First(&sa, key.ServiceAccountID).Error; err != nil {
		return nil, nil, err
	}
	if sa.Disabled {
		return nil, nil, ErrAPIKeyInvalid
	}
	now := time.Now()
	_ = db.Model(&key).Update("last_used_at", now).Error
	return &key, &sa, nil
}
