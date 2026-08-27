package store

import (
	"errors"
	"regexp"
	"time"

	"gorm.io/gorm"
)

const (
	XContainerStopped  = "stopped"
	XContainerStarting = "starting"
	XContainerRunning  = "running"
	XContainerError    = "error"

	XContainerNetworkPublic = "public"
	XContainerNetworkVPN    = "vpn"

	DefaultXContainerImage = "ubuntu:24.04"
	MaxXContainersPerUser  = 3
	MaxXContainersTotal    = 16
)

// XContainerPortMin/Max — publish só 127.0.0.1 (PLAN.md §5). Não no ufw.
const (
	XContainerPortMin = 20000
	XContainerPortMax = 20063
)

var xcontainerNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}[a-z0-9]$`)

// ValidXContainerName valida o slug público (<nome>.container.ihuull.com).
func ValidXContainerName(name string) bool {
	return xcontainerNameRe.MatchString(name)
}

// XContainer é uma instância Docker do produto XCONTAINERS (Fase 72).
type XContainer struct {
	ID        uint   `gorm:"primaryKey"`
	Name      string `gorm:"uniqueIndex;not null"`
	UserID    uint   `gorm:"index;not null"`
	Image     string `gorm:"not null"`
	Status    string `gorm:"not null;default:stopped"`
	HostPort  int    `gorm:"not null;default:0"`
	Container string // docker container name/id curto
	Network   string `gorm:"not null;default:public"` // public | vpn
	CPULimit  string `gorm:"not null;default:1"`
	MemLimit  string `gorm:"not null;default:512m"`
	Error     string
	CreatedAt time.Time
	UpdatedAt time.Time

	User User `gorm:"foreignKey:UserID"`
}

// XContainerFQDN devolve o hostname público HTTPS.
func XContainerFQDN(name string) string {
	return name + ".container.ihuull.com"
}

// XContainerURL devolve https://<nome>.container.ihuull.com
func XContainerURL(name string) string {
	return "https://" + XContainerFQDN(name)
}

// SeedXcontainersApp garante o app de sistema no catálogo.
func SeedXcontainersApp(db *gorm.DB) error {
	var app App
	err := db.Where("slug = ?", "xcontainers").First(&app).Error
	if err == nil {
		if app.ArchivedAt == nil {
			return nil
		}
		app.ArchivedAt = nil
		return db.Save(&app).Error
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	return db.Create(&App{
		Slug:        "xcontainers",
		Name:        "XCONTAINERS Compute",
		Description: "Instâncias Docker (Ubuntu allowlist) com FQDN <nome>.container.ihuull.com — CLI xa.",
		Visibility:  AppVisibilityRestricted,
		Network:     AppNetworkVPN,
		Kind:        AppKindWeb,
		Source:      AppSourceBuild,
		SourcePath:  "xcontainers",
	}).Error
}
