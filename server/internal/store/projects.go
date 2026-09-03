package store

import (
	"errors"
	"strings"
	"time"
)

// ProjectRole é o papel de um membro no forge (PLAN.md §6.15).
type ProjectRole string

const (
	ProjectRoleGuest      ProjectRole = "guest"
	ProjectRoleReporter   ProjectRole = "reporter"
	ProjectRoleDeveloper  ProjectRole = "developer"
	ProjectRoleMaintainer ProjectRole = "maintainer"
	ProjectRoleOwner      ProjectRole = "owner"
)

var projectRoleRank = map[ProjectRole]int{
	ProjectRoleGuest:      0,
	ProjectRoleReporter:   1,
	ProjectRoleDeveloper:  2,
	ProjectRoleMaintainer: 3,
	ProjectRoleOwner:      4,
}

func (r ProjectRole) Valid() bool {
	_, ok := projectRoleRank[r]
	return ok
}

func (r ProjectRole) Rank() int {
	if n, ok := projectRoleRank[r]; ok {
		return n
	}
	return -1
}

// Project é um slug do forge (Fase 37). Pode espelhar um App do
// marketplace ou existir só como metadado. Issues first-class (Fase 46);
// activity social continua no SocialGroup — sem segundo social.
type Project struct {
	ID             uint   `gorm:"primaryKey"`
	OrganizationID uint   `gorm:"uniqueIndex:idx_org_project_slug;not null;default:0;index"`
	TeamID         *uint  `gorm:"index"`
	Slug           string `gorm:"uniqueIndex:idx_org_project_slug;not null"`
	Name           string `gorm:"not null"`
	Description    string
	AppID          *uint
	SocialGroupID  uint          `gorm:"not null;index"`
	FilesEnabled   bool          `gorm:"not null;default:false"`
	Visibility     AppVisibility `gorm:"not null;default:global"`
	Network        AppNetwork    `gorm:"not null;default:vpn"`
	Runners        []string      `gorm:"serializer:json"`
	// DefaultBranch é a branch canónica do repo (como GitHub default_branch).
	// Vazio = inferir de HEAD / heurística main|master.
	DefaultBranch string `gorm:"not null;default:''"`
	// ActionsForkPRs: se true, workflows podem correr em PRs de autores
	// sem membership developer+ (paridade "fork PR Actions"). Default off.
	ActionsForkPRs bool `gorm:"not null;default:false"`
	// ActPlatforms mapeia runs-on → imagem Docker para o act (-P), mesmo
	// formato que XVPN_ACT_PLATFORMS no runner (ex. ubuntu-latest=registry…/org/slug:ci-tag).
	ActPlatforms []string `gorm:"serializer:json"`
	// ParentID aponta para o Project original quando este é um fork (#85).
	ParentID   *uint `gorm:"index"`
	ArchivedAt *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time

	Organization ForgeOrganization `gorm:"foreignKey:OrganizationID"`
	Team         *OrgTeam          `gorm:"foreignKey:TeamID"`
	App          *App              `gorm:"foreignKey:AppID"`
	Group        SocialGroup       `gorm:"foreignKey:SocialGroupID"`
	Parent       *Project          `gorm:"foreignKey:ParentID"`
}

// FullName é <org>/<slug>. Vazio se a org não foi pré-carregada.
func (p Project) FullName() string {
	org := p.Organization.Slug
	if org == "" || p.Slug == "" {
		return ""
	}
	return org + "/" + p.Slug
}

// ProjectMember liga um User a um Project com um papel do forge.
type ProjectMember struct {
	ID        uint        `gorm:"primaryKey"`
	ProjectID uint        `gorm:"uniqueIndex:idx_project_member;not null"`
	UserID    uint        `gorm:"uniqueIndex:idx_project_member;not null"`
	Role      ProjectRole `gorm:"not null;default:guest"`
	CreatedAt time.Time

	User User `gorm:"foreignKey:UserID"`
}

