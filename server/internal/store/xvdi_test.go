package store

import (
	"errors"
	"path/filepath"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func openXVDITestStore(t *testing.T) *Store {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "xvdi.db")
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.AutoMigrate(
		&User{}, &Client{}, &ClientMember{}, &Plan{}, &Subscription{},
		&XEC2Instance{}, &XVDIWorkspace{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	cli := Client{Slug: "acme", DisplayName: "Acme", Status: ClientStatusActive}
	if err := db.Create(&cli).Error; err != nil {
		t.Fatalf("client: %v", err)
	}
	return &Store{DB: db}
}

func TestIsXVDIImageID(t *testing.T) {
	t.Parallel()
	if !IsXVDIImageID(XEC2ImageXVDIUbuntu2404) {
		t.Fatal("default golden should match")
	}
	if !IsXVDIImageID("AMI-XVDI-ubuntu-2404") {
		t.Fatal("case-insensitive")
	}
	if IsXVDIImageID(XEC2ImageUbuntu2204) || IsXVDIImageID("") {
		t.Fatal("non-xvdi must fail")
	}
}

func TestValidateXVDIImage(t *testing.T) {
	t.Parallel()
	img, err := ValidateXVDIImage("")
	if err != nil || img == nil || img.ImageID != XEC2ImageXVDIUbuntu2404 {
		t.Fatalf("default: %v %+v", err, img)
	}
	if _, err := ValidateXVDIImage(XEC2ImageUbuntu2204); !errors.Is(err, ErrXVDIInvalidImage) {
		t.Fatalf("want invalid image, got %v", err)
	}
}

func TestCreateListGetXVDIWorkspace(t *testing.T) {
	s := openXVDITestStore(t)
	var client Client
	if err := s.DB.Where("slug = ?", "acme").First(&client).Error; err != nil {
		t.Fatal(err)
	}
	owner := User{Username: "owner-xvdi", PasswordHash: "x", Role: RoleMember}
	if err := s.DB.Create(&owner).Error; err != nil {
		t.Fatal(err)
	}
	inst := &XEC2Instance{
		ClientID: client.ID,
		Name:     "ws-ana",
		PlanName: "ec2.small",
		OSType:   XEC2OSLinux,
		ImageID:  XEC2ImageXVDIUbuntu2404,
		Status:   XEC2StatusPending,
	}
	if err := s.CreateXEC2Instance(inst); err != nil {
		t.Fatalf("instance: %v", err)
	}
	ws := &XVDIWorkspace{
		ClientID:    client.ID,
		OwnerUserID: owner.ID,
		Name:        "ws-ana",
		InstanceID:  inst.ID,
		ImageID:     XEC2ImageXVDIUbuntu2404,
		PlanName:    "ec2.small",
	}
	if err := s.CreateXVDIWorkspace(ws); err != nil {
		t.Fatalf("create: %v", err)
	}
	if ws.ID == 0 {
		t.Fatal("id expected")
	}
	got, err := s.GetXVDIWorkspace(ws.ID)
	if err != nil || got.Name != "ws-ana" || got.InstanceID != inst.ID {
		t.Fatalf("get: %v %+v", err, got)
	}
	byInst, err := s.GetXVDIWorkspaceByInstance(inst.ID)
	if err != nil || byInst.ID != ws.ID {
		t.Fatalf("by instance: %v %+v", err, byInst)
	}
	list, err := s.ListXVDIWorkspaces(client.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list client: %v %+v", err, list)
	}
	owned, err := s.ListXVDIWorkspacesForOwner(owner.ID)
	if err != nil || len(owned) != 1 {
		t.Fatalf("list owner: %v %+v", err, owned)
	}
	if err := s.MarkXVDIWorkspaceTerminated(ws.ID); err != nil {
		t.Fatal(err)
	}
	term, _ := s.GetXVDIWorkspace(ws.ID)
	if term.TerminatedAt == nil {
		t.Fatal("terminated_at expected")
	}
	if err := s.MarkXVDIWorkspaceTerminated(ws.ID); err != nil {
		t.Fatalf("idempotent terminate: %v", err)
	}
}

func TestCountActiveXVDIWorkspaces(t *testing.T) {
	s := openXVDITestStore(t)
	var client Client
	if err := s.DB.Where("slug = ?", "acme").First(&client).Error; err != nil {
		t.Fatal(err)
	}
	owner := User{Username: "owner-xvdi-quota", PasswordHash: "x", Role: RoleMember}
	if err := s.DB.Create(&owner).Error; err != nil {
		t.Fatal(err)
	}
	n, err := CountActiveXVDIWorkspaces(s.DB, client.ID)
	if err != nil || n != 0 {
		t.Fatalf("empty: %v %d", err, n)
	}
	inst := &XEC2Instance{
		ClientID: client.ID, Name: "ws-quota", PlanName: "ec2.small",
		OSType: XEC2OSLinux, ImageID: XEC2ImageXVDIUbuntu2404, Status: XEC2StatusPending,
	}
	if err := s.CreateXEC2Instance(inst); err != nil {
		t.Fatal(err)
	}
	ws := &XVDIWorkspace{
		ClientID: client.ID, OwnerUserID: owner.ID, Name: "ws-quota",
		InstanceID: inst.ID, ImageID: XEC2ImageXVDIUbuntu2404, PlanName: "ec2.small",
	}
	if err := s.CreateXVDIWorkspace(ws); err != nil {
		t.Fatal(err)
	}
	n, err = CountActiveXVDIWorkspaces(s.DB, client.ID)
	if err != nil || n != 1 {
		t.Fatalf("active: %v %d", err, n)
	}
	if err := s.MarkXVDIWorkspaceTerminated(ws.ID); err != nil {
		t.Fatal(err)
	}
	n, err = CountActiveXVDIWorkspaces(s.DB, client.ID)
	if err != nil || n != 0 {
		t.Fatalf("after terminate: %v %d", err, n)
	}
}

func TestCreateXVDIWorkspaceValidation(t *testing.T) {
	s := openXVDITestStore(t)
	var client Client
	_ = s.DB.Where("slug = ?", "acme").First(&client)
	err := s.CreateXVDIWorkspace(&XVDIWorkspace{
		ClientID: client.ID, OwnerUserID: 1, Name: "Bad Name", InstanceID: 1, ImageID: XEC2ImageXVDIUbuntu2404,
	})
	if !errors.Is(err, ErrXVDIInvalidName) {
		t.Fatalf("name: %v", err)
	}
	err = s.CreateXVDIWorkspace(&XVDIWorkspace{
		ClientID: client.ID, OwnerUserID: 1, Name: "ws-ok", InstanceID: 1, ImageID: XEC2ImageUbuntu2204,
	})
	if !errors.Is(err, ErrXVDIInvalidImage) {
		t.Fatalf("image: %v", err)
	}
}

func TestXVDIEntitled(t *testing.T) {
	db := openClientTestDB(t)
	if err := SeedPlans(db); err != nil {
		t.Fatal(err)
	}
	if err := SeedLegacyClient(db); err != nil {
		t.Fatal(err)
	}
	var legacy Client
	if err := db.Where("slug = ?", LegacyClientSlug).First(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	if !XVDIEntitled(db, RoleSuperAdmin, legacy.ID) || !XVDIEntitled(db, RoleAdmin, legacy.ID) {
		t.Fatal("operators always entitled")
	}
	if !XVDIEntitled(db, RoleMember, legacy.ID) {
		t.Fatal("internal plan should include xvdi after SeedPlans")
	}

	var plan Plan
	if err := db.Where("slug = ?", InternalPlanSlug).First(&plan).Error; err != nil {
		t.Fatal(err)
	}
	stripped := make([]Entitlement, 0, len(plan.Entitlements))
	for _, e := range plan.Entitlements {
		if e.Product != EntitlementXVDI {
			stripped = append(stripped, e)
		}
	}
	plan.Entitlements = stripped
	if err := db.Save(&plan).Error; err != nil {
		t.Fatal(err)
	}
	if XVDIEntitled(db, RoleMember, legacy.ID) {
		t.Fatal("member without xvdi entitlement must be denied")
	}
	if !XVDIEntitled(db, RoleAdmin, legacy.ID) {
		t.Fatal("admin still entitled without plan product")
	}
}

func TestEntitlementXVDIInCatalog(t *testing.T) {
	t.Parallel()
	if !EntitlementXVDI.Valid() {
		t.Fatal("xvdi must be a valid entitlement")
	}
	found := false
	for _, p := range AllEntitlementProducts {
		if p == EntitlementXVDI {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("xvdi missing from AllEntitlementProducts")
	}
}
