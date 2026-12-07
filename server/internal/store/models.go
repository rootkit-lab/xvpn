// Package store contém os modelos GORM e a inicialização do banco SQLite.
package store

import "time"

// Role é o papel de um User no painel (Fase 10 — ver PLAN.md §6.7). Controla
// tanto o acesso ao painel administrativo quanto o que a VPN/marketplace
// permitem para aquele usuário.
type Role string

const (
	RoleSuperAdmin Role = "super_admin"
	RoleAdmin      Role = "admin"
	RoleViewer     Role = "viewer"
	RoleMember     Role = "member"
	// RoleBot é o usuário de sistema xbot (Fase 27): sem login no painel,
	// sem peer WireGuard. Não entra em AdminRoles/ViewerUpRoles.
	RoleBot Role = "xbot"
)

// roleRank ordena papéis para checagens de "quem pode gerenciar quem"
// (ex.: um admin não deve conseguir editar/apagar um super_admin). Não
// representa uma escala de "confiança" absoluta, só a relação de gestão
// dentro do painel.
var roleRank = map[Role]int{
	RoleSuperAdmin: 3,
	RoleAdmin:      2,
	RoleViewer:     1,
	RoleMember:     0,
}

// Valid reporta se r é um dos quatro papéis reconhecidos.
func (r Role) Valid() bool {
	_, ok := roleRank[r]
	return ok
}

// Rank retorna a posição de r na hierarquia de gestão (maior = mais
// privilegiado). Papéis desconhecidos rankeiam abaixo de tudo (-1), nunca
// acima — never o contrário, para nunca conceder gestão por engano.
func (r Role) Rank() int {
	if rank, ok := roleRank[r]; ok {
		return rank
	}
	return -1
}

// CanManage reporta se um ator com o papel r pode gerenciar (editar papel,
// resetar senha, excluir) um alvo com o papel target — ver PLAN.md §6.7.
// Um papel só gerencia papéis no mesmo nível ou abaixo; nunca acima.
func (r Role) CanManage(target Role) bool {
	return target.Rank() <= r.Rank()
}

// AdminRoles são os papéis com acesso de escrita ao painel administrativo
// (users/devices/waitlist/marketplace) — ver tabela em PLAN.md §6.7.
var AdminRoles = []Role{RoleSuperAdmin, RoleAdmin}

// SuperAdminRoles restringe operações de destruição / backup completo (#19).
var SuperAdminRoles = []Role{RoleSuperAdmin}

// ViewerUpRoles são os papéis com acesso de leitura ao painel administrativo
// (inclui os de escrita, que também podem ler).
var ViewerUpRoles = []Role{RoleSuperAdmin, RoleAdmin, RoleViewer}

// User é uma conta do painel web. Não confundir com "peer"/"device": um
// usuário pode ter múltiplos dispositivos, mas na Fase 2 o fluxo de convite
// já suporta N dispositivos por usuário. Role (Fase 10) define o que essa
// conta pode fazer no painel — ver PLAN.md §6.7. SFTPEnabled/SambaEnabled
// (Fase 13) controlam acesso a arquivos na VPS via SFTP/Samba — ver
// PLAN.md §6.9.
type User struct {
	ID           uint   `gorm:"primaryKey"`
	Username     string `gorm:"uniqueIndex;not null"`
	PasswordHash string `gorm:"not null"`
	// Role nunca fica vazio em produção: AutoMigrate cria a coluna com
	// default "member" (mais restritivo) e Open() faz backfill explícito
	// logo em seguida para as linhas pré-existentes — ver store.go.
	Role Role `gorm:"not null;default:member"`
	// Products (Fase 33 — PLAN.md §6.13) restringe um admin a seções do
	// /admin. Lista vazia/nil = sem restrição (compatível com a matriz
	// RBAC da Fase 10). super_admin ignora o campo. viewer/member não
	// usam. Persistido como JSON no SQLite e no documento Mongo.
	Products  []Product `gorm:"serializer:json"`
	CreatedAt time.Time
	UpdatedAt time.Time

	// SFTPEnabled/SambaEnabled (Fase 13 — PLAN.md §6.9): toggles de acesso
	// a arquivos na VPS. Default false (AutoMigrate preenche linhas
	// existentes com false) — seguro por padrão, o admin liga explícito
	// quem deve ter acesso. A conta Unix subjacente é criada on-demand
	// quando o primeiro toggle é ligado (ver internal/userprovision), e
	// removida quando ambos voltam a false (ver handler de disable).
	SFTPEnabled  bool `gorm:"not null;default:false"`
	SambaEnabled bool `gorm:"not null;default:false"`
	// SSHPublicKey é a chave pública SSH que o admin cola à mão no painel
	// (chave pública, nunca privada — mesmo modelo do WireGuard). A partir
	// da Fase 14 ela deixou de ser a única fonte do authorized_keys e
	// passou a ser o *escape hatch*: o arquivo efetivo é a união dela com
	// as chaves auto-registradas pelos dispositivos (Device.SSHPublicKey),
	// para cobrir celular ou máquina sem o cliente XVPN instalado. Ver
	// renderAuthorizedKeys em internal/api e PLAN.md §6.9.
	SSHPublicKey string `gorm:"type:text;default:''"`
	// DiskQuotaMB (Fase 15): limite hard de disco em /home/<user>/files
	// via setquota (usrquota). 0 = sem limite. Só faz sentido com
	// SFTP/Samba ligados; o painel aplica via xvpn-user-provision set-quota.
	DiskQuotaMB uint64 `gorm:"not null;default:0"`

	Devices      []Device      `gorm:"foreignKey:UserID"`
	InviteTokens []InviteToken `gorm:"foreignKey:UserID"`
}

