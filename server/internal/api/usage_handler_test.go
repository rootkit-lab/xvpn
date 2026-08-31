package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestUsageAPI_AdminAndMeIsolation(t *testing.T) {
	app, _ := newTestApp(t)
	admin := createTestUserWithRole(t, app, "bizadmin", "senha-admin-123", store.RoleSuperAdmin)
	alice := createTestUserWithRole(t, app, "alice", "senha-alice-123", store.RoleMember)
	bob := createTestUserWithRole(t, app, "bob", "senha-bob-123", store.RoleMember)
	router := NewRouter(app)
	adminTok := loginAndGetToken(t, app, router, admin.Username, "senha-admin-123")
	aliceTok := loginAndGetToken(t, app, router, alice.Username, "senha-alice-123")
	bobTok := loginAndGetToken(t, app, router, bob.Username, "senha-bob-123")

	ca := store.Client{Slug: "acme-u", DisplayName: "Acme", Status: store.ClientStatusActive}
	cb := store.Client{Slug: "beta-u", DisplayName: "Beta", Status: store.ClientStatusActive}
	if err := app.Store.DB.Create(&ca).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.Store.DB.Create(&cb).Error; err != nil {
		t.Fatal(err)
	}
	_ = app.Store.DB.Create(&store.ClientMember{ClientID: ca.ID, UserID: alice.ID, Role: store.ClientMemberMember}).Error
	_ = app.Store.DB.Create(&store.ClientMember{ClientID: cb.ID, UserID: bob.ID, Role: store.ClientMemberMember}).Error

	start := time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
	end := start.Add(24 * time.Hour)
	rec := doJSON(t, router, http.MethodPost, "/api/admin/usage", createUsageRequest{
		ClientID: ca.ID, Product: string(store.EntitlementXContainers),
		Metric: store.MetricContainerHours, Quantity: 2,
		WindowStart: start, WindowEnd: end,
	}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d: %s", rec.Code, rec.Body.String())
	}
	var created usageRecordJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.ID == "" || created.ClientID != ca.ID {
		t.Fatalf("%+v", created)
	}

	_ = doJSON(t, router, http.MethodPost, "/api/admin/usage", createUsageRequest{
		ClientID: cb.ID, Product: string(store.EntitlementXContainers),
		Metric: store.MetricContainerHours, Quantity: 9,
		WindowStart: start, WindowEnd: end,
	}, adminTok)

	rec = doJSON(t, router, http.MethodGet, "/api/me/usage", nil, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("me alice %d", rec.Code)
	}
	var aliceList struct {
		Items []usageRecordJSON `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &aliceList)
	if len(aliceList.Items) != 1 || aliceList.Items[0].Quantity != 2 {
		t.Fatalf("alice leak: %+v", aliceList)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/me/usage", nil, bobTok)
	var bobList struct {
		Items []usageRecordJSON `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &bobList)
	if len(bobList.Items) != 1 || bobList.Items[0].Quantity != 9 {
		t.Fatalf("bob: %+v", bobList)
	}

	from := start.Format(time.RFC3339)
	to := end.Add(time.Hour).Format(time.RFC3339)
	rec = doJSON(t, router, http.MethodGet,
		"/api/admin/usage/aggregate?client_id="+strconv.FormatUint(uint64(ca.ID), 10)+"&from="+from+"&to="+to, nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("agg %d %s", rec.Code, rec.Body.String())
	}
	var agg struct {
		Items []store.UsageAggregate `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &agg)
	if len(agg.Items) != 1 || agg.Items[0].Quantity != 2 {
		t.Fatalf("agg: %+v", agg)
	}

	rec = doJSON(t, router, http.MethodGet,
		"/api/me/usage/aggregate?from="+from+"&to="+to, nil, aliceTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("me agg alice %d %s", rec.Code, rec.Body.String())
	}
	var meAgg struct {
		ClientID uint                   `json:"client_id"`
		Items    []store.UsageAggregate `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &meAgg)
	if meAgg.ClientID != ca.ID || len(meAgg.Items) != 1 || meAgg.Items[0].Quantity != 2 {
		t.Fatalf("me agg: %+v", meAgg)
	}

	rec = doJSON(t, router, http.MethodGet,
		"/api/me/usage/aggregate?from="+from+"&to="+to, nil, bobTok)
	_ = json.Unmarshal(rec.Body.Bytes(), &meAgg)
	if meAgg.ClientID != cb.ID || len(meAgg.Items) != 1 || meAgg.Items[0].Quantity != 9 {
		t.Fatalf("bob me agg leak: %+v", meAgg)
	}
}
