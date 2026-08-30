package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestInvoiceAPI_CreateIssuePaidAndMeIsolation(t *testing.T) {
	app, _ := newTestApp(t)
	admin := createTestUserWithRole(t, app, "invadmin", "senha-admin-123", store.RoleSuperAdmin)
	alice := createTestUserWithRole(t, app, "invalice", "senha-alice-123", store.RoleMember)
	bob := createTestUserWithRole(t, app, "invbob", "senha-bob-123", store.RoleMember)
	router := NewRouter(app)
	adminTok := loginAndGetToken(t, app, router, admin.Username, "senha-admin-123")
	aliceTok := loginAndGetToken(t, app, router, alice.Username, "senha-alice-123")
	bobTok := loginAndGetToken(t, app, router, bob.Username, "senha-bob-123")

	ca := store.Client{Slug: "inv-acme", DisplayName: "Acme", Status: store.ClientStatusActive}
	cb := store.Client{Slug: "inv-beta", DisplayName: "Beta", Status: store.ClientStatusActive}
	_ = app.Store.DB.Create(&ca).Error
	_ = app.Store.DB.Create(&cb).Error
	_ = app.Store.DB.Create(&store.ClientMember{ClientID: ca.ID, UserID: alice.ID, Role: store.ClientMemberMember}).Error
	_ = app.Store.DB.Create(&store.ClientMember{ClientID: cb.ID, UserID: bob.ID, Role: store.ClientMemberMember}).Error

	var plan store.Plan
	_ = app.Store.DB.Where("slug = ?", store.InternalPlanSlug).First(&plan).Error
	_ = app.Store.DB.Create(&store.Subscription{
		ClientID: ca.ID, PlanID: plan.ID, Status: store.SubscriptionActive, StartedAt: time.Now().UTC(),
	}).Error

	start := time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	_ = doJSON(t, router, http.MethodPost, "/api/admin/usage", createUsageRequest{
		ClientID: ca.ID, Product: string(store.EntitlementXContainers),
		Metric: store.MetricContainerHours, Quantity: 5,
		WindowStart: start, WindowEnd: end,
	}, adminTok)

	rec := doJSON(t, router, http.MethodPost, "/api/admin/invoices", createInvoiceRequest{
		ClientID: ca.ID, PeriodStart: start, PeriodEnd: end.Add(time.Hour),
	}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d %s", rec.Code, rec.Body.String())
	}
	var inv invoiceJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &inv)
	if inv.Status != store.InvoiceDraft || inv.Number == "" {
		t.Fatalf("%+v", inv)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/admin/invoices/"+strconv.FormatUint(uint64(inv.ID), 10)+"/issue", nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("issue %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/admin/invoices/"+strconv.FormatUint(uint64(inv.ID), 10)+"/mark-paid", nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("paid %d", rec.Code)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/me/invoices", nil, aliceTok)
	var aliceList struct {
		Items []invoiceJSON `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &aliceList)
	if len(aliceList.Items) != 1 || aliceList.Items[0].Status != store.InvoicePaid {
		t.Fatalf("%+v", aliceList)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/me/invoices", nil, bobTok)
	var bobList struct {
		Items []invoiceJSON `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &bobList)
	if len(bobList.Items) != 0 {
		t.Fatalf("bob leak: %+v", bobList)
	}
}
