package store

import (
	"strings"
	"testing"
	"time"
)

func TestRecordUsageAndAggregateIsolation(t *testing.T) {
	db := openClientTestDB(t)
	if err := db.AutoMigrate(&UsageRecord{}); err != nil {
		t.Fatal(err)
	}
	if err := SeedPlans(db); err != nil {
		t.Fatal(err)
	}
	a := Client{Slug: "acme", DisplayName: "Acme", Status: ClientStatusActive}
	b := Client{Slug: "beta", DisplayName: "Beta", Status: ClientStatusActive}
	if err := db.Create(&a).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&b).Error; err != nil {
		t.Fatal(err)
	}

	start := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	rec, err := RecordUsage(db, a.ID, EntitlementXContainers, MetricContainerHours, 3.5, start, end, "xc-test")
	if err != nil || !strings.HasPrefix(rec.PublicID, "usg-") {
		t.Fatalf("%v %+v", err, rec)
	}
	if _, err := RecordUsage(db, b.ID, EntitlementXContainers, MetricContainerHours, 99, start, end, ""); err != nil {
		t.Fatal(err)
	}

	list, err := ListUsageForClient(db, a.ID, "", "", 50)
	if err != nil || len(list) != 1 || list[0].Quantity != 3.5 {
		t.Fatalf("%v %+v", err, list)
	}
	agg, err := AggregateUsage(db, a.ID, start, end.Add(time.Hour))
	if err != nil || len(agg) != 1 || agg[0].Quantity != 3.5 {
		t.Fatalf("%v %+v", err, agg)
	}
	aggB, err := AggregateUsage(db, b.ID, start, end.Add(time.Hour))
	if err != nil || len(aggB) != 1 || aggB[0].Quantity != 99 {
		t.Fatalf("isolation: %v %+v", err, aggB)
	}

	var plan Plan
	_ = db.Where("slug = ?", InternalPlanSlug).First(&plan).Error
	cents, ok := RateCentsFor(&plan, EntitlementXContainers, MetricContainerHours)
	if !ok || cents != 10 {
		t.Fatalf("rate card: %d %v", cents, ok)
	}
}
