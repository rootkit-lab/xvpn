package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func setupXEC2App(t *testing.T) (*App, http.Handler, string) {
	t.Helper()
	app, _ := newTestApp(t)
	createTestUser(t, app, "admin", "senha-admin-ok")
	router := NewRouter(app)
	tok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")
	return app, router, tok
}

func TestXEC2PlansRequiresAuth(t *testing.T) {
	_, router, _ := setupXEC2App(t)
	rec := doJSON(t, router, http.MethodGet, "/api/v1/xec2/plans", nil, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("esperado 401, got %d", rec.Code)
	}
}

func TestXEC2ListPlans(t *testing.T) {
	_, router, tok := setupXEC2App(t)
	rec := doJSON(t, router, http.MethodGet, "/api/v1/xec2/plans", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("plans %d: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Items []store.XEC2Plan `json:"items"`
		Host  string           `json:"host"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) != 5 || body.Host != store.XEC2HostHostname {
		t.Fatalf("plans: %+v", body)
	}
	if body.Items[0].Name != "ec2.nano" || body.Items[4].Name != "ec2.large" {
		t.Fatalf("catalog order: %+v", body.Items)
	}
}

func TestXEC2CreateListGetLifecycle(t *testing.T) {
	_, router, tok := setupXEC2App(t)

	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{Name: "web-01", PlanName: "ec2.nano", OSType: "linux"}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d: %s", rec.Code, rec.Body.String())
	}
	var created store.XEC2Instance
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == 0 || created.Status != store.XEC2StatusPending || created.VCPU != 1 {
		t.Fatalf("created: %+v", created)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v1/xec2/instances", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list %d", rec.Code)
	}
	var list struct {
		Items []store.XEC2Instance `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Items) != 1 || list.Items[0].Name != "web-01" {
		t.Fatalf("list: %+v", list.Items)
	}

	path := "/api/v1/xec2/instances/" + strconv.FormatUint(uint64(created.ID), 10)
	rec = doJSON(t, router, http.MethodGet, path, nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, path+"/start", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("start %d: %s", rec.Code, rec.Body.String())
	}
	var running store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &running)
	if running.Status != store.XEC2StatusRunning {
		t.Fatalf("after start: %s", running.Status)
	}

	rec = doJSON(t, router, http.MethodPost, path+"/reboot", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("reboot %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, path+"/stop", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("stop %d: %s", rec.Code, rec.Body.String())
	}
	var stopped store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &stopped)
	if stopped.Status != store.XEC2StatusStopped {
		t.Fatalf("after stop: %s", stopped.Status)
	}

	// Stop already-stopped → 400
	rec = doJSON(t, router, http.MethodPost, path+"/stop", nil, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("stop stopped: want 400, got %d %s", rec.Code, rec.Body.String())
	}

	// Reboot while stopped → 400
	rec = doJSON(t, router, http.MethodPost, path+"/reboot", nil, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("reboot stopped: want 400, got %d", rec.Code)
	}

	rec = doJSON(t, router, http.MethodPost, path+"/start", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("restart %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodDelete, path, nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("terminate %d: %s", rec.Code, rec.Body.String())
	}
	var term store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &term)
	if term.Status != store.XEC2StatusTerminated || term.TerminatedAt == nil {
		t.Fatalf("terminated: %+v", term)
	}
}

func TestXEC2CreateValidation(t *testing.T) {
	_, router, tok := setupXEC2App(t)

	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{Name: "Bad_Name", PlanName: "ec2.nano"}, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad name: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{Name: "ok-name", PlanName: "ec2.xlarge"}, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown plan: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{Name: "win-nano", PlanName: "ec2.nano", OSType: "windows"}, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid os: %d %s", rec.Code, rec.Body.String())
	}
}

func TestXEC2QuotaRejection(t *testing.T) {
	app, router, tok := setupXEC2App(t)

	// Fill host budget: large(8) + medium(4) = 12 vCPU.
	for _, tc := range []struct {
		name, plan string
	}{
		{"fill-large", "ec2.large"},
		{"fill-medium", "ec2.medium"},
	} {
		rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
			createXEC2InstanceRequest{Name: tc.name, PlanName: tc.plan}, tok)
		if rec.Code != http.StatusCreated {
			t.Fatalf("seed %s: %d %s", tc.name, rec.Code, rec.Body.String())
		}
		var inst store.XEC2Instance
		_ = json.Unmarshal(rec.Body.Bytes(), &inst)
		if err := app.Store.UpdateXEC2InstanceStatus(inst.ID, store.XEC2StatusRunning); err != nil {
			t.Fatal(err)
		}
	}

	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{Name: "overflow-nano", PlanName: "ec2.nano"}, tok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("quota: want 403, got %d %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["code"] != "xec2_quota_exceeded" {
		t.Fatalf("code: %v", body["code"])
	}
}

func TestXEC2CrossClientHidden(t *testing.T) {
	app, _ := newTestApp(t)
	alice := createTestUserWithRole(t, app, "alice", "senha-alice-ok", store.RoleMember)
	bob := createTestUserWithRole(t, app, "bob", "senha-bob-ok-ok", store.RoleMember)
	router := NewRouter(app)

	for _, tc := range []struct {
		slug string
		uid  uint
	}{
		{"cli-xec2-a", alice.ID},
		{"cli-xec2-b", bob.ID},
	} {
		c := store.Client{Slug: tc.slug, DisplayName: tc.slug, Status: store.ClientStatusActive}
		if err := app.Store.DB.Create(&c).Error; err != nil {
			t.Fatal(err)
		}
		if err := app.Store.DB.Create(&store.ClientMember{
			ClientID: c.ID, UserID: tc.uid, Role: store.ClientMemberOwner,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}

	aliceTok := loginAndGetToken(t, app, router, "alice", "senha-alice-ok")
	bobTok := loginAndGetToken(t, app, router, "bob", "senha-bob-ok-ok")

	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{Name: "alice-vm", PlanName: "ec2.nano"}, aliceTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("alice create: %d %s", rec.Code, rec.Body.String())
	}
	var created store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	path := "/api/v1/xec2/instances/" + strconv.FormatUint(uint64(created.ID), 10)
	rec = doJSON(t, router, http.MethodGet, path, nil, bobTok)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("bob get: want 404, got %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodDelete, path, nil, bobTok)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("bob delete: want 404, got %d", rec.Code)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v1/xec2/instances", nil, bobTok)
	var list struct {
		Items []store.XEC2Instance `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Items) != 0 {
		t.Fatalf("bob list leaked: %+v", list.Items)
	}
}

func TestXEC2StartAlreadyRunning(t *testing.T) {
	_, router, tok := setupXEC2App(t)
	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{Name: "run-once", PlanName: "ec2.micro"}, tok)
	var created store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	path := fmt.Sprintf("/api/v1/xec2/instances/%d", created.ID)

	rec = doJSON(t, router, http.MethodPost, path+"/start", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("start %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, path+"/start", nil, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("start running: want 400, got %d %s", rec.Code, rec.Body.String())
	}
}

func TestXEC2GetInvalidID(t *testing.T) {
	_, router, tok := setupXEC2App(t)
	rec := doJSON(t, router, http.MethodGet, "/api/v1/xec2/instances/abc", nil, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodGet, "/api/v1/xec2/instances/99999", nil, tok)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("want 404, got %d", rec.Code)
	}
}
