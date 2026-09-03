package store

import (
	"testing"
	"time"
)

func TestSnapshotDailyUsage_IdempotentAndCounts(t *testing.T) {
	db := openClientTestDB(t)
	if err := db.AutoMigrate(&UsageRecord{}, &Device{}, &XContainer{}, &XEC2Instance{}); err != nil {
		t.Fatal(err)
	}
	a := Client{Slug: "agg-a", DisplayName: "A", Status: ClientStatusActive}
	b := Client{Slug: "agg-b", DisplayName: "B", Status: ClientStatusActive}
	_ = db.Create(&a).Error
	_ = db.Create(&b).Error

	ua := User{Username: "agg-ua", PasswordHash: "x", Role: RoleMember}
	ub := User{Username: "agg-ub", PasswordHash: "x", Role: RoleMember}
	_ = db.Create(&ua).Error
	_ = db.Create(&ub).Error
	_ = db.Create(&ClientMember{ClientID: a.ID, UserID: ua.ID, Role: ClientMemberMember}).Error
	_ = db.Create(&ClientMember{ClientID: b.ID, UserID: ub.ID, Role: ClientMemberMember}).Error

	_ = db.Create(&Device{UserID: ua.ID, Name: "lap", PublicKey: "pk-a1", AllowedIP: "10.66.80.10/32"}).Error
	_ = db.Create(&Device{UserID: ua.ID, Name: "ph", PublicKey: "pk-a2", AllowedIP: "10.66.80.11/32"}).Error
	_ = db.Create(&Device{UserID: ub.ID, Name: "lap", PublicKey: "pk-b1", AllowedIP: "10.66.80.20/32"}).Error

	cid := a.ID
	_ = db.Create(&XContainer{
		Name: "agg-run", UserID: ua.ID, ClientID: &cid, Image: "ubuntu:24.04",
		Status: XContainerRunning, Network: XContainerNetworkPublic,
	}).Error
	_ = db.Create(&XContainer{
		Name: "agg-stop", UserID: ua.ID, ClientID: &cid, Image: "ubuntu:24.04",
		Status: XContainerStopped, Network: XContainerNetworkPublic,
	}).Error

	_ = db.Create(&XEC2Instance{
		ClientID: a.ID, Name: "agg-vm-run", Hostname: "agg-vm-run",
		PlanName: "ec2.nano", VCPU: 1, MemoryMB: 1024, DiskGB: 20,
		OSType: XEC2OSLinux, Status: XEC2StatusRunning,
	}).Error
	_ = db.Create(&XEC2Instance{
		ClientID: a.ID, Name: "agg-vm-stop", Hostname: "agg-vm-stop",
		PlanName: "ec2.nano", VCPU: 1, MemoryMB: 1024, DiskGB: 20,
		OSType: XEC2OSLinux, Status: XEC2StatusStopped,
	}).Error

	day := time.Date(2027, 6, 15, 12, 0, 0, 0, time.UTC)
	n, err := SnapshotDailyUsageForClient(db, a.ID, day)
	if err != nil || n != 3 {
		t.Fatalf("first snapshot: n=%d err=%v", n, err)
	}
	n2, err := SnapshotDailyUsageForClient(db, a.ID, day)
	if err != nil || n2 != 0 {
		t.Fatalf("idempotent: n=%d err=%v", n2, err)
	}

	list, err := ListUsageForClient(db, a.ID, "", "", 10)
	if err != nil || len(list) != 3 {
		t.Fatalf("list: %v %+v", err, list)
	}
	byMetric := map[string]float64{}
	for _, r := range list {
		byMetric[r.Metric] = r.Quantity
		if r.ResourceID != DailyUsageResourceID(day) {
			t.Fatalf("resource_id %q", r.ResourceID)
		}
	}
	if byMetric[MetricVPNPeers] != 2 {
		t.Fatalf("peers: %+v", byMetric)
	}
	if byMetric[MetricContainerHours] != 24 {
		t.Fatalf("hours: %+v", byMetric)
	}
	if byMetric[MetricXEC2Hours] != 24 {
		t.Fatalf("xec2 hours: %+v", byMetric)
	}

	clients, records, err := RunDailyUsageAggregation(db, day)
	if err != nil {
		t.Fatal(err)
	}
	if clients < 2 {
		t.Fatalf("clients=%d", clients)
	}
	// a already done; b should get 3 (peers + containers=0 + xec2=0 still recorded)
	if records < 3 {
		t.Fatalf("records=%d (expected b snapshots)", records)
	}
	listB, _ := ListUsageForClient(db, b.ID, "", "", 10)
	if len(listB) != 3 {
		t.Fatalf("b list %+v", listB)
	}
}

