package store

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"
)

// XEC2 instance lifecycle statuses (discussion #1 · issues #121/#123).
const (
	XEC2StatusPending     = "pending"
	XEC2StatusRunning     = "running"
	XEC2StatusStopping    = "stopping"
	XEC2StatusStopped     = "stopped"
	XEC2StatusTerminating = "terminating"
	XEC2StatusTerminated  = "terminated"
	XEC2StatusError       = "error"
)

// OS types supported by XEC2 plans.
const (
	XEC2OSLinux   = "linux"
	XEC2OSWindows = "windows"
)

// Host allocatable budget for single-node nc-ph-3726 (discussion #1).
// Caps are the Σ of non-terminated VMs — host OS/Docker keep separate headroom.
const (
	XEC2HostHostname    = "nc-ph-3726"
	XEC2HostMaxVCPU     = 12
	XEC2HostMaxMemoryMB = 62 * 1024 // 62 GiB
	XEC2HostMaxDiskGB   = 800       // allocatable VM disks (≪ dual 960 GB NVMe)
)

var (
	// ErrXEC2QuotaExceeded is returned when create would exceed host Σ caps.
	ErrXEC2QuotaExceeded = errors.New("xec2_quota_exceeded")
	// ErrXEC2InvalidTransition is returned when status change is not allowed.
	ErrXEC2InvalidTransition = errors.New("xec2_invalid_transition")
	// ErrXEC2UnknownPlan is returned for an unknown plan name.
	ErrXEC2UnknownPlan = errors.New("xec2_unknown_plan")
	// ErrXEC2InvalidName is returned for an invalid instance name.
	ErrXEC2InvalidName = errors.New("xec2_invalid_name")
	// ErrXEC2InvalidOS is returned when OS is not allowed for the plan.
	ErrXEC2InvalidOS   = errors.New("xec2_invalid_os")
	ErrXEC2InvalidDisk = errors.New("xec2_invalid_disk")

	xec2NameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}[a-z0-9]$`)
)

// xec2Transitions maps from → allowed next statuses.
var xec2Transitions = map[string][]string{
	XEC2StatusPending:     {XEC2StatusRunning, XEC2StatusError, XEC2StatusTerminating},
	XEC2StatusRunning:     {XEC2StatusStopping, XEC2StatusTerminating, XEC2StatusError},
	XEC2StatusStopping:    {XEC2StatusStopped, XEC2StatusError},
	XEC2StatusStopped:     {XEC2StatusPending, XEC2StatusTerminating, XEC2StatusError},
	XEC2StatusTerminating: {XEC2StatusTerminated, XEC2StatusError},
	XEC2StatusTerminated:  {},
	XEC2StatusError:       {XEC2StatusPending, XEC2StatusStopped, XEC2StatusTerminating},
}

// XEC2Plan is a commercial/technical SKU (ec2.nano … ec2.large).
type XEC2Plan struct {
	Name     string   `json:"name"`
	VCPU     int      `json:"vcpu"`
	MemoryMB int      `json:"memory_mb"`
	DiskGB   int      `json:"disk_gb"`
	OSTypes  []string `json:"os_types"`
}

// xec2Plans is the canonical catalog (discussion #1 §C · issue #123).
var xec2Plans = []XEC2Plan{
	{Name: "ec2.nano", VCPU: 1, MemoryMB: 1024, DiskGB: 20, OSTypes: []string{XEC2OSLinux}},
	{Name: "ec2.micro", VCPU: 1, MemoryMB: 2048, DiskGB: 40, OSTypes: []string{XEC2OSLinux}},
	{Name: "ec2.small", VCPU: 2, MemoryMB: 4096, DiskGB: 80, OSTypes: []string{XEC2OSLinux, XEC2OSWindows}},
	{Name: "ec2.medium", VCPU: 4, MemoryMB: 8192, DiskGB: 160, OSTypes: []string{XEC2OSLinux, XEC2OSWindows}},
	{Name: "ec2.large", VCPU: 8, MemoryMB: 16384, DiskGB: 320, OSTypes: []string{XEC2OSLinux, XEC2OSWindows}},
}

// XEC2Instance is a KVM guest tracked by the core control-plane (data layer only).
type XEC2Instance struct {
	ID              uint       `gorm:"primaryKey" json:"id"`
	ClientID        uint       `gorm:"index;not null" json:"client_id"`
	Name            string     `gorm:"uniqueIndex;not null;size:64" json:"name"`
	Hostname        string     `gorm:"not null;size:128" json:"hostname"`
	PlanName        string     `gorm:"not null;size:32;index" json:"plan_name"`
	VCPU            int        `gorm:"column:vcpu;not null" json:"vcpu"`
	MemoryMB        int        `gorm:"column:memory_mb;not null" json:"memory_mb"`
	DiskGB          int        `gorm:"column:disk_gb;not null" json:"disk_gb"`
	OSType          string     `gorm:"column:os_type;not null;size:16" json:"os_type"`
	ImageID         string     `gorm:"column:image_id;size:128" json:"image_id,omitempty"`
	Status          string     `gorm:"not null;default:pending;index" json:"status"`
	StatusMessage   string     `gorm:"column:status_message;size:512" json:"status_message,omitempty"`
	PrivateIP       string     `gorm:"column:private_ip;size:64" json:"private_ip,omitempty"`
	PublicDomain    string     `gorm:"column:public_domain;size:255" json:"public_domain,omitempty"`
	VPNDomain       string     `gorm:"column:vpn_domain;size:255" json:"vpn_domain,omitempty"`
	SSHKeyID        *uint      `gorm:"column:ssh_key_id" json:"ssh_key_id,omitempty"`
	SecurityGroupID *uint      `gorm:"column:security_group_id" json:"security_group_id,omitempty"`
	TagsJSON        string     `gorm:"column:tags_json;type:text" json:"-"`
	UserData        string     `gorm:"column:user_data;type:text" json:"user_data,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	TerminatedAt    *time.Time `gorm:"column:terminated_at" json:"terminated_at,omitempty"`

	Client Client `gorm:"foreignKey:ClientID" json:"-"`
}

