package store

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
)

// EntitlementProduct is a commercial plan entitlement — NOT an operator
// scope (User.Products / Product). Keep vocabularies separate (#48/#49).
type EntitlementProduct string

const (
	EntitlementXVPN            EntitlementProduct = "xvpn"
	EntitlementXGIT            EntitlementProduct = "xgit"
	EntitlementXContainers     EntitlementProduct = "xcontainers"
	EntitlementXEC2            EntitlementProduct = "xec2"
	EntitlementXVDI            EntitlementProduct = "xvdi"
	EntitlementXMongoDB        EntitlementProduct = "xmongodb"
	EntitlementXRedis          EntitlementProduct = "xredis"
	EntitlementXPostgres       EntitlementProduct = "xpostgres"
	EntitlementXMQ             EntitlementProduct = "xmq"
	EntitlementXLB             EntitlementProduct = "xlb"
	EntitlementServiceAccounts EntitlementProduct = "service_accounts"
)

// AllEntitlementProducts is the canonical commercial catalog.
var AllEntitlementProducts = []EntitlementProduct{
	EntitlementXVPN, EntitlementXGIT, EntitlementXContainers, EntitlementXEC2,
	EntitlementXVDI,
	EntitlementXMongoDB, EntitlementXRedis, EntitlementXPostgres,
	EntitlementXMQ, EntitlementXLB,
	EntitlementServiceAccounts,
}

// Valid reports whether p is a known entitlement product id.
func (p EntitlementProduct) Valid() bool {
	switch p {
	case EntitlementXVPN, EntitlementXGIT, EntitlementXContainers, EntitlementXEC2,
		EntitlementXVDI,
		EntitlementXMongoDB, EntitlementXRedis, EntitlementXPostgres,
		EntitlementXMQ, EntitlementXLB,
		EntitlementServiceAccounts:
		return true
	default:
		return false
	}
}

// Entitlement is one product allowance on a Plan (limit = max resources;
// 0 means entitled with no numeric cap beyond "has product").
type Entitlement struct {
	Product EntitlementProduct `json:"product"`
	Limit   int                `json:"limit"`
}

// ClientStatus is the commercial lifecycle of a Client account.
type ClientStatus string

const (
	ClientStatusProspect  ClientStatus = "prospect"
	ClientStatusActive    ClientStatus = "active"
	ClientStatusSuspended ClientStatus = "suspended"
	ClientStatusChurned   ClientStatus = "churned"
)

func (s ClientStatus) Valid() bool {
	switch s {
	case ClientStatusProspect, ClientStatusActive, ClientStatusSuspended, ClientStatusChurned:
		return true
	default:
		return false
	}
}

// ClientMemberRole is the role of a User inside a Client.
type ClientMemberRole string

const (
	ClientMemberOwner   ClientMemberRole = "owner"
	ClientMemberBilling ClientMemberRole = "billing"
	ClientMemberMember  ClientMemberRole = "member"
)

func (r ClientMemberRole) Valid() bool {
	switch r {
	case ClientMemberOwner, ClientMemberBilling, ClientMemberMember:
		return true
	default:
		return false
	}
}

// SubscriptionStatus is the lifecycle of a Client↔Plan link.
type SubscriptionStatus string

const (
	SubscriptionActive   SubscriptionStatus = "active"
	SubscriptionTrialing SubscriptionStatus = "trialing"
	SubscriptionPastDue  SubscriptionStatus = "past_due"
	SubscriptionCanceled SubscriptionStatus = "canceled"
	SubscriptionExpired  SubscriptionStatus = "expired"
)

func (s SubscriptionStatus) Valid() bool {
	switch s {
	case SubscriptionActive, SubscriptionTrialing, SubscriptionPastDue, SubscriptionCanceled, SubscriptionExpired:
		return true
	default:
		return false
	}
}

const (
	// InternalPlanSlug is the seed plan for existing members (#49).
	InternalPlanSlug = "internal"
	// LegacyClientSlug groups pre-tenancy members under one Client.
	LegacyClientSlug = "legacy"
)

// UnlimitedEntitlement is returned by EffectiveLimit for super_admin.
const UnlimitedEntitlement = -1

