package store

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	// ErrXEC2UnknownImage is returned when image_id is not in the catalog.
	ErrXEC2UnknownImage = errors.New("xec2_unknown_image")
	// ErrXEC2ImagePlanTooSmall is returned when the plan cannot host the image
	// (e.g. Windows requires ≥ ec2.small / 4096 MB RAM).
	ErrXEC2ImagePlanTooSmall = errors.New("xec2_image_plan_too_small")
)

// XEC2Image is a KVM guest image (AMI-style catalog entry).
// Built-in public images live in memory; optional client-scoped rows may be
// persisted later (AutoMigrate via allModels).
type XEC2Image struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	ImageID   string    `gorm:"uniqueIndex;not null;size:64" json:"image_id"`
	Name      string    `gorm:"not null;size:128" json:"name"`
	OSType    string    `gorm:"column:os_type;not null;size:16" json:"os_type"`
	Version   string    `gorm:"size:64" json:"version"`
	MinDiskGB int       `gorm:"column:min_disk_gb;not null" json:"min_disk_gb"`
	MinRAMMB  int       `gorm:"column:min_ram_mb;not null" json:"min_ram_mb"`
	Path      string    `gorm:"not null;size:512" json:"path"`
	IsPublic  bool      `gorm:"not null;default:true" json:"is_public"`
	ClientID  *uint     `gorm:"index" json:"client_id,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Built-in image IDs (issue #122 / #146 / #172).
const (
	XEC2ImageUbuntu2404        = "ami-ubuntu-2404"
	XEC2ImageUbuntu2204        = "ami-ubuntu-2204"
	XEC2ImageUbuntu2404Desktop = "ami-ubuntu-2404-desktop"
	XEC2ImageKaliRolling       = "ami-kali-rolling"
	XEC2ImageKaliXFCE          = "ami-kali-xfce"
	XEC2ImagePopOSDesktop      = "ami-pop-os-desktop"
	XEC2ImageParrotDesktop     = "ami-parrot-desktop"
	// XEC2ImageXVDIUbuntu2404 is the XVDI golden workstation (issue #174):
	// Ubuntu 24.04 Desktop + xvpn-client pré-instalado + VSCode + Cursor.
	XEC2ImageXVDIUbuntu2404 = "ami-xvdi-ubuntu-2404"
	XEC2ImageWin2022        = "ami-win-2022"
	XEC2ImageRouterOS       = "ami-routeros"
	XEC2ImageDebian12       = "ami-debian-12"
	XEC2ImageAlpine         = "ami-alpine"
	XEC2ImageFedora         = "ami-fedora"
)

// xec2BuiltinImages is the default public catalog on nc-ph-3726.
// Paths are planned qcow2 locations — seed via scripts/xec2-fetch-images.sh.
var xec2BuiltinImages = []XEC2Image{
	{
		ImageID:   XEC2ImageUbuntu2404,
		Name:      "Ubuntu 24.04 LTS",
		OSType:    XEC2OSLinux,
		Version:   "24.04",
		MinDiskGB: 20,
		MinRAMMB:  1024,
		Path:      "/var/lib/libvirt/images/ubuntu-24.04.qcow2",
		IsPublic:  true,
	},
	{
		ImageID:   XEC2ImageUbuntu2204,
		Name:      "Ubuntu 22.04 LTS",
		OSType:    XEC2OSLinux,
		Version:   "22.04",
		MinDiskGB: 20,
		MinRAMMB:  1024,
		Path:      "/var/lib/libvirt/images/ubuntu-22.04.qcow2",
		IsPublic:  true,
	},
	{
		ImageID:   XEC2ImageKaliRolling,
		Name:      "Kali Linux (rolling cloud)",
		OSType:    XEC2OSLinux,
		Version:   "rolling",
		MinDiskGB: 20,
		MinRAMMB:  2048, // cloud image is heavier than Ubuntu
		Path:      "/var/lib/libvirt/images/kali-rolling.qcow2",
		IsPublic:  true,
	},
	{
		ImageID:   XEC2ImageKaliXFCE,
		Name:      "Kali Linux XFCE Desktop",
		OSType:    XEC2OSLinux,
		Version:   "xfce",
		MinDiskGB: 40,
		MinRAMMB:  4096, // desktop + VNC — ≥ ec2.small
		Path:      "/var/lib/libvirt/images/kali-xfce.qcow2",
		IsPublic:  true,
	},
	{
		ImageID:   XEC2ImageUbuntu2404Desktop,
		Name:      "Ubuntu 24.04 Desktop",
		OSType:    XEC2OSLinux,
		Version:   "24.04-desktop",
		MinDiskGB: 40,
		MinRAMMB:  4096,
		Path:      "/var/lib/libvirt/images/ubuntu-24.04-desktop.qcow2",
		IsPublic:  true,
	},
	{
		ImageID:   XEC2ImagePopOSDesktop,
		Name:      "Pop!_OS Desktop",
		OSType:    XEC2OSLinux,
		Version:   "24.04",
		MinDiskGB: 40,
		MinRAMMB:  4096,
		Path:      "/var/lib/libvirt/images/pop-os-desktop.qcow2",
		IsPublic:  true,
	},
	{
		ImageID:   XEC2ImageParrotDesktop,
		Name:      "Parrot Security OS Desktop",
		OSType:    XEC2OSLinux,
		Version:   "home",
		MinDiskGB: 40,
		MinRAMMB:  4096,
		Path:      "/var/lib/libvirt/images/parrot-desktop.qcow2",
		IsPublic:  true,
	},
	{
		ImageID:   XEC2ImageXVDIUbuntu2404,
		Name:      "XVDI Workstation (Ubuntu 24.04 + XVPN + VSCode/Cursor)",
		OSType:    XEC2OSLinux,
		Version:   "24.04-xvdi-20260904",
		MinDiskGB: 50, // desktop + IDEs (VSCode/Cursor) + code-server
		MinRAMMB:  4096,
		Path:      "/var/lib/libvirt/images/xvdi-ubuntu-24.04.qcow2",
		IsPublic:  true,
	},
	{
		ImageID:   XEC2ImageWin2022,
		Name:      "Windows Server 2022 (Evaluation)",
		OSType:    XEC2OSWindows,
		Version:   "2022",
		MinDiskGB: 60,
		MinRAMMB:  4096, // requires at least ec2.small
		Path:      "/var/lib/libvirt/images/windows-server-2022.qcow2",
		IsPublic:  true,
	},
	{
		ImageID:   XEC2ImageRouterOS,
		Name:      "MikroTik RouterOS CHR",
		OSType:    XEC2OSLinux,
		Version:   "chr",
		MinDiskGB: 20,
		MinRAMMB:  1024,
		Path:      "/var/lib/libvirt/images/routeros-chr.qcow2",
		IsPublic:  true,
	},
	{
		ImageID:   XEC2ImageDebian12,
		Name:      "Debian 12 (bookworm cloud)",
		OSType:    XEC2OSLinux,
		Version:   "12",
		MinDiskGB: 20,
		MinRAMMB:  1024,
		Path:      "/var/lib/libvirt/images/debian-12.qcow2",
		IsPublic:  true,
	},
	{
		ImageID:   XEC2ImageAlpine,
		Name:      "Alpine Linux (cloud)",
		OSType:    XEC2OSLinux,
		Version:   "virt",
		MinDiskGB: 20,
		MinRAMMB:  1024,
		Path:      "/var/lib/libvirt/images/alpine.qcow2",
		IsPublic:  true,
	},
	{
		ImageID:   XEC2ImageFedora,
		Name:      "Fedora Server (cloud)",
		OSType:    XEC2OSLinux,
		Version:   "lts",
		MinDiskGB: 20,
		MinRAMMB:  1024,
		Path:      "/var/lib/libvirt/images/fedora-server.qcow2",
		IsPublic:  true,
	},
}

// ListXEC2Images returns a copy of the built-in image catalog.
func ListXEC2Images() []XEC2Image {
	out := make([]XEC2Image, len(xec2BuiltinImages))
	copy(out, xec2BuiltinImages)
	return out
}

// GetXEC2Image looks up a built-in image by image_id (e.g. ami-ubuntu-2404).
func GetXEC2Image(imageID string) (*XEC2Image, error) {
	imageID = strings.TrimSpace(imageID)
	if imageID == "" {
		return nil, fmt.Errorf("%w: empty", ErrXEC2UnknownImage)
	}
	for i := range xec2BuiltinImages {
		if xec2BuiltinImages[i].ImageID == imageID {
			img := xec2BuiltinImages[i]
			return &img, nil
		}
	}
	return nil, fmt.Errorf("%w: %q", ErrXEC2UnknownImage, imageID)
}

// ValidateXEC2ImageForPlan checks image exists and plan meets min RAM/disk
// (Windows images require ≥ 4096 MB / ec2.small).
func ValidateXEC2ImageForPlan(imageID string, plan XEC2Plan) (*XEC2Image, error) {
	img, err := GetXEC2Image(imageID)
	if err != nil {
		return nil, err
	}
	if plan.MemoryMB < img.MinRAMMB {
		return nil, fmt.Errorf("%w: image %s needs ≥%d MB RAM (plan %s has %d)",
			ErrXEC2ImagePlanTooSmall, img.ImageID, img.MinRAMMB, plan.Name, plan.MemoryMB)
	}
	if plan.DiskGB < img.MinDiskGB {
		return nil, fmt.Errorf("%w: image %s needs ≥%d GB disk (plan %s has %d)",
			ErrXEC2ImagePlanTooSmall, img.ImageID, img.MinDiskGB, plan.Name, plan.DiskGB)
	}
	if !PlanAllowsOS(plan, img.OSType) {
		return nil, fmt.Errorf("%w: plan %s does not allow %q", ErrXEC2InvalidOS, plan.Name, img.OSType)
	}
	return img, nil
}