// XEC2Allocation is the Σ of resources across non-terminated instances.
type XEC2Allocation struct {
	VCPU     int
	MemoryMB int
	DiskGB   int
	Count    int64
}

// CanTransition reports whether from → to is a valid XEC2 lifecycle step.
func CanTransition(from, to string) bool {
	if from == to {
		return false
	}
	allowed, ok := xec2Transitions[from]
	if !ok {
		return false
	}
	for _, s := range allowed {
		if s == to {
			return true
		}
	}
	return false
}

// ListXEC2Plans returns a copy of the plan catalog.
func ListXEC2Plans() []XEC2Plan {
	out := make([]XEC2Plan, len(xec2Plans))
	copy(out, xec2Plans)
	return out
}

// GetXEC2Plan looks up a plan by name (e.g. "ec2.nano").
func GetXEC2Plan(name string) (*XEC2Plan, error) {
	name = strings.TrimSpace(name)
	for i := range xec2Plans {
		if xec2Plans[i].Name == name {
			p := xec2Plans[i]
			return &p, nil
		}
	}
	return nil, fmt.Errorf("%w: %q", ErrXEC2UnknownPlan, name)
}

// ValidXEC2Name validates the instance slug (public/vpn DNS label).
func ValidXEC2Name(name string) bool {
	return xec2NameRe.MatchString(name)
}

// PlanAllowsOS reports whether plan includes osType.
func PlanAllowsOS(plan XEC2Plan, osType string) bool {
	osType = strings.ToLower(strings.TrimSpace(osType))
	for _, o := range plan.OSTypes {
		if o == osType {
			return true
		}
	}
	return false
}

// xec2ActiveStatusClause excludes terminal instances from quota math.
func xec2ActiveStatusClause() []string {
	return []string{
		XEC2StatusPending,
		XEC2StatusRunning,
		XEC2StatusStopping,
		XEC2StatusStopped,
		XEC2StatusTerminating,
		XEC2StatusError,
	}
}

// SumXEC2Allocation returns Σ vCPU/RAM/disk for non-terminated instances.
// When clientID > 0, only that client's instances are counted.
func SumXEC2Allocation(db *gorm.DB, clientID uint) (XEC2Allocation, error) {
	var alloc XEC2Allocation
	if db == nil {
		return alloc, gorm.ErrInvalidDB
	}
	q := db.Model(&XEC2Instance{}).Where("status IN ?", xec2ActiveStatusClause())
	if clientID > 0 {
		q = q.Where("client_id = ?", clientID)
	}
	type row struct {
		VCPU     int   `gorm:"column:vcpu"`
		MemoryMB int   `gorm:"column:memory_mb"`
		DiskGB   int   `gorm:"column:disk_gb"`
		Count    int64 `gorm:"column:count"`
	}
	var r row
	err := q.Select(
		"COALESCE(SUM(vcpu), 0) AS vcpu, COALESCE(SUM(memory_mb), 0) AS memory_mb, COALESCE(SUM(disk_gb), 0) AS disk_gb, COUNT(*) AS count",
	).Scan(&r).Error
	if err != nil {
		return alloc, err
	}
	alloc.VCPU = r.VCPU
	alloc.MemoryMB = r.MemoryMB
	alloc.DiskGB = r.DiskGB
	alloc.Count = r.Count
	return alloc, nil
}