// Client is a commercial account (tenancy). Distinct from User.Role=member.
type Client struct {
	ID          uint         `gorm:"primaryKey"`
	Slug        string       `gorm:"uniqueIndex;not null"`
	DisplayName string       `gorm:"not null"`
	Status      ClientStatus `gorm:"not null;default:prospect"`
	NetworkID   *uint        // OverlayNetwork /26 — allocated in #50
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (Client) TableName() string { return "clients" }

// ClientMember links a User to a Client.
type ClientMember struct {
	ID        uint             `gorm:"primaryKey"`
	ClientID  uint             `gorm:"uniqueIndex:idx_client_member;not null"`
	UserID    uint             `gorm:"uniqueIndex:idx_client_member;not null"`
	Role      ClientMemberRole `gorm:"not null;default:member"`
	CreatedAt time.Time

	User User `gorm:"foreignKey:UserID"`
}

func (ClientMember) TableName() string { return "client_members" }

// Plan is a commercial SKU with entitlements.
type Plan struct {
	ID           uint            `gorm:"primaryKey"`
	Slug         string          `gorm:"uniqueIndex;not null"`
	Name         string          `gorm:"not null"`
	Entitlements []Entitlement   `gorm:"serializer:json"`
	RateCard     []RateCardEntry `gorm:"serializer:json"`
	Active       bool            `gorm:"not null;default:true"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (Plan) TableName() string { return "plans" }

// Subscription binds a Client to a Plan for a period.
type Subscription struct {
	ID          uint               `gorm:"primaryKey"`
	ClientID    uint               `gorm:"index;not null"`
	PlanID      uint               `gorm:"not null"`
	Status      SubscriptionStatus `gorm:"not null;default:active"`
	StartedAt   time.Time          `gorm:"not null"`
	EndsAt      *time.Time
	TrialEndsAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time

	Plan Plan `gorm:"foreignKey:PlanID"`
}

func (Subscription) TableName() string { return "subscriptions" }

// ErrNoClientMembership is returned when the user has no ClientMember row.
var ErrNoClientMembership = errors.New("sem membership de cliente")

// ErrNoActiveSubscription is returned when the client has no usable plan.
var ErrNoActiveSubscription = errors.New("sem assinatura activa")

// ClientForUser returns the first Client the user belongs to (by membership id).
func ClientForUser(db *gorm.DB, userID uint) (*Client, *ClientMember, error) {
	if db == nil {
		return nil, nil, gorm.ErrInvalidDB
	}
	var m ClientMember
	if err := db.Where("user_id = ?", userID).Order("id").First(&m).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, ErrNoClientMembership
		}
		return nil, nil, err
	}
	var c Client
	if err := db.First(&c, m.ClientID).Error; err != nil {
		return nil, nil, err
	}
	return &c, &m, nil
}

// ActiveSubscription returns the newest active/trialing subscription for client.
func ActiveSubscription(db *gorm.DB, clientID uint) (*Subscription, error) {
	if db == nil {
		return nil, gorm.ErrInvalidDB
	}
	var sub Subscription
	err := db.Preload("Plan").
		Where("client_id = ? AND status IN ?", clientID, []SubscriptionStatus{SubscriptionActive, SubscriptionTrialing}).
		Order("id DESC").
		First(&sub).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrNoActiveSubscription
		}
		return nil, err
	}
	return &sub, nil
}

// HasEntitlement reports whether the plan grants product and returns its limit.
func HasEntitlement(plan *Plan, product EntitlementProduct) (limit int, ok bool) {
	if plan == nil {
		return 0, false
	}
	for _, e := range plan.Entitlements {
		if e.Product == product {
			return e.Limit, true
		}
	}
	return 0, false
}

// EffectiveLimit returns the plan limit for product. super_admin is unlimited
// (-1). Missing entitlement → ok=false.
func EffectiveLimit(role Role, plan *Plan, product EntitlementProduct) (limit int, ok bool) {
	if role == RoleSuperAdmin {
		return UnlimitedEntitlement, true
	}
	return HasEntitlement(plan, product)
}

// OperatorProductsDistinctFromEntitlements is a compile-time / test hook:
// none of the operator Product scopes share an id with entitlement products.
func OperatorProductsDistinctFromEntitlements() bool {
	ops := map[string]struct{}{}
	for _, p := range AllProducts {
		ops[string(p)] = struct{}{}
	}
	for _, e := range AllEntitlementProducts {
		if _, hit := ops[string(e)]; hit {
			return false
		}
	}
	return true
}

// SeedPlans creates the internal plan with generous limits (idempotent).
func SeedPlans(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	ents := make([]Entitlement, 0, len(AllEntitlementProducts))
	for _, p := range AllEntitlementProducts {
		ents = append(ents, Entitlement{Product: p, Limit: 1000})
	}
	plan := Plan{
		Slug:         InternalPlanSlug,
		Name:         "Internal",
		Entitlements: ents,
		RateCard: []RateCardEntry{
			{Product: EntitlementXContainers, Metric: MetricContainerHours, UnitCents: 10},
			{Product: EntitlementXVPN, Metric: MetricVPNPeers, UnitCents: 50},
			{Product: EntitlementXVPN, Metric: MetricNetworkCount, UnitCents: 100},
			{Product: EntitlementXMongoDB, Metric: MetricStorageGBDays, UnitCents: 5},
		},
		Active: true,
	}
	if err := db.Where("slug = ?", InternalPlanSlug).FirstOrCreate(&plan).Error; err != nil {
		return err
	}
	// Repair older rows that predate new catalog products (e.g. service_accounts).
	return EnsurePlanEntitlements(db, &plan)
}

// SeedLegacyClient creates Client "legacy" on the internal plan and enrolls
// every human user without membership (idempotent). RoleBot is skipped.
// Ops (admin/super_admin) get legacy membership so XPORTAL works when they
// preview the client portal; commercial waitlist creates its own Client.
func SeedLegacyClient(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	if err := SeedPlans(db); err != nil {
		return err
	}
	var plan Plan
	if err := db.Where("slug = ?", InternalPlanSlug).First(&plan).Error; err != nil {
		return err
	}
	client := Client{
		Slug:        LegacyClientSlug,
		DisplayName: "Legacy",
		Status:      ClientStatusActive,
	}
	if err := db.Where("slug = ?", LegacyClientSlug).FirstOrCreate(&client).Error; err != nil {
		return err
	}
	if _, err := EnsureClientOverlayNetwork(db, &client); err != nil {
		return err
	}
	var subCount int64
	if err := db.Model(&Subscription{}).
		Where("client_id = ? AND plan_id = ? AND status = ?", client.ID, plan.ID, SubscriptionActive).
		Count(&subCount).Error; err != nil {
		return err
	}
	if subCount == 0 {
		sub := Subscription{
			ClientID:  client.ID,
			PlanID:    plan.ID,
			Status:    SubscriptionActive,
			StartedAt: time.Now().UTC(),
		}
		if err := db.Create(&sub).Error; err != nil {
			return err
		}
	}

	var humans []User
	if err := db.Where("role <> ?", RoleBot).Find(&humans).Error; err != nil {
		return err
	}
	for _, u := range humans {
		var anyMembership int64
		if err := db.Model(&ClientMember{}).Where("user_id = ?", u.ID).Count(&anyMembership).Error; err != nil {
			return err
		}
		if anyMembership > 0 {
			continue
		}
		row := ClientMember{ClientID: client.ID, UserID: u.ID, Role: ClientMemberMember}
		if err := db.Where("client_id = ? AND user_id = ?", client.ID, u.ID).FirstOrCreate(&row).Error; err != nil {
			return err
		}
	}
	return nil
}

// EnsureLegacyMembership returns the user's Client, creating a legacy
// ClientMember when none exists (XPORTAL /me/* for users seeded before tenancy).
func EnsureLegacyMembership(db *gorm.DB, userID uint) (*Client, *ClientMember, error) {
	c, m, err := ClientForUser(db, userID)
	if err == nil {
		return c, m, nil
	}
	if !errors.Is(err, ErrNoClientMembership) {
		return nil, nil, err
	}
	if err := SeedLegacyClient(db); err != nil {
		return nil, nil, err
	}
	return ClientForUser(db, userID)
}

// ClientDockerNetwork is the docker L2 name for a commercial client (#55).
func ClientDockerNetwork(clientSlug string) string {
	s := strings.ToLower(strings.TrimSpace(clientSlug))
	s = strings.ReplaceAll(s, "_", "-")
	if s == "" || !ValidProjectSlug(s) {
		s = LegacyClientSlug
	}
	return "xvpn-cli-" + s
}

// ResolveClientForUser returns the user's Client, or the legacy Client when
// the user has no membership (ops creating resources in the console).
func ResolveClientForUser(db *gorm.DB, userID uint) (*Client, error) {
	if db == nil {
		return nil, gorm.ErrInvalidDB
	}
	c, _, err := ClientForUser(db, userID)
	if err == nil {
		return c, nil
	}
	if !errors.Is(err, ErrNoClientMembership) {
		return nil, err
	}
	var legacy Client
	if err := db.Where("slug = ?", LegacyClientSlug).First(&legacy).Error; err != nil {
		return nil, err
	}
	return &legacy, nil
}

// PlanLimitForClient returns EffectiveLimit for the client's active plan.
func PlanLimitForClient(db *gorm.DB, role Role, clientID uint, product EntitlementProduct) (limit int, ok bool) {
	if role == RoleSuperAdmin {
		return UnlimitedEntitlement, true
	}
	sub, err := ActiveSubscription(db, clientID)
	if err != nil {
		return 0, false
	}
	return EffectiveLimit(role, &sub.Plan, product)
}

// BackfillResourceClientIDs sets ClientID=legacy on rows still NULL (#55).
func BackfillResourceClientIDs(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	var legacy Client
	if err := db.Where("slug = ?", LegacyClientSlug).First(&legacy).Error; err != nil {
		return err
	}
	if err := db.Model(&ServiceInstance{}).Where("client_id IS NULL").Update("client_id", legacy.ID).Error; err != nil {
		return err
	}
	return db.Model(&XContainer{}).Where("client_id IS NULL").Update("client_id", legacy.ID).Error
}