// ProjectStar é o star do usuário num repositório (home XGIT).
type ProjectStar struct {
	ID        uint `gorm:"primaryKey"`
	ProjectID uint `gorm:"uniqueIndex:idx_project_star;not null"`
	UserID    uint `gorm:"uniqueIndex:idx_project_star;not null"`
	CreatedAt time.Time
}

// ProjectPin é um repositório fixado no Overview do usuário (#85).
type ProjectPin struct {
	ID        uint `gorm:"primaryKey"`
	ProjectID uint `gorm:"uniqueIndex:idx_project_pin;not null"`
	UserID    uint `gorm:"uniqueIndex:idx_project_pin;not null;index"`
	CreatedAt time.Time
}

// MaxPinnedRepos is the Overview pin quota (GitHub-like).
const MaxPinnedRepos = 6

// ProtectedBranch impede push direto (Fase 40). Merge via MR é Fase 41.
// RequiredApprovals / RequiredStatusChecks = Rulesets MVP (Settings → Branches).
type ProtectedBranch struct {
	ID                   uint        `gorm:"primaryKey"`
	ProjectID            uint        `gorm:"uniqueIndex:idx_project_protected;not null"`
	Pattern              string      `gorm:"uniqueIndex:idx_project_protected;not null"`
	MinPushRole          ProjectRole `gorm:"not null;default:maintainer"`
	RequiredApprovals    int         `gorm:"not null;default:0"`
	RequiredStatusChecks []string    `gorm:"serializer:json"`
	CreatedAt            time.Time
}

// DefaultProtectedBranches são as regras criadas com o projeto quando
// ainda não há proteção. Preferir ensureDefaultProtected(projectID, defaultBranch).
var DefaultProtectedBranches = []ProtectedBranch{
	{Pattern: "main", MinPushRole: ProjectRoleMaintainer},
	{Pattern: "master", MinPushRole: ProjectRoleMaintainer},
}

// ProtectedPatternsForDefault devolve a lista inicial: a default branch
// (se válida) mais main/master para repos em transição.
func ProtectedPatternsForDefault(defaultBranch string) []ProtectedBranch {
	def := strings.TrimSpace(defaultBranch)
	if def == "" {
		def = "main"
	}
	seen := map[string]struct{}{def: {}}
	out := []ProtectedBranch{{Pattern: def, MinPushRole: ProjectRoleMaintainer}}
	for _, p := range []string{"main", "master"} {
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, ProtectedBranch{Pattern: p, MinPushRole: ProjectRoleMaintainer})
	}
	return out
}

// MergeRequestStatus é o ciclo de vida do MR (Fase 41).
type MergeRequestStatus string

const (
	MROpen   MergeRequestStatus = "open"
	MRMerged MergeRequestStatus = "merged"
	MRClosed MergeRequestStatus = "closed"
)

func (s MergeRequestStatus) Valid() bool {
	return s == MROpen || s == MRMerged || s == MRClosed
}

// MergeRequest é o caminho de merge em branch protegida (PLAN.md §6.15).
// ThreadID é um DirectThread Kind=mr; SocialPostID é a issue no XGROUP.
// API interna mantém merge-requests; UI e CLI usam Pull request (PR).
type MergeRequest struct {
	ID           uint               `gorm:"primaryKey"`
	ProjectID    uint               `gorm:"uniqueIndex:idx_project_mr;not null"`
	Number       uint               `gorm:"uniqueIndex:idx_project_mr;not null"`
	Title        string             `gorm:"not null"`
	Description  string             `gorm:"type:text"`
	SourceBranch string             `gorm:"not null"`
	TargetBranch string             `gorm:"not null"`
	AuthorID     uint               `gorm:"not null;index"`
	Status       MergeRequestStatus `gorm:"not null;default:open;index"`
	Labels       []string           `gorm:"serializer:json"`
	AssigneeIDs  FlexUintIDs        `gorm:"serializer:json"`
	ReviewerIDs  FlexUintIDs        `gorm:"serializer:json"`
	MilestoneID  *uint              `gorm:"index"`
	ThreadID     uint               `gorm:"not null;index"`
	SocialPostID *uint
	MergedAt     *time.Time
	MergedByID   *uint
	Draft        bool        `gorm:"not null;default:false;index"`
	WatcherIDs   FlexUintIDs `gorm:"serializer:json"`
	CreatedAt    time.Time
	UpdatedAt    time.Time

	Author User `gorm:"foreignKey:AuthorID"`
}

