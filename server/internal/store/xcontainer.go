package store

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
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

	XContainerDeployStatic = "static"
	XContainerDeployImage  = "image"

	DefaultXContainerImage = "ubuntu:24.04"
	// MaxXContainersPerUser — teto default (member/admin/viewer).
	MaxXContainersPerUser = 3
	// MaxXContainersPerUserSuper — teto para RoleSuperAdmin (ops/frota labs).
	MaxXContainersPerUserSuper = 50
	// MaxXContainersTotal — teto global no host (coerente com pool de portas).
	MaxXContainersTotal     = 64
	MaxXContainerExtraPorts = 2
	MaxXContainerEnvVars    = 32
	MaxXContainerEnvValue   = 4096
)

// XContainerPortMin/Max — publish HTTP só 127.0.0.1 (PLAN.md §5). Não no ufw.
// 96 slots: até 64 primary + headroom para extras (partilham o mesmo pool).
const (
	XContainerPortMin = 20000
	XContainerPortMax = 20095
)

// XContainerTtydPortMin/Max — ttyd no host (loopback); Nginx corp em 10.66.66.1.
const (
	XContainerTtydPortMin = 20100
	XContainerTtydPortMax = 20163
)

// MaxXContainersForRole devolve o teto por utilizador conforme o papel.
func MaxXContainersForRole(role Role) int {
	if role == RoleSuperAdmin {
		return MaxXContainersPerUserSuper
	}
	return MaxXContainersPerUser
}

var (
	xcontainerNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}[a-z0-9]$`)
	xcontainerEnvKey = regexp.MustCompile(`^[A-Z_][A-Z0-9_]{0,63}$`)
	// Allowed container ports for public extras (nome-PORT.container).
	xcontainerExtraPortAllow = map[int]struct{}{
		3000: {}, 3001: {}, 5000: {}, 8000: {}, 8080: {}, 8443: {},
	}
)

// XContainerExtraPort mapeia porta do processo no container → publish no host.
type XContainerExtraPort struct {
	ContainerPort int `json:"container_port"`
	HostPort      int `json:"host_port"`
}

// ValidXContainerName valida o slug público (<nome>.container.ihuull.com).
func ValidXContainerName(name string) bool {
	return xcontainerNameRe.MatchString(name)
}

// ValidXContainerExtraPort is the container-side TCP port allowlist.
func ValidXContainerExtraPort(port int) bool {
	_, ok := xcontainerExtraPortAllow[port]
	return ok
}

// XContainerExtraPortAllowlist devolve a lista ordenada para UI/API.
func XContainerExtraPortAllowlist() []int {
	out := make([]int, 0, len(xcontainerExtraPortAllow))
	for p := range xcontainerExtraPortAllow {
		out = append(out, p)
	}
	sort.Ints(out)
	return out
}

// XContainer é uma instância Docker do produto XCONTAINERS (Fase 72).
type XContainer struct {
	ID         uint                  `gorm:"primaryKey"`
	Name       string                `gorm:"uniqueIndex;not null"`
	UserID     uint                  `gorm:"index;not null"`
	Image      string                `gorm:"not null"`
	Status     string                `gorm:"not null;default:stopped"`
	HostPort   int                   `gorm:"not null;default:0"`
	ExtraPorts []XContainerExtraPort `gorm:"serializer:json"`
	TtydPort   int                   `gorm:"not null;default:0"`
	Container  string                // docker container name/id curto
	Network    string                `gorm:"not null;default:public"` // public | vpn
	CPULimit   string                `gorm:"not null;default:1"`
	MemLimit   string                `gorm:"not null;default:512m"`
	DeployMode string                // "" | static | image
	DeployOrg  string
	DeploySlug string
	DeployRef  string
	Env        map[string]string `gorm:"serializer:json"` // docker -e; secrets só no VPS
	Error      string
	CreatedAt  time.Time
	UpdatedAt  time.Time

	User User `gorm:"foreignKey:UserID"`
}

// NormalizeXContainerEnv valida e copia o mapa de env (nil → nil).
func NormalizeXContainerEnv(in map[string]string) (map[string]string, error) {
	if len(in) == 0 {
		return nil, nil
	}
	if len(in) > MaxXContainerEnvVars {
		return nil, fmt.Errorf("máximo %d variáveis de ambiente", MaxXContainerEnvVars)
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		k = strings.TrimSpace(k)
		if !xcontainerEnvKey.MatchString(k) {
			return nil, fmt.Errorf("env key inválida: %q", k)
		}
		if len(v) > MaxXContainerEnvValue {
			return nil, fmt.Errorf("env %s: valor demasiado longo", k)
		}
		if strings.ContainsRune(v, 0) {
			return nil, fmt.Errorf("env %s: valor inválido", k)
		}
		out[k] = v
	}
	return out, nil
}

// XContainerFQDN devolve o hostname público HTTPS (porta 80 do container).
func XContainerFQDN(name string) string {
	return name + ".container.ihuull.com"
}

// XContainerURL devolve https://<nome>.container.ihuull.com
func XContainerURL(name string) string {
	return "https://" + XContainerFQDN(name)
}

// XContainerExtraFQDN devolve <nome>-<porta>.container.ihuull.com
func XContainerExtraFQDN(name string, containerPort int) string {
	return fmt.Sprintf("%s-%d.container.ihuull.com", name, containerPort)
}

// XContainerExtraURL devolve HTTPS da porta extra.
func XContainerExtraURL(name string, containerPort int) string {
	return "https://" + XContainerExtraFQDN(name, containerPort)
}

// XContainerConsoleFQDN devolve xc-<nome>.corp.ihuull.com (só VPN).
func XContainerConsoleFQDN(name string) string {
	return "xc-" + name + ".corp.ihuull.com"
}

// XContainerConsoleURL devolve https://xc-<nome>.corp.ihuull.com
func XContainerConsoleURL(name string) string {
	return "https://" + XContainerConsoleFQDN(name)
}

// XContainerRegistryImage is the allowlisted registry.corp image for a forge project.
func XContainerRegistryImage(org, slug, ref string) string {
	if ref == "" {
		ref = "latest"
	}
	return fmt.Sprintf("registry.corp.ihuull.com/%s/%s:%s", org, slug, ref)
}

// ParseContainerPortLabel parses trailing -<digits> from a name-port label.
func ParseContainerPortLabel(label string) (base string, port int, ok bool) {
	for i := len(label) - 1; i >= 0; i-- {
		if label[i] == '-' {
			p, err := strconv.Atoi(label[i+1:])
			if err != nil || p < 1 || p > 65535 {
				return "", 0, false
			}
			base = label[:i]
			if !ValidXContainerName(base) {
				return "", 0, false
			}
			return base, p, true
		}
	}
	return "", 0, false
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