// InviteToken é um código de curta duração gerado pelo painel para permitir
// que um dispositivo se registre (enrollment) sem precisar da senha do
// admin. Uso único: UsedAt é preenchido assim que consumido.
type InviteToken struct {
	ID        uint   `gorm:"primaryKey"`
	UserID    uint   `gorm:"not null;index"`
	Token     string `gorm:"uniqueIndex;not null"`
	ExpiresAt time.Time
	UsedAt    *time.Time
	CreatedAt time.Time

	User User `gorm:"foreignKey:UserID"`
}

// Device é um peer WireGuard registrado (o que `wg show` chama de "peer").
// A chave privada correspondente NUNCA é conhecida pelo servidor — só a
// pública, recebida no enrollment (ver AGENTS.md, invariante de segurança).
type Device struct {
	ID        uint   `gorm:"primaryKey"`
	UserID    uint   `gorm:"not null;index"`
	Name      string `gorm:"not null"`
	PublicKey string `gorm:"uniqueIndex;not null"`
	// NetworkID é a rede overlay home (users para device, infra para mesh).
	// default:0 (sem NOT NULL) para SQLite aceitar ADD COLUMN em tabela
	// já populada; SeedOverlayNetworks/RehomeDevices preenche na subida.
	NetworkID uint `gorm:"index;default:0"`
	// AllowedIP é o /32 na NetworkID, ex.: "10.66.80.5/32".
	AllowedIP string `gorm:"uniqueIndex;not null"`
	// PreviousAllowedIP is the /32 before RehomeDevices moved the peer.
	// WireGuard must keep accepting it until the client refreshes config —
	// otherwise handshake works and all tunneled traffic (including
	// internet exit) is dropped as a source-IP mismatch.
	PreviousAllowedIP string `gorm:"not null;default:''"`
	CreatedAt         time.Time

	// SSHPublicKey é a chave pública SSH que este dispositivo registrou
	// sozinho ao conectar (Fase 14 — PLAN.md §6.9). Por dispositivo, e não
	// por usuário, para que revogar um dispositivo revogue exatamente a
	// chave dele e mais nada. A privada correspondente nunca sai da
	// máquina do usuário (invariante 1 do AGENTS.md), igual à do
	// WireGuard. Vazia = este dispositivo nunca registrou chave.
	SSHPublicKey    string `gorm:"type:text;default:''"`
	SSHKeyUpdatedAt *time.Time

	User User `gorm:"foreignKey:UserID"`
}

