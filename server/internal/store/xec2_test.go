package store

import (
	"errors"
	"path/filepath"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func openXEC2TestStore(t *testing.T) *Store {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "xec2.db")
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := db.AutoMigrate(
		&Client{}, &XEC2Instance{},
		&XEC2Image{}, &XEC2SecurityGroup{}, &XEC2SecurityRule{}, &XEC2KeyPair{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	cli := Client{Slug: "acme", DisplayName: "Acme"}
	if err := db.Create(&cli).Error; err != nil {
		t.Fatalf("client: %v", err)
	}
	return &Store{DB: db}
}

func TestXEC2PlansCatalog(t *testing.T) {
	t.Parallel()
	plans := ListXEC2Plans()
	if len(plans) != 5 {
		t.Fatalf("want 5 plans, got %d", len(plans))
	}
	nano, err := GetXEC2Plan("ec2.nano")
	if err != nil {
		t.Fatal(err)
	}
	if nano.VCPU != 1 || nano.MemoryMB != 1024 || nano.DiskGB != 20 {
		t.Fatalf("nano: %+v", nano)
	}
	if !PlanAllowsOS(*nano, XEC2OSLinux) || PlanAllowsOS(*nano, XEC2OSWindows) {
		t.Fatal("nano should be Linux-only")
	}
	small, err := GetXEC2Plan("ec2.small")
	if err != nil {
		t.Fatal(err)
	}
	if !PlanAllowsOS(*small, XEC2OSWindows) {
		t.Fatal("small should allow Windows")
	}
	large, err := GetXEC2Plan("ec2.large")
	if err != nil {
		t.Fatal(err)
	}
	if large.VCPU != 8 || large.MemoryMB != 16384 || large.DiskGB != 320 {
		t.Fatalf("large: %+v", large)
	}
	if _, err := GetXEC2Plan("ec2.xlarge"); !errors.Is(err, ErrXEC2UnknownPlan) {
		t.Fatalf("want unknown plan, got %v", err)
	}
}

func TestXEC2CanTransition(t *testing.T) {
	t.Parallel()
	ok := [][2]string{
		{XEC2StatusPending, XEC2StatusRunning},
		{XEC2StatusRunning, XEC2StatusStopping},
		{XEC2StatusStopping, XEC2StatusStopped},
		{XEC2StatusStopped, XEC2StatusPending},
		{XEC2StatusRunning, XEC2StatusTerminating},
		{XEC2StatusTerminating, XEC2StatusTerminated},
		{XEC2StatusError, XEC2StatusPending},
	}
	for _, p := range ok {
		if !CanTransition(p[0], p[1]) {
			t.Fatalf("expected allowed: %s → %s", p[0], p[1])
		}
	}
	bad := [][2]string{
		{XEC2StatusPending, XEC2StatusStopped},
		{XEC2StatusRunning, XEC2StatusPending},
		{XEC2StatusTerminated, XEC2StatusRunning},
		{XEC2StatusStopped, XEC2StatusRunning},
		{XEC2StatusRunning, XEC2StatusRunning},
	}
	for _, p := range bad {
		if CanTransition(p[0], p[1]) {
			t.Fatalf("expected denied: %s → %s", p[0], p[1])
		}
	}
}

func TestXEC2CreateListAndLifecycle(t *testing.T) {
	st := openXEC2TestStore(t)
	var client Client
	if err := st.DB.First(&client).Error; err != nil {
		t.Fatal(err)
	}

	inst := &XEC2Instance{
		ClientID: client.ID,
		Name:     "web-app",
		PlanName: "ec2.micro",
		OSType:   XEC2OSLinux,
	}
	if err := st.CreateXEC2Instance(inst); err != nil {
		t.Fatalf("create: %v", err)
	}
	if inst.ID == 0 || inst.Status != XEC2StatusPending {
		t.Fatalf("after create: %+v", inst)
	}
	if inst.VCPU != 1 || inst.MemoryMB != 2048 || inst.DiskGB != 40 {
		t.Fatalf("plan fields: %+v", inst)
	}
	if inst.Hostname != "web-app" {
		t.Fatalf("hostname default: %q", inst.Hostname)
	}

	got, err := st.GetXEC2Instance(inst.ID)
	if err != nil || got.Name != "web-app" {
		t.Fatalf("get: %+v %v", got, err)
	}

	if err := st.UpdateXEC2InstanceStatus(inst.ID, XEC2StatusRunning); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateXEC2InstanceStatus(inst.ID, XEC2StatusStopping); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateXEC2InstanceStatus(inst.ID, XEC2StatusStopped); err != nil {
		t.Fatal(err)
	}
	// invalid: stopped → running
	if err := st.UpdateXEC2InstanceStatus(inst.ID, XEC2StatusRunning); !errors.Is(err, ErrXEC2InvalidTransition) {
		t.Fatalf("want invalid transition, got %v", err)
	}

	if err := st.TerminateXEC2Instance(inst.ID); err != nil {
		t.Fatal(err)
	}
	term, err := st.GetXEC2Instance(inst.ID)
	if err != nil {
		t.Fatal(err)
	}
	if term.Status != XEC2StatusTerminated || term.TerminatedAt == nil {
		t.Fatalf("terminate: %+v", term)
	}
	if err := st.TerminateXEC2Instance(inst.ID); err != nil {
		t.Fatalf("idempotent terminate: %v", err)
	}

	list, err := st.ListXEC2Instances(client.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %d %v", len(list), err)
	}
	other, err := st.ListXEC2Instances(client.ID + 99)
	if err != nil || len(other) != 0 {
		t.Fatalf("other client: %d %v", len(other), err)
	}
}

func TestXEC2CreateValidation(t *testing.T) {
	st := openXEC2TestStore(t)
	var client Client
	_ = st.DB.First(&client)

	err := st.CreateXEC2Instance(&XEC2Instance{
		ClientID: client.ID, Name: "Bad_Name", PlanName: "ec2.nano",
	})
	if !errors.Is(err, ErrXEC2InvalidName) {
		t.Fatalf("name: %v", err)
	}

	err = st.CreateXEC2Instance(&XEC2Instance{
		ClientID: client.ID, Name: "win-nano", PlanName: "ec2.nano", OSType: XEC2OSWindows,
	})
	if !errors.Is(err, ErrXEC2InvalidOS) {
		t.Fatalf("os: %v", err)
	}

	err = st.CreateXEC2Instance(&XEC2Instance{
		ClientID: client.ID, Name: "ok-small", PlanName: "ec2.small", OSType: XEC2OSWindows,
	})
	if err != nil {
		t.Fatalf("windows on small: %v", err)
	}
}

func TestXEC2QuotaEnforcement(t *testing.T) {
	st := openXEC2TestStore(t)
	var client Client
	_ = st.DB.First(&client)

	// Fill almost all vCPU with one large (8) + one medium (4) = 12.
	for _, namePlan := range []struct{ name, plan string }{
		{"quota-a", "ec2.large"},
		{"quota-b", "ec2.medium"},
	} {
		inst := &XEC2Instance{ClientID: client.ID, Name: namePlan.name, PlanName: namePlan.plan}
		if err := st.CreateXEC2Instance(inst); err != nil {
			t.Fatalf("seed %s: %v", namePlan.name, err)
		}
		if err := st.UpdateXEC2InstanceStatus(inst.ID, XEC2StatusRunning); err != nil {
			t.Fatal(err)
		}
	}

	host, err := SumXEC2Allocation(st.DB, 0)
	if err != nil {
		t.Fatal(err)
	}
	if host.VCPU != 12 || host.MemoryMB != 16384+8192 {
		t.Fatalf("alloc: %+v", host)
	}

	err = st.CreateXEC2Instance(&XEC2Instance{
		ClientID: client.ID, Name: "quota-overflow", PlanName: "ec2.nano",
	})
	if !errors.Is(err, ErrXEC2QuotaExceeded) {
		t.Fatalf("want quota exceeded, got %v", err)
	}

	// Terminate one → free 4 vCPU → nano (1) fits.
	var medium XEC2Instance
	if err := st.DB.Where("name = ?", "quota-b").First(&medium).Error; err != nil {
		t.Fatal(err)
	}
	if err := st.TerminateXEC2Instance(medium.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.CreateXEC2Instance(&XEC2Instance{
		ClientID: client.ID, Name: "quota-ok", PlanName: "ec2.nano",
	}); err != nil {
		t.Fatalf("after free: %v", err)
	}

	// Terminated instances must not count toward allocation.
	host, err = SumXEC2Allocation(st.DB, 0)
	if err != nil {
		t.Fatal(err)
	}
	if host.VCPU != 8+1 {
		t.Fatalf("after terminate+create want 9 vcpu, got %+v", host)
	}
}

func TestXEC2HostConstants(t *testing.T) {
	t.Parallel()
	if XEC2HostMaxVCPU != 12 || XEC2HostMaxMemoryMB != 62*1024 {
		t.Fatalf("host caps: vcpu=%d mem=%d", XEC2HostMaxVCPU, XEC2HostMaxMemoryMB)
	}
	if XEC2HostMaxDiskGB < 320 {
		t.Fatalf("disk budget too small for ec2.large: %d", XEC2HostMaxDiskGB)
	}
	large, err := GetXEC2Plan("ec2.large")
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckXEC2Quota(nil, 0, *large); !errors.Is(err, gorm.ErrInvalidDB) {
		t.Fatalf("nil db: want ErrInvalidDB, got %v", err)
	}
}