// IssueStatus é o ciclo de uma issue (Fase 46).
type IssueStatus string

const (
	IssueOpen   IssueStatus = "open"
	IssueClosed IssueStatus = "closed"
)

func (s IssueStatus) Valid() bool {
	return s == IssueOpen || s == IssueClosed
}

// Issue é o tracker do XGIT. ThreadID é DirectThread Kind=issue;
// SocialPostID anuncia no XGROUP (não é o tracker).
type Issue struct {
	ID                uint        `gorm:"primaryKey"`
	ProjectID         uint        `gorm:"uniqueIndex:idx_project_issue;not null"`
	Number            uint        `gorm:"uniqueIndex:idx_project_issue;not null"`
	Title             string      `gorm:"not null"`
	Body              string      `gorm:"type:text"`
	Status            IssueStatus `gorm:"not null;default:open;index"`
	Labels            []string    `gorm:"serializer:json"`
	AssigneeIDs       FlexUintIDs `gorm:"serializer:json"`
	MilestoneID       *uint       `gorm:"index"`
	AuthorID          uint        `gorm:"not null;index"`
	ThreadID          uint        `gorm:"not null;index"`
	SocialPostID      *uint
	Restricted        bool  `gorm:"not null;default:false;index"`
	ParentIssueNumber *uint `gorm:"index"`
	ClosedAt          *time.Time
	ClosedByID        *uint
	CreatedAt         time.Time
	UpdatedAt         time.Time

	Author User `gorm:"foreignKey:AuthorID"`
}

// DiscussionStatus é open/closed (fórum XGIT, estilo GitHub Discussions).
type DiscussionStatus string

const (
	DiscussionOpen   DiscussionStatus = "open"
	DiscussionClosed DiscussionStatus = "closed"
)

func (s DiscussionStatus) Valid() bool {
	return s == DiscussionOpen || s == DiscussionClosed
}

// DiscussionCategory slugs válidos por repo (categorias estilo GitHub Discussions).
const (
	DiscussionCategoryGeneral     = "general"
	DiscussionCategoryIdeas       = "ideas"
	DiscussionCategoryQAndA       = "q-and-a"
	DiscussionCategoryShowAndTell = "show-and-tell"
	DiscussionCategoryPoll        = "poll"
)

func ValidDiscussionCategory(c string) bool {
	switch c {
	case DiscussionCategoryGeneral, DiscussionCategoryIdeas, DiscussionCategoryQAndA,
		DiscussionCategoryShowAndTell, DiscussionCategoryPoll:
		return true
	default:
		return false
	}
}

func NormalizeDiscussionCategory(c string) string {
	c = strings.ToLower(strings.TrimSpace(c))
	if c == "" {
		return DiscussionCategoryGeneral
	}
	if ValidDiscussionCategory(c) {
		return c
	}
	return ""
}