// ForgeSSHKey é uma chave de autenticação SSH para git@xgit.corp
// (Fase 7 — TASKS.md). Distinta das chaves SFTP (Device / User manual):
// vive no authorized_keys do usuário git do forge. DeviceID preenchido
// quando a chave veio do auto-registro do xvpn-client.
type ForgeSSHKey struct {
	ID          uint   `gorm:"primaryKey"`
	UserID      uint   `gorm:"not null;index"`
	Title       string `gorm:"not null"`
	PublicKey   string `gorm:"type:text;not null"`
	Fingerprint string `gorm:"not null;index"`
	DeviceID    *uint  `gorm:"index"`
	LastUsedAt  *time.Time
	CreatedAt   time.Time

	User User `gorm:"foreignKey:UserID"`
}

// AuditLog registra ações administrativas relevantes (quem fez o quê,
// quando). Nunca deve conter segredos — ver go-backend.mdc.
type AuditLog struct {
	ID        uint   `gorm:"primaryKey"`
	Actor     string `gorm:"not null"`
	Action    string `gorm:"not null"`
	Detail    string
	ClientID  *uint  `gorm:"index"`         // tenant (PLAN §6.0 / Fase 77)
	AuthKind  string `gorm:"size:16;index"` // jwe | apikey | ""
	ActorID   string `gorm:"size:64;index"` // user id decimal or sa-/key- public id
	CreatedAt time.Time
}

// Platform identifica o sistema operacional de destino de um AppAsset do
// marketplace (Fase 11 — ver PLAN.md §6.8). Linux/Windows/Android como
// plataformas de asset, não como lojas oficiais integradas.
type Platform string

const (
	PlatformLinux   Platform = "linux"
	PlatformWindows Platform = "windows"
	PlatformAndroid Platform = "android"
)

// Valid reporta se p é uma das três plataformas suportadas pelo
// marketplace.
func (p Platform) Valid() bool {
	switch p {
	case PlatformLinux, PlatformWindows, PlatformAndroid:
		return true
	default:
		return false
	}
}

// AppVisibility controla quem enxerga um App no catálogo do marketplace —
// ver PLAN.md §6.8 ("ACL: app global vs. lista de user IDs").
type AppVisibility string

const (
	// AppVisibilityGlobal libera o app para qualquer usuário autenticado
	// com papel member ou acima (ou seja, todos — member é o piso).
	AppVisibilityGlobal AppVisibility = "global"
	// AppVisibilityRestricted só libera o app para usuários com uma
	// linha correspondente em AppAccess. admin/super_admin sempre
	// enxergam e baixam mesmo sem AppAccess (ver PLAN.md §6.7, coluna
	// Marketplace: "Admin + download").
	AppVisibilityRestricted AppVisibility = "restricted"
)

// Valid reporta se v é um dos dois modos de visibilidade reconhecidos.
func (v AppVisibility) Valid() bool {
	return v == AppVisibilityGlobal || v == AppVisibilityRestricted
}

// AppNetwork controla ONDE um App aparece no catálogo — distinto de
// AppVisibility (quem, ACL). Ver PLAN.md §6.13: network:vpn só lista e
// baixa de dentro do túnel ou de *.corp; network:public aparece na loja
// pública (marketplace.ihuull.com) com JWE.
type AppNetwork string

const (
	AppNetworkPublic AppNetwork = "public"
	AppNetworkVPN    AppNetwork = "vpn"
)

// Valid reporta se n é um dos dois modos de rede reconhecidos.
func (n AppNetwork) Valid() bool {
	return n == AppNetworkPublic || n == AppNetworkVPN
}

// AppKind classifica o artefato no catálogo (Fase 36 — PLAN.md §6.8).
// A loja (member) só lista desktop/web; os demais kinds ficam no xadmin.
type AppKind string

const (
	AppKindDesktop   AppKind = "desktop"
	AppKindWeb       AppKind = "web"
	AppKindService   AppKind = "service"
	AppKindLibrary   AppKind = "library"
	AppKindInfra     AppKind = "infra"
	AppKindDocs      AppKind = "docs"
	AppKindContainer AppKind = "container"
)

func (k AppKind) Valid() bool {
	switch k {
	case AppKindDesktop, AppKindWeb, AppKindService, AppKindLibrary, AppKindInfra, AppKindDocs, AppKindContainer:
		return true
	default:
		return false
	}
}

