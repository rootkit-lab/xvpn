package store

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestInvoice_FromUsageAndTransitions(t *testing.T) {
	db := openClientTestDB(t)
	if err := db.AutoMigrate(&UsageRecord{}, &Invoice{}, &InvoiceSequence{}); err != nil {
		t.Fatal(err)
	}
	a := Client{Slug: "inv-a", DisplayName: "A", Status: ClientStatusActive}
	b := Client{Slug: "inv-b", DisplayName: "B", Status: ClientStatusActive}
	_ = db.Create(&a).Error
	_ = db.Create(&b).Error
	plan := Plan{
		Slug: "inv-plan", Name: "Inv", Active: true,
		RateCard: []RateCardEntry{
			{Product: EntitlementXContainers, Metric: MetricContainerHours, UnitCents: 100},
		},
	}
	_ = db.Create(&plan).Error
	_ = db.Create(&Subscription{
		ClientID: a.ID, PlanID: plan.ID, Status: SubscriptionActive, StartedAt: time.Now().UTC(),
	}).Error

	start := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(48 * time.Hour)
	if _, err := RecordUsage(db, a.ID, EntitlementXContainers, MetricContainerHours, 2, start, end, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := RecordUsage(db, b.ID, EntitlementXContainers, MetricContainerHours, 50, start, end, ""); err != nil {
		t.Fatal(err)
	}

	inv, err := CreateInvoiceFromUsage(db, a.ID, start, end.Add(time.Hour), "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(inv.Number, "INV-") || inv.AmountCents != 200 || inv.Status != InvoiceDraft {
		t.Fatalf("%+v", inv)
	}
	if len(inv.Lines) != 1 || inv.Lines[0].Quantity != 2 {
		t.Fatalf("lines %+v", inv.Lines)
	}
	if len(inv.Lines[0].UsageIDs) != 1 || inv.Lines[0].UsageIDs[0] == "" {
		t.Fatalf("usage_ids %+v", inv.Lines[0].UsageIDs)
	}
	if inv.SubscriptionID == nil {
		t.Fatal("expected subscription link")
	}

	if _, err := CreateInvoiceFromUsage(db, a.ID, start.AddDate(0, -1, 0), start.AddDate(0, -1, 1), ""); !errors.Is(err, ErrInvoiceEmptyUsage) {
		t.Fatalf("empty: %v", err)
	}

	issued, err := IssueInvoice(db, inv.ID, 7)
	if err != nil || issued.Status != InvoiceIssued || issued.IssuedAt == nil {
		t.Fatalf("%v %+v", err, issued)
	}
	paid, err := MarkInvoicePaid(db, inv.ID)
	if err != nil || paid.Status != InvoicePaid || paid.PaidAt == nil {
		t.Fatalf("%v %+v", err, paid)
	}
	if _, err := VoidInvoice(db, inv.ID); err == nil {
		t.Fatal("void paid should fail")
	}

	inv2, err := CreateInvoiceFromUsage(db, a.ID, start, end.Add(time.Hour), "retry")
	if err != nil {
		t.Fatal(err)
	}
	if inv2.Number == inv.Number {
		t.Fatal("numbers must differ")
	}
	if _, err := VoidInvoice(db, inv2.ID); err != nil {
		t.Fatal(err)
	}

	listA, _ := ListInvoices(db, a.ID, "", 10)
	listB, _ := ListInvoices(db, b.ID, "", 10)
	if len(listA) < 2 || len(listB) != 0 {
		t.Fatalf("isolation a=%d b=%d", len(listA), len(listB))
	}
}