// Discussion é o fórum do XGIT (separado de Issue e MR).
// ThreadID → DirectThread Kind=discussion; comentários = Message na thread.
type Discussion struct {
	ID                 uint             `gorm:"primaryKey"`
	ProjectID          uint             `gorm:"uniqueIndex:idx_project_discussion;not null"`
	Number             uint             `gorm:"uniqueIndex:idx_project_discussion;not null"`
	Title              string           `gorm:"not null"`
	Body               string           `gorm:"type:text"`
	Category           string           `gorm:"not null;default:general;index"`
	Status             DiscussionStatus `gorm:"not null;default:open;index"`
	AuthorID           uint             `gorm:"not null;index"`
	ThreadID           uint             `gorm:"not null;index"`
	SocialPostID       *uint
	RelatedIssueNumber *uint `gorm:"index"`
	AnswerMessageID    *uint `gorm:"index"`
	Pinned             bool  `gorm:"not null;default:false;index"`
	Locked             bool  `gorm:"not null;default:false"`
	ClosedAt           *time.Time
	ClosedByID         *uint
	CreatedAt          time.Time
	UpdatedAt          time.Time

	Author User `gorm:"foreignKey:AuthorID"`
}

// DiscussionVote is one upvote per user per discussion.
type DiscussionVote struct {
	ID               uint `gorm:"primaryKey"`
	ProjectID        uint `gorm:"uniqueIndex:idx_disc_vote;not null"`
	DiscussionNumber uint `gorm:"uniqueIndex:idx_disc_vote;not null"`
	UserID           uint `gorm:"uniqueIndex:idx_disc_vote;not null"`
	CreatedAt        time.Time
}

// DiscussionCommentVote is one upvote per user per comment message.
type DiscussionCommentVote struct {
	ID               uint `gorm:"primaryKey"`
	ProjectID        uint `gorm:"not null;index:idx_disc_cmt_vote_msg"`
	DiscussionNumber uint `gorm:"not null;index:idx_disc_cmt_vote_msg"`
	MessageID        uint `gorm:"uniqueIndex:idx_disc_cmt_vote;not null"`
	UserID           uint `gorm:"uniqueIndex:idx_disc_cmt_vote;not null"`
	CreatedAt        time.Time
}

// DiscussionPollOption is one choice on a poll-category discussion.
type DiscussionPollOption struct {
	ID               uint   `gorm:"primaryKey"`
	ProjectID        uint   `gorm:"not null;index:idx_disc_poll_opt"`
	DiscussionNumber uint   `gorm:"not null;index:idx_disc_poll_opt"`
	Position         uint   `gorm:"not null"`
	Label            string `gorm:"not null"`
	CreatedAt        time.Time
}

// DiscussionPollVote is one vote per user per poll discussion (option chosen).
type DiscussionPollVote struct {
	ID               uint `gorm:"primaryKey"`
	ProjectID        uint `gorm:"uniqueIndex:idx_disc_poll_vote;not null"`
	DiscussionNumber uint `gorm:"uniqueIndex:idx_disc_poll_vote;not null"`
	UserID           uint `gorm:"uniqueIndex:idx_disc_poll_vote;not null"`
	OptionID         uint `gorm:"not null;index"`
	CreatedAt        time.Time
}

// DiscussionAttachment is a forge-native image blob for a discussion.
type DiscussionAttachment struct {
	ID               uint   `gorm:"primaryKey"`
	ProjectID        uint   `gorm:"not null;index:idx_disc_att_proj_num"`
	DiscussionNumber uint   `gorm:"not null;index:idx_disc_att_proj_num"`
	UploaderID       uint   `gorm:"not null;index"`
	StoragePath      string `gorm:"not null"`
	Filename         string `gorm:"not null"`
	Mime             string `gorm:"not null"`
	SizeBytes        int64  `gorm:"not null"`
	SHA256           string `gorm:"not null;index"`
	CreatedAt        time.Time
}