// IsStoreKind reporta se o kind entra na vitrine (Play Store / member).
func (k AppKind) IsStoreKind() bool {
	kk := k
	if kk == "" {
		kk = AppKindDesktop
	}
	return kk == AppKindDesktop || kk == AppKindWeb
}

const (
	ChannelStable = "stable"
	ChannelBeta   = "beta"
)

// ValidChannel reporta se c é um canal de distribuição reconhecido — ver
// PLAN.md §6.8.
func ValidChannel(c string) bool {
	return c == ChannelStable || c == ChannelBeta
}

// Origem de um App no catálogo (Fase 16 — PLAN.md §6.10): "build" é
// compilado neste monorepo; "external" é binário de terceiro referenciado
// por URL+SHA-256 no manifesto.
const (
	AppSourceBuild    = "build"
	AppSourceExternal = "external"
)

// App é um programa distribuído pelo catálogo interno do marketplace
// (Fases 11/16 — ver PLAN.md §6.8 e §6.10). A partir da Fase 16 o catálogo
// é um espelho de `apps/*/marketplace.yaml` publicado pelo CI: o próprio
// cliente XVPN pode ter entrada aqui (canal de atualização). A página
// `/download` continua sendo o caminho de primeira instalação — quem
// chega ali ainda não tem VPN nem, possivelmente, login.
type App struct {
	ID uint `gorm:"primaryKey"`
	// Slug é a chave estável de identidade (nome da pasta em apps/). Unique;
	// renomear a pasta arquiva um app e cria outro no próximo sync.
	Slug        string `gorm:"uniqueIndex;not null;default:''"`
	Name        string `gorm:"not null"`
	Description string
	IconURL     string
	// Source / SourcePath vêm do manifesto (build|external e
	// apps/<slug>).
	Source     string `gorm:"not null;default:''"`
	SourcePath string `gorm:"not null;default:''"`
	// Visibility nunca fica vazio: AutoMigrate cria a coluna com default
	// "global" (mais permissivo dentro do que já é uma rede privada
	// autenticada) — admin ajusta para "restricted" explicitamente via
	// manifesto; a ACL nominal (AppAccess) continua no painel.
	Visibility AppVisibility `gorm:"not null;default:global"`
	// Network é onde o app pode ser listado/baixado (public|vpn). Default
	// public: o cliente da VPN precisa aparecer na loja aberta; apps de
	// intranet (xchat) declaram vpn no manifesto. Vazio (linhas antigas)
	// é tratado como public no sync e na listagem.
	Network AppNetwork `gorm:"not null;default:public"`
	// Kind (desktop|web|service|…). Vazio nas linhas antigas = desktop.
	Kind AppKind `gorm:"not null;default:desktop"`
	// ArchivedAt marca apps cujo slug sumiu do diretório no último sync —
	// nunca hard-delete pelo CI (PLAN.md §6.10.3). Nil = ativo.
	ArchivedAt *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time

	Versions []AppVersion `gorm:"foreignKey:AppID"`
	Access   []AppAccess  `gorm:"foreignKey:AppID"`
}

// AppVersion é uma versão publicada de um App — pode ter múltiplos
// AppAsset (um por plataforma/arquitetura). Ver PLAN.md §6.8.
type AppVersion struct {
	ID        uint   `gorm:"primaryKey"`
	AppID     uint   `gorm:"not null;index"`
	Version   string `gorm:"not null"`
	Channel   string `gorm:"not null;default:stable"`
	Changelog string
	CreatedAt time.Time

	App    App        `gorm:"foreignKey:AppID"`
	Assets []AppAsset `gorm:"foreignKey:AppVersionID"`
}

// AppAsset é um arquivo binário concreto (um .deb, um .exe, um .apk...)
// associado a uma AppVersion. O conteúdo real fica em disco, endereçado por
// conteúdo (ver internal/marketplace/storage.go) — StoragePath é sempre
// derivado pelo próprio servidor a partir do SHA-256 calculado no upload,
// nunca um caminho vindo do cliente (evita path traversal).
type AppAsset struct {
	ID           uint     `gorm:"primaryKey"`
	AppVersionID uint     `gorm:"not null;index"`
	Platform     Platform `gorm:"not null"`
	// Arch (ex.: "amd64", "arm64") é texto livre — o conjunto de
	// arquiteturas relevantes varia bastante entre Linux/Windows/Android
	// e não vale a pena travar num enum agora.
	Arch string `gorm:"not null;default:amd64"`
	// Filename é o nome original do arquivo enviado, devolvido no
	// download via Content-Disposition — nunca usado para montar o
	// caminho físico em disco.
	Filename      string `gorm:"not null"`
	SHA256        string `gorm:"not null;index"`
	SizeBytes     int64  `gorm:"not null"`
	StoragePath   string `gorm:"not null"`
	DownloadCount int64  `gorm:"not null;default:0"`
	CreatedAt     time.Time

	AppVersion AppVersion `gorm:"foreignKey:AppVersionID"`
}

