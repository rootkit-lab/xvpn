package store

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"
)

// AllowedObjectPrefixes lists harvest consumers for the object store (#87).
var AllowedObjectPrefixes = map[string]struct{}{
	"es-ck": {},
	"es-bc": {},
	"es-wh": {},
	"es-ol": {},
}

var objectPrefixRE = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)

// ErrObjectQuotaExceeded is returned when prefix soft quota would be exceeded.
var ErrObjectQuotaExceeded = errors.New("object store prefix quota exceeded")

// ErrInvalidObjectPrefix is returned for missing/unknown consumer prefixes.
var ErrInvalidObjectPrefix = errors.New("invalid or unsupported object prefix")

// ObjectMeta is metadata for a content-addressed implant artefact blob.
type ObjectMeta struct {
	ID          uint      `gorm:"primaryKey" json:"-"`
	SHA256      string    `gorm:"size:64;uniqueIndex;not null" json:"sha256"`
	Prefix      string    `gorm:"size:32;index;not null" json:"prefix"`
	ContentType string    `gorm:"size:128" json:"content_type"`
	Size        int64     `gorm:"not null" json:"size"`
	RelPath     string    `gorm:"size:256;not null" json:"rel_path"`
	HubID       string    `gorm:"size:128" json:"hub_id,omitempty"`
	ClientTag   string    `gorm:"size:128;column:client_tag" json:"client_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"-"`
}

// NormalizeObjectPrefix validates and lowercases a consumer prefix.
func NormalizeObjectPrefix(raw string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(raw))
	if p == "" || !objectPrefixRE.MatchString(p) {
		return "", ErrInvalidObjectPrefix
	}
	if _, ok := AllowedObjectPrefixes[p]; !ok {
		return "", fmt.Errorf("%w: %q (allowed: es-ck, es-bc, es-wh, es-ol)", ErrInvalidObjectPrefix, p)
	}
	return p, nil
}

// SumObjectBytesByPrefix returns total stored bytes for a prefix.
func SumObjectBytesByPrefix(db *gorm.DB, prefix string) (int64, error) {
	var sum int64
	err := db.Model(&ObjectMeta{}).Where("prefix = ?", prefix).
		Select("COALESCE(SUM(size), 0)").Scan(&sum).Error
	if err != nil {
		return 0, err
	}
	return sum, nil
}

// AssertObjectPrefixQuota fails if adding addBytes would exceed quotaBytes.
// quotaBytes <= 0 disables the check (tests only — prod always configures).
func AssertObjectPrefixQuota(db *gorm.DB, prefix string, addBytes, quotaBytes int64) error {
	if quotaBytes <= 0 {
		return nil
	}
	used, err := SumObjectBytesByPrefix(db, prefix)
	if err != nil {
		return err
	}
	if used+addBytes > quotaBytes {
		return ErrObjectQuotaExceeded
	}
	return nil
}

// FindObjectMetaBySHA returns metadata or gorm.ErrRecordNotFound.
func FindObjectMetaBySHA(db *gorm.DB, sha string) (*ObjectMeta, error) {
	var m ObjectMeta
	if err := db.Where("sha256 = ?", strings.ToLower(strings.TrimSpace(sha))).First(&m).Error; err != nil {
		return nil, err
	}
	return &m, nil
}
