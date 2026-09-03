package store

import (
	"strings"
	"time"
)

// ServiceKind é o tipo de instância orquestrada (Fase 43 — PLAN.md §6.18).
type ServiceKind string

const (
	ServiceKindMongo    ServiceKind = "mongo"
	ServiceKindRedis    ServiceKind = "redis"
	ServiceKindPostgres ServiceKind = "postgres"
	ServiceKindRabbit   ServiceKind = "rabbitmq"
	ServiceKindLB       ServiceKind = "lb"
)

func (k ServiceKind) Valid() bool {
	switch k {
	case ServiceKindMongo, ServiceKindRedis, ServiceKindPostgres, ServiceKindRabbit, ServiceKindLB:
		return true
	}
	return false
}

func (k ServiceKind) DefaultPort() uint16 {
	switch k {
	case ServiceKindRedis:
		return 6379
	case ServiceKindRabbit:
		return 5672
	case ServiceKindMongo:
		return 27018
	case ServiceKindPostgres:
		return 5432
	case ServiceKindLB:
		return 9080
	}
	return 0
}

// ServiceBind é a interface em que o processo escuta.
type ServiceBind string

const (
	ServiceBindWG0      ServiceBind = "wg0"
	ServiceBindLoopback ServiceBind = "loopback"
)

func (b ServiceBind) Valid() bool {
	return b == ServiceBindWG0 || b == ServiceBindLoopback
}

// ServiceHost é onde a instância roda.
type ServiceHost string

const (
	ServiceHostLocal ServiceHost = "local"
	ServiceHostMesh  ServiceHost = "mesh"
)

func (h ServiceHost) Valid() bool {
	return h == ServiceHostLocal || h == ServiceHostMesh
}

// ServiceStatus é o ciclo de vida da instância.
type ServiceStatus string

const (
	SvcPending ServiceStatus = "pending"
	SvcReady   ServiceStatus = "ready"
	SvcError   ServiceStatus = "error"
	SvcStopped ServiceStatus = "stopped"
)

func (s ServiceStatus) Valid() bool {
	switch s {
	case SvcPending, SvcReady, SvcError, SvcStopped:
		return true
	}
	return false
}

// ServiceInstance é um banco/fila/LB orquestrado no node local ou num
// peer da malha. Não é o Mongo do control-plane (127.0.0.1:27017).
type ServiceInstance struct {
	ID           uint          `gorm:"primaryKey"`
	Slug         string        `gorm:"uniqueIndex;not null"`
	Kind         ServiceKind   `gorm:"not null;index"`
	ClientID     *uint         `gorm:"index"` // tenancy (#55); nil = pré-migração
	ProjectID    *uint         `gorm:"index"`
	Host         ServiceHost   `gorm:"not null;default:local;index"`
	MeshServerID *uint         `gorm:"index"`
	Bind         ServiceBind   `gorm:"not null;default:wg0"`
	Port         uint16        `gorm:"not null"`
	Status       ServiceStatus `gorm:"not null;default:pending;index"`
	// AuthSecret é a senha do serviço (Redis requirepass, etc.). Fica
	// só no VPS, nunca no GET — o painel mostra uma vez na criação
	// ou rotação, no mesmo padrão do token BitLaunch.
	AuthSecret string   `gorm:"type:text" json:"-"`
	Backends   []string `gorm:"serializer:json"`
	Error      string
	CreatedAt  time.Time
	UpdatedAt  time.Time

	Client     *Client     `gorm:"foreignKey:ClientID"`
	Project    *Project    `gorm:"foreignKey:ProjectID"`
	MeshServer *MeshServer `gorm:"foreignKey:MeshServerID"`
}

// EntitlementForServiceKind maps managed kind → commercial entitlement.
func EntitlementForServiceKind(k ServiceKind) (EntitlementProduct, bool) {
	switch k {
	case ServiceKindMongo:
		return EntitlementXMongoDB, true
	case ServiceKindRedis:
		return EntitlementXRedis, true
	case ServiceKindPostgres:
		return EntitlementXPostgres, true
	case ServiceKindRabbit:
		return EntitlementXMQ, true
	case ServiceKindLB:
		return EntitlementXLB, true
	default:
		return "", false
	}
}

// ServiceHostname é o A da intranet: svc-<slug>.corp.ihuull.com.
func ServiceHostname(slug string) string {
	return "svc-" + slug + ".corp.ihuull.com"
}

// ValidServiceSlug reusa a chave do forge (2–20, [a-z0-9-]).
func ValidServiceSlug(s string) bool {
	return ValidProjectSlug(s)
}

// MongoDBRole é um role nativo Mongo (Atlas-like Database Access).
type MongoDBRole string

const (
	MongoRoleRead      MongoDBRole = "read"
	MongoRoleReadWrite MongoDBRole = "readWrite"
	MongoRoleDBAdmin   MongoDBRole = "dbAdmin"
)

func (r MongoDBRole) Valid() bool {
	switch r {
	case MongoRoleRead, MongoRoleReadWrite, MongoRoleDBAdmin:
		return true
	}
	return false
}

// ServiceMongoRoleGrant é role+db atribuído a um database user.
type ServiceMongoRoleGrant struct {
	Role MongoDBRole `json:"role"`
	DB   string      `json:"db"`
}

// ServiceMongoDatabase regista um DB criado/gerido na UI (Fase 43.x).
// A senha nunca fica aqui — só o nome.
type ServiceMongoDatabase struct {
	ID        uint   `gorm:"primaryKey"`
	ServiceID uint   `gorm:"uniqueIndex:idx_svc_mongo_db;not null;index"`
	Name      string `gorm:"uniqueIndex:idx_svc_mongo_db;not null"`
	CreatedAt time.Time
	UpdatedAt time.Time

	Service *ServiceInstance `gorm:"foreignKey:ServiceID"`
}

// ServiceMongoUser é um database user Mongo (metadado no CP; senha só once).
type ServiceMongoUser struct {
	ID        uint                    `gorm:"primaryKey"`
	ServiceID uint                    `gorm:"uniqueIndex:idx_svc_mongo_user;not null;index"`
	Username  string                  `gorm:"uniqueIndex:idx_svc_mongo_user;not null"`
	Roles     []ServiceMongoRoleGrant `gorm:"serializer:json"`
	CreatedAt time.Time
	UpdatedAt time.Time

	Service *ServiceInstance `gorm:"foreignKey:ServiceID"`
}

// ValidMongoDBName: 1–63, [a-zA-Z0-9_-], sem system.*.
func ValidMongoDBName(s string) bool {
	if len(s) < 1 || len(s) > 63 {
		return false
	}
	if strings.HasPrefix(strings.ToLower(s), "system.") {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			continue
		}
		return false
	}
	return true
}

// ValidMongoUsername: 2–64, [a-zA-Z0-9_-].
func ValidMongoUsername(s string) bool {
	if len(s) < 2 || len(s) > 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-' {
			continue
		}
		return false
	}
	return true
}