// AppAccess concede acesso explícito a um App com Visibility ==
// "restricted" para um User específico — lista de IDs simples, suficiente
// para 1-15 usuários sem inventar um sistema de grupos (ver PLAN.md §6.8).
type AppAccess struct {
	ID     uint `gorm:"primaryKey"`
	AppID  uint `gorm:"not null;uniqueIndex:idx_app_access_app_user"`
	UserID uint `gorm:"not null;uniqueIndex:idx_app_access_app_user"`

	App  App  `gorm:"foreignKey:AppID"`
	User User `gorm:"foreignKey:UserID"`
}

// WaitlistEntry é um cadastro de interesse feito na landing pública ("/",
// sem autenticação) — ver PLAN.md pela decisão de design. O status
// ("approved"/"rejected") só sinaliza triagem; o provisionamento de acesso
// real (criar o User + InviteToken) é um passo explícito à parte — via
// handleProvisionWaitlist (orquestra os dois numa chamada) ou manualmente
// pela tela Usuários. Não existe um segundo caminho de credencial: os dois
// fluxos acabam criando exatamente um User + InviteToken.
type WaitlistEntry struct {
	ID      uint   `gorm:"primaryKey"`
	Name    string `gorm:"not null"`
	Email   string `gorm:"index;not null"`
	Message string
	// Status: "pending" (padrão) | "approved" | "rejected".
	Status     string `gorm:"not null;default:pending"`
	CreatedAt  time.Time
	ReviewedAt *time.Time
}

// SocialProfile é a identidade pública do membro na organização (Fase 19.3).
// Nunca inclui IP WireGuard, chaves, cota ou papel de admin.
type SocialProfile struct {
	ID          uint   `gorm:"primaryKey"`
	UserID      uint   `gorm:"uniqueIndex;not null"`
	DisplayName string `gorm:"not null"`
	Bio         string `gorm:"type:text;default:''"`
	AvatarURL   string `gorm:"default:''"`
	BannerURL   string `gorm:"default:''"`
	Theme       string `gorm:"default:''"`
	CreatedAt   time.Time
	UpdatedAt   time.Time

	User User `gorm:"foreignKey:UserID"`
}

// Follow é unidirecional (seguir ≠ amizade).
type Follow struct {
	ID          uint `gorm:"primaryKey"`
	FollowerID  uint `gorm:"uniqueIndex:idx_follow_pair;not null"`
	FollowingID uint `gorm:"uniqueIndex:idx_follow_pair;not null"`
	CreatedAt   time.Time
}

type SocialGroup struct {
	ID          uint   `gorm:"primaryKey"`
	Name        string `gorm:"not null"`
	Description string `gorm:"type:text;default:''"`
	OwnerUserID uint   `gorm:"not null;index"`
	CreatedAt   time.Time

	Owner User `gorm:"foreignKey:OwnerUserID"`
}

type SocialGroupMember struct {
	ID        uint `gorm:"primaryKey"`
	GroupID   uint `gorm:"uniqueIndex:idx_group_member;not null"`
	UserID    uint `gorm:"uniqueIndex:idx_group_member;not null"`
	CreatedAt time.Time
}

const (
	ThreadKindDM         = "dm"
	ThreadKindMR         = "mr"
	ThreadKindIssue      = "issue"
	ThreadKindDiscussion = "discussion"
)

// DirectThread é uma conversa 1:1 (Kind=dm), thread de MR (Kind=mr), issue (Kind=issue) ou discussion (Kind=discussion).
// findOrCreateDM só casa Kind=dm — senão um MR/issue com 2 membros vira a DM deles.
type DirectThread struct {
	ID        uint   `gorm:"primaryKey"`
	Kind      string `gorm:"not null;default:dm;index"`
	Title     string
	CreatedAt time.Time
}