// CheckXEC2Quota fails if adding plan would exceed host Σ caps on nc-ph-3726.
// clientID is reserved for future per-client entitlements; host global is enforced now.
func CheckXEC2Quota(db *gorm.DB, clientID uint, plan XEC2Plan) error {
	_ = clientID
	host, err := SumXEC2Allocation(db, 0)
	if err != nil {
		return err
	}
	if host.VCPU+plan.VCPU > XEC2HostMaxVCPU {
		return fmt.Errorf("%w: vcpu %d+%d > %d", ErrXEC2QuotaExceeded, host.VCPU, plan.VCPU, XEC2HostMaxVCPU)
	}
	if host.MemoryMB+plan.MemoryMB > XEC2HostMaxMemoryMB {
		return fmt.Errorf("%w: memory_mb %d+%d > %d", ErrXEC2QuotaExceeded, host.MemoryMB, plan.MemoryMB, XEC2HostMaxMemoryMB)
	}
	if host.DiskGB+plan.DiskGB > XEC2HostMaxDiskGB {
		return fmt.Errorf("%w: disk_gb %d+%d > %d", ErrXEC2QuotaExceeded, host.DiskGB, plan.DiskGB, XEC2HostMaxDiskGB)
	}
	return nil
}

// CreateXEC2Instance validates name/plan/OS, enforces host quota, and persists.
func (s *Store) CreateXEC2Instance(inst *XEC2Instance) error {
	if s == nil || s.DB == nil {
		return gorm.ErrInvalidDB
	}
	if inst == nil {
		return fmt.Errorf("xec2 instance nil")
	}
	name := strings.ToLower(strings.TrimSpace(inst.Name))
	if !ValidXEC2Name(name) {
		return fmt.Errorf("%w: %q", ErrXEC2InvalidName, inst.Name)
	}
	plan, err := GetXEC2Plan(inst.PlanName)
	if err != nil {
		return err
	}
	osType := strings.ToLower(strings.TrimSpace(inst.OSType))
	imageID := strings.TrimSpace(inst.ImageID)
	if imageID != "" {
		img, err := ValidateXEC2ImageForPlan(imageID, *plan)
		if err != nil {
			return err
		}
		if osType == "" {
			osType = img.OSType
		} else if osType != img.OSType {
			return fmt.Errorf("%w: image %s is %q, got %q", ErrXEC2InvalidOS, img.ImageID, img.OSType, osType)
		}
		inst.ImageID = img.ImageID
	}
	if osType == "" {
		osType = XEC2OSLinux
	}
	if !PlanAllowsOS(*plan, osType) {
		return fmt.Errorf("%w: plan %s does not allow %q", ErrXEC2InvalidOS, plan.Name, osType)
	}
	if inst.ClientID == 0 {
		return fmt.Errorf("client_id required")
	}
	diskGB := plan.DiskGB
	if inst.DiskGB > 0 {
		diskGB = inst.DiskGB
	}
	if imageID != "" {
		if img, imgErr := GetXEC2Image(imageID); imgErr == nil && img != nil {
			if diskGB < img.MinDiskGB {
				return fmt.Errorf("%w: disk_gb %d < image min %d", ErrXEC2InvalidDisk, diskGB, img.MinDiskGB)
			}
		}
	}
	if diskGB > plan.DiskGB {
		return fmt.Errorf("%w: disk_gb %d > plan max %d", ErrXEC2InvalidDisk, diskGB, plan.DiskGB)
	}
	if diskGB < 8 {
		return fmt.Errorf("%w: disk_gb %d < minimum 8", ErrXEC2InvalidDisk, diskGB)
	}
	quotaPlan := *plan
	quotaPlan.DiskGB = diskGB
	if err := CheckXEC2Quota(s.DB, inst.ClientID, quotaPlan); err != nil {
		return err
	}

	inst.Name = name
	if strings.TrimSpace(inst.Hostname) == "" {
		inst.Hostname = name
	}
	inst.PlanName = plan.Name
	inst.VCPU = plan.VCPU
	inst.MemoryMB = plan.MemoryMB
	inst.DiskGB = diskGB
	inst.OSType = osType
	if inst.Status == "" {
		inst.Status = XEC2StatusPending
	}
	if inst.Status != XEC2StatusPending {
		return fmt.Errorf("create status must be %q", XEC2StatusPending)
	}
	if err := s.assignXEC2NetworkingDefaults(inst); err != nil {
		return err
	}
	return s.DB.Create(inst).Error
}