func TestSnapshotDailyUsage_XEC2InstanceHours(t *testing.T) {
	db := openClientTestDB(t)
	if err := db.AutoMigrate(&UsageRecord{}, &Device{}, &XContainer{}, &XEC2Instance{}); err != nil {
		t.Fatal(err)
	}
	c := Client{Slug: "agg-xec2", DisplayName: "X", Status: ClientStatusActive}
	_ = db.Create(&c).Error
	u := User{Username: "agg-xec2-u", PasswordHash: "x", Role: RoleMember}
	_ = db.Create(&u).Error
	_ = db.Create(&ClientMember{ClientID: c.ID, UserID: u.ID, Role: ClientMemberMember}).Error

	for _, name := range []string{"xec2-a", "xec2-b"} {
		_ = db.Create(&XEC2Instance{
			ClientID: c.ID, Name: name, Hostname: name,
			PlanName: "ec2.nano", VCPU: 1, MemoryMB: 1024, DiskGB: 20,
			OSType: XEC2OSLinux, Status: XEC2StatusRunning,
		}).Error
	}

	day := time.Date(2027, 8, 1, 0, 0, 0, 0, time.UTC)
	n, err := SnapshotDailyUsageForClient(db, c.ID, day)
	if err != nil || n != 3 {
		t.Fatalf("snapshot: n=%d err=%v", n, err)
	}
	list, err := ListUsageForClient(db, c.ID, EntitlementXEC2, MetricXEC2Hours, 5)
	if err != nil || len(list) != 1 {
		t.Fatalf("xec2 list: %v %+v", err, list)
	}
	if list[0].Quantity != 48 || list[0].Product != EntitlementXEC2 {
		t.Fatalf("want 2×24 hours product=xec2, got %+v", list[0])
	}
	running, err := CountRunningXEC2InstancesForClient(db, c.ID)
	if err != nil || running != 2 {
		t.Fatalf("count: %d %v", running, err)
	}
}

func TestListUsagePublicIDs(t *testing.T) {
	db := openClientTestDB(t)
	if err := db.AutoMigrate(&UsageRecord{}); err != nil {
		t.Fatal(err)
	}
	c := Client{Slug: "ids-c", DisplayName: "C", Status: ClientStatusActive}
	_ = db.Create(&c).Error
	start := time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	r1, _ := RecordUsage(db, c.ID, EntitlementXContainers, MetricContainerHours, 1, start, end, "daily:2027-07-01")
	r2, _ := RecordUsage(db, c.ID, EntitlementXContainers, MetricContainerHours, 2, start.Add(24*time.Hour), end.Add(24*time.Hour), "daily:2027-07-02")
	ids, err := ListUsagePublicIDs(db, c.ID, EntitlementXContainers, MetricContainerHours, start, end.Add(48*time.Hour))
	if err != nil || len(ids) != 2 {
		t.Fatalf("%v %v", err, ids)
	}
	if ids[0] != r1.PublicID || ids[1] != r2.PublicID {
		t.Fatalf("%v vs %s %s", ids, r1.PublicID, r2.PublicID)
	}
}
