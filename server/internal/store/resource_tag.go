package store

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"
)

// ResourceTag is a key/value label on a platform resource identified by
// PublicID (PLAN.md §6.0 — resource IDs + tags).
type ResourceTag struct {
	ID               uint   `gorm:"primaryKey"`
	ResourceType     string `gorm:"uniqueIndex:idx_resource_tag;size:32;not null"`
	ResourcePublicID string `gorm:"uniqueIndex:idx_resource_tag;size:64;not null"`
	Key              string `gorm:"uniqueIndex:idx_resource_tag;size:64;not null"`
	Value            string `gorm:"size:256;not null"`
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

func (ResourceTag) TableName() string { return "resource_tags" }

var (
	tagKeyRe   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._/-]{0,62}$`)
	tagValueRe = regexp.MustCompile(`^[\x20-\x7E]{0,256}$`)
)

// ErrResourceNotFound is returned when the tagged target does not exist.
var ErrResourceNotFound = errors.New("recurso não encontrado")

// ErrUnsupportedResourceType is returned for types without a resolver yet.
var ErrUnsupportedResourceType = errors.New("tipo de recurso não suportado para tags")

// NormalizeResourceType maps path segment / prefix to store type.
func NormalizeResourceType(t string) string {
	t = strings.TrimSpace(strings.ToLower(t))
	switch t {
	case PrefixServiceAccount, "service-account", "service_account":
		return PrefixServiceAccount
	case PrefixXContainer, "xcontainer", "container":
		return PrefixXContainer
	case PrefixNetwork, "network", "overlay":
		return PrefixNetwork
	case PrefixService, "service":
		return PrefixService
	case PrefixClient, "client":
		return PrefixClient
	case PrefixAPIKey, "api-key", "api_key":
		return PrefixAPIKey
	default:
		return t
	}
}

// ResourceExists reports whether a public resource of the given type exists.
// Piloto Fase 77: só ServiceAccount está resolvido; outros tipos → unsupported.
func ResourceExists(db *gorm.DB, resourceType, publicID string) error {
	if db == nil {
		return gorm.ErrInvalidDB
	}
	rt := NormalizeResourceType(resourceType)
	publicID = strings.TrimSpace(publicID)
	if publicID == "" {
		return ErrResourceNotFound
	}
	switch rt {
	case PrefixServiceAccount:
		var n int64
		if err := db.Model(&ServiceAccount{}).Where("public_id = ?", publicID).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return ErrResourceNotFound
		}
		return nil
	case PrefixNetwork:
		var n int64
		if err := db.Model(&OverlayNetwork{}).Where("public_id = ?", publicID).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return ErrResourceNotFound
		}
		return nil
	default:
		return ErrUnsupportedResourceType
	}
}

// ListResourceTags returns all tags for a resource as key→value.
func ListResourceTags(db *gorm.DB, resourceType, publicID string) (map[string]string, error) {
	if err := ResourceExists(db, resourceType, publicID); err != nil {
		return nil, err
	}
	rt := NormalizeResourceType(resourceType)
	var rows []ResourceTag
	if err := db.Where("resource_type = ? AND resource_public_id = ?", rt, publicID).
		Order("key").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Key] = r.Value
	}
	return out, nil
}

// UpsertResourceTags validates and upserts tags (partial merge).
func UpsertResourceTags(db *gorm.DB, resourceType, publicID string, tags map[string]string) (map[string]string, error) {
	if err := ResourceExists(db, resourceType, publicID); err != nil {
		return nil, err
	}
	if len(tags) == 0 {
		return nil, fmt.Errorf("tags vazias")
	}
	rt := NormalizeResourceType(resourceType)
	for k, v := range tags {
		k = strings.TrimSpace(k)
		if !tagKeyRe.MatchString(k) {
			return nil, fmt.Errorf("chave de tag inválida: %q", k)
		}
		if !tagValueRe.MatchString(v) {
			return nil, fmt.Errorf("valor de tag inválido para %q", k)
		}
		var existing ResourceTag
		err := db.Where("resource_type = ? AND resource_public_id = ? AND key = ?", rt, publicID, k).
			First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			row := ResourceTag{
				ResourceType:     rt,
				ResourcePublicID: publicID,
				Key:              k,
				Value:            v,
			}
			if err := db.Create(&row).Error; err != nil {
				return nil, err
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		if err := db.Model(&existing).Update("value", v).Error; err != nil {
			return nil, err
		}
	}
	return ListResourceTags(db, rt, publicID)
}

// DeleteResourceTag removes one tag key.
func DeleteResourceTag(db *gorm.DB, resourceType, publicID, key string) error {
	if err := ResourceExists(db, resourceType, publicID); err != nil {
		return err
	}
	rt := NormalizeResourceType(resourceType)
	key = strings.TrimSpace(key)
	res := db.Where("resource_type = ? AND resource_public_id = ? AND key = ?", rt, publicID, key).
		Delete(&ResourceTag{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
