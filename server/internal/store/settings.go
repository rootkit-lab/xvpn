package store

// PanelSettings é a linha singleton (ID=1) com valores editáveis pelo
// painel (Fase 15). WireGuard/rede continua só via env — mudar sub-rede
// ou porta em runtime sem restart quebraria peers e o firewall.
//
// Zero nos campos de TTL significa "usar o default do env/config" (ainda
// não editado pelo admin).
type PanelSettings struct {
	ID                    uint `gorm:"primaryKey"`
	InviteTokenTTLMinutes int  `gorm:"not null;default:0"`
	JWTTokenTTLMinutes    int  `gorm:"not null;default:0"`
}

// ForgeSettings é a linha singleton (ID=1) do XGIT (Fase 43 — UI GitLab).
type ForgeSettings struct {
	ID                  uint          `gorm:"primaryKey"`
	DefaultVisibility   AppVisibility `gorm:"not null;default:global"`
	DefaultNetwork      AppNetwork    `gorm:"not null;default:vpn"`
	AllowMemberCreate   bool          `gorm:"not null;default:false"`
	AgentsMaxConcurrent int           `gorm:"not null;default:1"` // #20 org/host policy for swarms
}

// CodespaceSettings é a linha singleton (ID=1) do assistente XCODESPACES
// (Fase 51.4). A key fica só no VPS — GET nunca devolve plaintext.
//
// ServiceTokenHash legado: preferir XContainerSettings.ServiceTokenHash.
// Mantido para migração one-shot no load do settings de containers.
type CodespaceSettings struct {
	ID               uint   `gorm:"primaryKey"`
	Provider         string `gorm:"not null;default:'glm'"`
	BaseURL          string `gorm:"not null;default:''"`
	Model            string `gorm:"not null;default:''"`
	APIKey           string `gorm:"type:text" json:"-"`
	ServiceTokenHash string `gorm:"type:text" json:"-"`
}

// XContainerSettings é a linha singleton (ID=1) da política do produto
// XCONTAINERS (quotas/allowlist/service token LLM para apps em
// *.container). Env por instância continua em XContainer.Env.
type XContainerSettings struct {
	ID               uint   `gorm:"primaryKey"`
	ServiceTokenHash string `gorm:"type:text" json:"-"`
}