// IssueAttachment is a forge-native image blob for an issue (#80).
// StoragePath is relative to XVPN_ISSUE_ATTACHMENTS_DIR — never a client path.
type IssueAttachment struct {
	ID          uint   `gorm:"primaryKey"`
	ProjectID   uint   `gorm:"not null;index:idx_issue_att_proj_num"`
	IssueNumber uint   `gorm:"not null;index:idx_issue_att_proj_num"`
	UploaderID  uint   `gorm:"not null;index"`
	StoragePath string `gorm:"not null"`
	Filename    string `gorm:"not null"`
	Mime        string `gorm:"not null"`
	SizeBytes   int64  `gorm:"not null"`
	SHA256      string `gorm:"not null;index"`
	CreatedAt   time.Time
}

// MilestoneStatus é o ciclo de um milestone (Fase 46.1).
type MilestoneStatus string

const (
	MilestoneOpen   MilestoneStatus = "open"
	MilestoneClosed MilestoneStatus = "closed"
)

func (s MilestoneStatus) Valid() bool {
	return s == MilestoneOpen || s == MilestoneClosed
}

// Milestone agrupa issues de um repo (não é o Project do forge).
type Milestone struct {
	ID          uint   `gorm:"primaryKey"`
	ProjectID   uint   `gorm:"uniqueIndex:idx_project_milestone;not null"`
	Number      uint   `gorm:"uniqueIndex:idx_project_milestone;not null"`
	Title       string `gorm:"not null"`
	Description string `gorm:"type:text"`
	DueOn       *time.Time
	Status      MilestoneStatus `gorm:"not null;default:open;index"`
	AuthorID    uint            `gorm:"not null;index"`
	ClosedAt    *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time

	Author User `gorm:"foreignKey:AuthorID"`
}

// ProjectRelease é a release anotada de um tag git (metadados no DB; o tag fica no bare).
type ProjectRelease struct {
	ID          uint   `gorm:"primaryKey"`
	ProjectID   uint   `gorm:"uniqueIndex:idx_project_release_tag;not null;index"`
	TagName     string `gorm:"uniqueIndex:idx_project_release_tag;not null;size:255"`
	Name        string `gorm:"not null;default:''"`
	Body        string `gorm:"type:text"`
	Draft       bool   `gorm:"not null;default:false;index"`
	Prerelease  bool   `gorm:"not null;default:false"`
	Target      string `gorm:"not null;default:''"`
	SHA         string `gorm:"not null;default:'';size:64"`
	AuthorID    uint   `gorm:"not null;index"`
	PublishedAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time

	Author User `gorm:"foreignKey:AuthorID"`
}

// ProjectReleaseAsset é um binário anexado a uma ProjectRelease (blobs no
// marketplace.Store; URLs no estilo GitHub Releases apontam para o XGIT).
type ProjectReleaseAsset struct {
	ID          uint   `gorm:"primaryKey"`
	ReleaseID   uint   `gorm:"uniqueIndex:idx_release_asset_name;not null;index"`
	Name        string `gorm:"uniqueIndex:idx_release_asset_name;not null;size:255"` // filename
	ContentType string
	SizeBytes   int64
	SHA256      string `gorm:"size:64"`
	StoragePath string // relative path in marketplace.Store
	CreatedAt   time.Time
}

// WorkProjectStatus é o ciclo de um board (Fase 46.1).
type WorkProjectStatus string

const (
	WorkProjectOpen   WorkProjectStatus = "open"
	WorkProjectClosed WorkProjectStatus = "closed"
)

func (s WorkProjectStatus) Valid() bool {
	return s == WorkProjectOpen || s == WorkProjectClosed
}

// WorkProjectView is a named layout over the same items (#85 multi-view).
type WorkProjectView struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Layout string `json:"layout"` // board | table | list
	Filter string `json:"filter,omitempty"`
}

// WorkProjectWorkflow is a built-in GitHub-style board automation (#113).
type WorkProjectWorkflow struct {
	ID      string   `json:"id"`
	Enabled bool     `json:"enabled"`
	Column  string   `json:"column,omitempty"`
	Filter  string   `json:"filter,omitempty"`
	Kinds   []string `json:"kinds,omitempty"` // issue, pull_request
}