// GetXEC2Instance loads one instance by primary key.
func (s *Store) GetXEC2Instance(id uint) (*XEC2Instance, error) {
	if s == nil || s.DB == nil {
		return nil, gorm.ErrInvalidDB
	}
	var inst XEC2Instance
	if err := s.DB.First(&inst, id).Error; err != nil {
		return nil, err
	}
	return &inst, nil
}

// ListXEC2Instances returns instances for a client (all statuses, newest first).
func (s *Store) ListXEC2Instances(clientID uint) ([]XEC2Instance, error) {
	if s == nil || s.DB == nil {
		return nil, gorm.ErrInvalidDB
	}
	var rows []XEC2Instance
	err := s.DB.Where("client_id = ?", clientID).Order("id DESC").Find(&rows).Error
	return rows, err
}

// UpdateXEC2InstanceStatus enforces CanTransition and persists the new status.
func (s *Store) UpdateXEC2InstanceStatus(id uint, newStatus string) error {
	return s.UpdateXEC2InstanceStatusMsg(id, newStatus, "")
}

// UpdateXEC2InstanceStatusMsg is UpdateXEC2InstanceStatus with an optional
// operator-facing status_message (used for status=error after provision failure).
func (s *Store) UpdateXEC2InstanceStatusMsg(id uint, newStatus, message string) error {
	if s == nil || s.DB == nil {
		return gorm.ErrInvalidDB
	}
	newStatus = strings.TrimSpace(newStatus)
	inst, err := s.GetXEC2Instance(id)
	if err != nil {
		return err
	}
	if !CanTransition(inst.Status, newStatus) {
		return fmt.Errorf("%w: %s → %s", ErrXEC2InvalidTransition, inst.Status, newStatus)
	}
	updates := map[string]any{"status": newStatus}
	switch newStatus {
	case XEC2StatusError:
		updates["status_message"] = truncateXEC2StatusMessage(message)
	case XEC2StatusRunning, XEC2StatusStopped, XEC2StatusTerminated, XEC2StatusPending:
		updates["status_message"] = ""
	}
	if newStatus == XEC2StatusTerminated {
		now := time.Now()
		updates["terminated_at"] = &now
	}
	return s.DB.Model(&XEC2Instance{}).Where("id = ?", id).Updates(updates).Error
}

func truncateXEC2StatusMessage(msg string) string {
	msg = strings.TrimSpace(msg)
	if len(msg) > 512 {
		return msg[:509] + "..."
	}
	return msg
}

// ListXEC2InstancesByStatus returns instances in the given status (newest first).
func (s *Store) ListXEC2InstancesByStatus(status string) ([]XEC2Instance, error) {
	if s == nil || s.DB == nil {
		return nil, gorm.ErrInvalidDB
	}
	status = strings.TrimSpace(status)
	var rows []XEC2Instance
	err := s.DB.Where("status = ?", status).Order("id DESC").Find(&rows).Error
	return rows, err
}

// UpdateXEC2InstanceSSHKeyID associates (or clears) the key pair on an instance.
func (s *Store) UpdateXEC2InstanceSSHKeyID(id uint, keyID *uint) error {
	if s == nil || s.DB == nil {
		return gorm.ErrInvalidDB
	}
	return s.DB.Model(&XEC2Instance{}).Where("id = ?", id).Update("ssh_key_id", keyID).Error
}

// UpdateXEC2InstanceSecurityGroupID attaches (or clears) a security group on an instance.
func (s *Store) UpdateXEC2InstanceSecurityGroupID(id uint, sgID *uint) error {
	if s == nil || s.DB == nil {
		return gorm.ErrInvalidDB
	}
	return s.DB.Model(&XEC2Instance{}).Where("id = ?", id).Update("security_group_id", sgID).Error
}

// TerminateXEC2Instance moves the instance toward terminated (via terminating).
// Idempotent if already terminated.
func (s *Store) TerminateXEC2Instance(id uint) error {
	if s == nil || s.DB == nil {
		return gorm.ErrInvalidDB
	}
	inst, err := s.GetXEC2Instance(id)
	if err != nil {
		return err
	}
	if inst.Status == XEC2StatusTerminated {
		return nil
	}
	if inst.Status != XEC2StatusTerminating {
		if err := s.UpdateXEC2InstanceStatus(id, XEC2StatusTerminating); err != nil {
			return err
		}
	}
	return s.UpdateXEC2InstanceStatus(id, XEC2StatusTerminated)
}