type DirectThreadMember struct {
	ID        uint `gorm:"primaryKey"`
	ThreadID  uint `gorm:"uniqueIndex:idx_thread_member;not null"`
	UserID    uint `gorm:"uniqueIndex:idx_thread_member;not null"`
	CreatedAt time.Time
}

// Message.ThreadKind: "dm" | "group". ThreadID aponta para DirectThread ou SocialGroup.
// Kind: "text" | "image" | "file" | "audio".
type Message struct {
	ID           uint   `gorm:"primaryKey"`
	ThreadKind   string `gorm:"not null;index"`
	ThreadID     uint   `gorm:"not null;index"`
	AuthorID     uint   `gorm:"not null;index"`
	Kind         string `gorm:"not null;default:text"`
	Body         string `gorm:"type:text;not null;default:''"`
	AgentLabel   string `gorm:"default:''"` // ex.: "Cursor (composer-2.5-fast)"
	AttachmentID *uint
	CreatedAt    time.Time
}

// MessageReceipt: entregue/lido por um membro (não o autor).
type MessageReceipt struct {
	ID          uint `gorm:"primaryKey"`
	MessageID   uint `gorm:"uniqueIndex:idx_msg_receipt;not null"`
	UserID      uint `gorm:"uniqueIndex:idx_msg_receipt;not null"`
	DeliveredAt *time.Time
	ReadAt      *time.Time
}

// SocialAttachment é um blob de mídia do chat/stories (Fase 21).
// StoragePath é relativo a XVPN_SOCIAL_MEDIA_DIR — nunca um path do cliente.
type SocialAttachment struct {
	ID          uint   `gorm:"primaryKey"`
	UploaderID  uint   `gorm:"not null;index"`
	StoragePath string `gorm:"not null"`
	Filename    string `gorm:"not null"`
	Mime        string `gorm:"not null"`
	SizeBytes   int64  `gorm:"not null"`
	SHA256      string `gorm:"not null;index"`
	CreatedAt   time.Time
}

// Story expira em 24h (estilo WhatsApp). Kind: "text" | "image".
type Story struct {
	ID           uint   `gorm:"primaryKey"`
	AuthorID     uint   `gorm:"not null;index"`
	Kind         string `gorm:"not null;default:text"`
	Body         string `gorm:"type:text;not null;default:''"`
	AttachmentID *uint
	ExpiresAt    time.Time `gorm:"index;not null"`
	CreatedAt    time.Time
}

type StoryView struct {
	ID        uint `gorm:"primaryKey"`
	StoryID   uint `gorm:"uniqueIndex:idx_story_view;not null"`
	ViewerID  uint `gorm:"uniqueIndex:idx_story_view;not null"`
	CreatedAt time.Time
}

// SocialPost é um post público do xgroup (timeline estilo Twitter).
// Kind = text (padrão) ou repost (OriginalID aponta para o post original).
// ProjectSlug (Fase 37) liga o post a um projeto do forge — o grupo
// XGROUP do slug é a activity/issue; sem segundo social.
type SocialPost struct {
	ID          uint    `gorm:"primaryKey"`
	AuthorID    uint    `gorm:"not null;index"`
	Body        string  `gorm:"type:text;not null"`
	Kind        string  `gorm:"default:'text'"`
	OriginalID  *uint   `gorm:"index"`
	ProjectSlug *string `gorm:"index"`
	CreatedAt   time.Time
}

// SocialPostStar é a estrela (favorito) de um membro num post.
type SocialPostStar struct {
	ID        uint `gorm:"primaryKey"`
	PostID    uint `gorm:"uniqueIndex:idx_post_star;not null"`
	UserID    uint `gorm:"uniqueIndex:idx_post_star;not null"`
	CreatedAt time.Time
}

// SocialPostComment é um comentário curto num post.
type SocialPostComment struct {
	ID        uint   `gorm:"primaryKey"`
	PostID    uint   `gorm:"index;not null"`
	AuthorID  uint   `gorm:"not null"`
	Body      string `gorm:"type:text;not null"`
	CreatedAt time.Time
}