// WorkProject é o Projects do GitHub (board/table). Não confundir com
// Project (o repositório git). ProjectID=0 = project de perfil (user).
type WorkProject struct {
	ID          uint              `gorm:"primaryKey"`
	ProjectID   uint              `gorm:"uniqueIndex:idx_project_work;not null;default:0;index"`
	Number      uint              `gorm:"uniqueIndex:idx_project_work;not null"`
	Title       string            `gorm:"not null"`
	Description string            `gorm:"type:text"`
	Status      WorkProjectStatus `gorm:"not null;default:open;index"`
	Layout      string            `gorm:"not null;default:board"`
	Template    string
	Columns     []string              `gorm:"serializer:json"`
	Views       []WorkProjectView     `gorm:"serializer:json"`
	Workflows   []WorkProjectWorkflow `gorm:"serializer:json"`
	AuthorID    uint                  `gorm:"not null;index"`
	OwnerUserID uint                  `gorm:"not null;index;default:0"`
	ClosedAt    *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time

	Author User `gorm:"foreignKey:AuthorID"`
}

// WorkItem é um cartão no board: issue, PR ou draft.
type WorkItem struct {
	ID            uint `gorm:"primaryKey"`
	WorkProjectID uint `gorm:"index;not null"`
	IssueNumber   *uint
	MRNumber      *uint
	Title         string `gorm:"not null"`
	Column        string `gorm:"not null"`
	Position      int    `gorm:"not null;default:0"`
	AuthorID      uint   `gorm:"not null;index"`
	ArchivedAt    *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// MRReviewState é o veredito de um review (Fase 47).
type MRReviewState string

const (
	MRReviewApprove        MRReviewState = "approve"
	MRReviewRequestChanges MRReviewState = "request_changes"
	MRReviewComment        MRReviewState = "comment"
)

func (s MRReviewState) Valid() bool {
	return s == MRReviewApprove || s == MRReviewRequestChanges || s == MRReviewComment
}

// MergeRequestReview é um review no PR.
// ParentID aponta para o review-pai quando este registo é uma resposta
// (sub-comentário / thread). nil = comentário de topo na Conversation.
// Resolved marca a thread de topo como resolvida (Show/Hide resolved).
type MergeRequestReview struct {
	ID             uint          `gorm:"primaryKey"`
	MergeRequestID uint          `gorm:"index;not null"`
	AuthorID       uint          `gorm:"not null;index"`
	ParentID       *uint         `gorm:"index"`
	State          MRReviewState `gorm:"not null"`
	Body           string        `gorm:"type:text"`
	AgentLabel     string        `gorm:"default:''"` // ex.: "Cursor (composer-2.5)"
	Resolved       bool          `gorm:"not null;default:false;index"`
	ResolvedByID   *uint         `gorm:"index"`
	ResolvedAt     *time.Time
	CreatedAt      time.Time

	Author User `gorm:"foreignKey:AuthorID"`
}

// MergeRequestReviewReaction is one emoji reaction per user per review (allowlist).
type MergeRequestReviewReaction struct {
	ID        uint   `gorm:"primaryKey"`
	ReviewID  uint   `gorm:"uniqueIndex:idx_mr_review_reaction;not null;index"`
	UserID    uint   `gorm:"uniqueIndex:idx_mr_review_reaction;not null"`
	Emoji     string `gorm:"uniqueIndex:idx_mr_review_reaction;size:16;not null"`
	CreatedAt time.Time
}

// CiJobStatus é o ciclo de um job (Fase 42).
type CiJobStatus string

const (
	CiAwaitingApproval CiJobStatus = "awaiting_approval"
	CiPending          CiJobStatus = "pending"
	CiRunning          CiJobStatus = "running"
	CiSuccess          CiJobStatus = "success"
	CiFailed           CiJobStatus = "failed"
	CiCanceled         CiJobStatus = "canceled"
)

func (s CiJobStatus) Valid() bool {
	switch s {
	case CiAwaitingApproval, CiPending, CiRunning, CiSuccess, CiFailed, CiCanceled:
		return true
	}
	return false
}

func (s CiJobStatus) Terminal() bool {
	return s == CiSuccess || s == CiFailed || s == CiCanceled
}

// CiJob é um job da pipeline. A execução é no peer runner, não no
// PID do xvpn-server. Log/artifact ficam no XDRIVER do projeto.
type CiJob struct {
	ID                 uint   `gorm:"primaryKey"`
	ProjectID          uint   `gorm:"uniqueIndex:idx_project_job;not null"`
	Number             uint   `gorm:"uniqueIndex:idx_project_job;not null"`
	Trigger            string `gorm:"not null"`
	Ref                string `gorm:"not null"`
	SHA                string `gorm:"not null"`
	MergeRequestNumber *uint
	Workflow           string `gorm:"not null;default:ci"`
	Environment        string `gorm:"size:64"` // nome ProjectEnvironment; vazio no claim = só secrets de repo
	Actor              string
	InputsJSON         string      `gorm:"type:text"` // workflow_dispatch inputs (JSON object)
	Status             CiJobStatus `gorm:"not null;default:pending;index"`
	ConcurrencyGroup   string      `gorm:"size:256;index"`
	RunnerID           *uint
	LogRel             string
	ArtifactRel        string
	Error              string
	JobsJSON           string `gorm:"type:text"` // persisted GHA job statuses (Fase 71.0)
	StartedAt          *time.Time
	FinishedAt         *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// CiAnnotation é um finding estruturado de um CiJob (paridade GitHub Annotations).
type CiAnnotation struct {
	ID          uint   `gorm:"primaryKey"`
	CiJobID     uint   `gorm:"index;not null"`
	Level       string `gorm:"not null;size:16"` // error|warning|notice
	Message     string `gorm:"type:text;not null"`
	Title       string `gorm:"size:200"`
	Path        string `gorm:"size:500"`
	StartLine   *int
	EndLine     *int
	StartColumn *int
	EndColumn   *int
	JobName     string `gorm:"size:120"`
	StepName    string `gorm:"size:200"`
	Raw         string `gorm:"type:text"`
	CreatedAt   time.Time
}

// ValidProjectSlug aceita [a-z0-9][a-z0-9-]{0,18}[a-z0-9] (2–20), sem
// hífen nas pontas — a mesma chave de App.Slug no catálogo.
func ValidProjectSlug(s string) bool {
	if len(s) < 2 || len(s) > 20 {
		return false
	}
	if s[0] == '-' || s[len(s)-1] == '-' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
			continue
		}
		return false
	}
	return true
}

// ReservedProjectSlug são rotas da home em xgit.corp (não podem ser slug).
func ReservedProjectSlug(s string) bool {
	switch s {
	case "repositories", "packages", "stars", "overview", "settings", "login", "admin",
		"issues", "discussions", "pulls", "edit", "projects", "milestones", "labels",
		"xcorp", "security", "wiki", "agents", "people", "teams", "orgs", "actions":
		return true
	default:
		return false
	}
}

// NormalizeActPlatforms valida entradas label=image (formato XVPN_ACT_PLATFORMS / act -P).
func NormalizeActPlatforms(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(raw))
	seen := map[string]struct{}{}
	for _, item := range raw {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		label, image, ok := strings.Cut(item, "=")
		label = strings.TrimSpace(label)
		image = strings.TrimSpace(image)
		if !ok || label == "" || image == "" {
			return nil, ErrInvalidActPlatform
		}
		if _, dup := seen[label]; dup {
			continue
		}
		seen[label] = struct{}{}
		out = append(out, label+"="+image)
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

var ErrInvalidActPlatform = errors.New("act platform inválida; use label=image")
