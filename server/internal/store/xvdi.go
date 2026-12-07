package store

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

// XVDI — estações de trabalho geridas (VDI, paridade WorkSpaces · issue #175).
// Uma estação é uma instância XEC2 de uma golden image `ami-xvdi-*` com um dono
// (utilizador IAM). O lifecycle KVM continua a ser do XEC2 — o XVDI só orquestra.

// XVDIImagePrefix identifies golden workstation images in the XEC2 catalog.
const XVDIImagePrefix = "ami-xvdi-"

// XVDIDefaultPlan is the smallest plan that fits a desktop + IDEs.
const XVDIDefaultPlan = "ec2.small"

var (
	// ErrXVDIInvalidName is returned for an invalid workspace/instance slug.
	ErrXVDIInvalidName = errors.New("xvdi_invalid_name")
	// ErrXVDIInvalidImage is returned when the image is not a golden workstation.
	ErrXVDIInvalidImage = errors.New("xvdi_invalid_image")
	// ErrXVDINotEntitled is returned when the caller may not use XVDI.
	ErrXVDINotEntitled = errors.New("xvdi_not_entitled")
	// ErrXVDIWorkspaceNotFound is returned when no workspace matches.
	ErrXVDIWorkspaceNotFound = errors.New("xvdi_workspace_not_found")
)

// XVDIWorkspace is a managed cloud desktop backed by an XEC2 instance.
// The guest boots the golden image, enrols into XVPN at first boot (key
// generated in-guest) and is reached over the VPN via VNC/RDP.
type XVDIWorkspace struct {
	ID           uint       `gorm:"primaryKey" json:"id"`
	ClientID     uint       `gorm:"index;not null" json:"client_id"`
	OwnerUserID  uint       `gorm:"column:owner_user_id;index;not null" json:"owner_user_id"`
	Name         string     `gorm:"uniqueIndex;not null;size:64" json:"name"`
	InstanceID   uint       `gorm:"column:instance_id;uniqueIndex;not null" json:"instance_id"`
	ImageID      string     `gorm:"column:image_id;not null;size:128" json:"image_id"`
	PlanName     string     `gorm:"column:plan_name;not null;size:32" json:"plan_name"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	TerminatedAt *time.Time `gorm:"column:terminated_at" json:"terminated_at,omitempty"`
}

func (XVDIWorkspace) TableName() string { return "xvdi_workspaces" }

// IsXVDIImageID reports whether imageID is a golden workstation image.
func IsXVDIImageID(imageID string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(imageID)), XVDIImagePrefix)
}

// DefaultXVDIImageID returns the default golden workstation image.
func DefaultXVDIImageID() string { return XEC2ImageXVDIUbuntu2404 }

// ValidateXVDIImage ensures the image exists in the catalog and is an XVDI
// golden workstation — XVDI must not become a generic VM launcher.
func ValidateXVDIImage(imageID string) (*XEC2Image, error) {
	imageID = strings.TrimSpace(imageID)
	if imageID == "" {
		imageID = DefaultXVDIImageID()
	}
	if !IsXVDIImageID(imageID) {
		return nil, fmt.Errorf("%w: %q is not a %s* image", ErrXVDIInvalidImage, imageID, XVDIImagePrefix)
	}
	return GetXEC2Image(imageID)
}

// CreateXVDIWorkspace persists a workspace bound to an existing XEC2 instance.
func (s *Store) CreateXVDIWorkspace(ws *XVDIWorkspace) error {
	if s == nil || s.DB == nil {
		return gorm.ErrInvalidDB
	}
	if ws == nil {
		return fmt.Errorf("xvdi workspace nil")
	}
	name := strings.ToLower(strings.TrimSpace(ws.Name))
	if !ValidXEC2Name(name) {
		return fmt.Errorf("%w: %q", ErrXVDIInvalidName, ws.Name)
	}
	if ws.ClientID == 0 {
		return fmt.Errorf("client_id required")
	}
	if ws.OwnerUserID == 0 {
		return fmt.Errorf("owner_user_id required")
	}
	if ws.InstanceID == 0 {
		return fmt.Errorf("instance_id required")
	}
	if !IsXVDIImageID(ws.ImageID) {
		return fmt.Errorf("%w: %q", ErrXVDIInvalidImage, ws.ImageID)
	}
	ws.Name = name
	if strings.TrimSpace(ws.PlanName) == "" {
		ws.PlanName = XVDIDefaultPlan
	}
	return s.DB.Create(ws).Error
}

// GetXVDIWorkspace loads one workspace by primary key.
func (s *Store) GetXVDIWorkspace(id uint) (*XVDIWorkspace, error) {
	if s == nil || s.DB == nil {
		return nil, gorm.ErrInvalidDB
	}
	var ws XVDIWorkspace
	if err := s.DB.First(&ws, id).Error; err != nil {
		return nil, err
	}
	return &ws, nil
}

// GetXVDIWorkspaceByInstance loads the workspace backing an XEC2 instance.
func (s *Store) GetXVDIWorkspaceByInstance(instanceID uint) (*XVDIWorkspace, error) {
	if s == nil || s.DB == nil {
		return nil, gorm.ErrInvalidDB
	}
	var ws XVDIWorkspace
	if err := s.DB.Where("instance_id = ?", instanceID).First(&ws).Error; err != nil {
		return nil, err
	}
	return &ws, nil
}

// CountActiveXVDIWorkspaces counts non-terminated stations for a client (quota).
func CountActiveXVDIWorkspaces(db *gorm.DB, clientID uint) (int64, error) {
	if db == nil {
		return 0, gorm.ErrInvalidDB
	}
	var n int64
	err := db.Model(&XVDIWorkspace{}).Where("client_id = ? AND terminated_at IS NULL", clientID).Count(&n).Error
	return n, err
}

// ListXVDIWorkspaces returns the client's workspaces (newest first).
func (s *Store) ListXVDIWorkspaces(clientID uint) ([]XVDIWorkspace, error) {
	if s == nil || s.DB == nil {
		return nil, gorm.ErrInvalidDB
	}
	var rows []XVDIWorkspace
	err := s.DB.Where("client_id = ?", clientID).Order("id DESC").Find(&rows).Error
	return rows, err
}

// ListXVDIWorkspacesForOwner returns workspaces owned by one user (newest first).
func (s *Store) ListXVDIWorkspacesForOwner(ownerUserID uint) ([]XVDIWorkspace, error) {
	if s == nil || s.DB == nil {
		return nil, gorm.ErrInvalidDB
	}
	var rows []XVDIWorkspace
	err := s.DB.Where("owner_user_id = ?", ownerUserID).Order("id DESC").Find(&rows).Error
	return rows, err
}

// ListAllXVDIWorkspaces returns every workspace (operators only — scope=all).
func (s *Store) ListAllXVDIWorkspaces() ([]XVDIWorkspace, error) {
	if s == nil || s.DB == nil {
		return nil, gorm.ErrInvalidDB
	}
	var rows []XVDIWorkspace
	err := s.DB.Order("id DESC").Find(&rows).Error
	return rows, err
}

// MarkXVDIWorkspaceTerminated stamps terminated_at (idempotent).
func (s *Store) MarkXVDIWorkspaceTerminated(id uint) error {
	if s == nil || s.DB == nil {
		return gorm.ErrInvalidDB
	}
	ws, err := s.GetXVDIWorkspace(id)
	if err != nil {
		return err
	}
	if ws.TerminatedAt != nil {
		return nil
	}
	now := time.Now().UTC()
	return s.DB.Model(&XVDIWorkspace{}).Where("id = ?", id).Update("terminated_at", &now).Error
}

// XVDIEntitled reports whether a caller may use XVDI: operators (super_admin /
// admin) always may; everyone else needs the `xvdi` plan entitlement.
// Decision recorded in epic #173.
func XVDIEntitled(db *gorm.DB, role Role, clientID uint) bool {
	if role == RoleSuperAdmin || role == RoleAdmin {
		return true
	}
	_, ok := PlanLimitForClient(db, role, clientID, EntitlementXVDI)
	return ok
}
