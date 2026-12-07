package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestNetworksSeedAndCreateCustom(t *testing.T) {
	app, _ := withProvisioner(t, &fakeUserProvisioner{})
	router := NewRouter(app)
	admin := createTestUserWithRole(t, app, "netadmin", "senha-admin-123", store.RoleSuperAdmin)
	token := loginAndGetToken(t, app, router, admin.Username, "senha-admin-123")

	rec := doJSON(t, router, http.MethodGet, "/api/networks", nil, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	var listed struct {
		Items []overlayNetworkJSON `json:"items"`
		Rules []networkRuleJSON    `json:"rules"`
		Pool  string               `json:"pool"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	// Seed: infra + users + cli-legacy (/26); rules users→infra (4) + client (3 + ops).
	if listed.Pool != store.UsersPoolCIDR || len(listed.Items) != 3 || len(listed.Rules) != 8 {
		t.Fatalf("seed: %+v", listed)
	}
	var hasLegacy bool
	for _, n := range listed.Items {
		if n.Slug == "cli-legacy" && n.CIDR == "10.66.81.0/26" {
			hasLegacy = true
		}
	}
	if !hasLegacy {
		t.Fatalf("seed sem cli-legacy /26: %+v", listed.Items)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/networks", createNetworkRequest{
		Slug: "lab", Name: "Lab", CorpAccess: true,
	}, token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created overlayNetworkJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	// /24 custom skips 10.66.81.0 (overlaps cli-legacy /26).
	if created.CIDR != "10.66.82.0/24" || created.Kind != store.NetworkKindCustom {
		t.Fatalf("custom: %+v", created)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/networks", createNetworkRequest{
		Slug: "bad", CIDR: "10.10.1.0/24",
	}, token)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("10.10 deveria 400, obtido %d", rec.Code)
	}
}

func TestNetworksMemberAndRule(t *testing.T) {
	app, _ := withProvisioner(t, &fakeUserProvisioner{})
	router := NewRouter(app)
	admin := createTestUserWithRole(t, app, "netadmin", "senha-admin-123", store.RoleSuperAdmin)
	member := createTestUserWithRole(t, app, "alice", "senha-alice-123", store.RoleMember)
	token := loginAndGetToken(t, app, router, admin.Username, "senha-admin-123")

	rec := doJSON(t, router, http.MethodPost, "/api/networks", createNetworkRequest{Slug: "lab"}, token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var net overlayNetworkJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &net)

	path := "/api/networks/" + strconv.FormatUint(uint64(net.ID), 10) + "/members"
	rec = doJSON(t, router, http.MethodPost, path, createMemberRequest{
		SubjectKind: store.NetworkSubjectUser, SubjectID: member.ID,
	}, token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("member: %d %s", rec.Code, rec.Body.String())
	}

	users, _ := store.NetworkByKind(app.Store.DB, store.NetworkKindUsers)
	rec = doJSON(t, router, http.MethodPost, "/api/networks/rules", createRuleRequest{
		Slug: "lab-in", SrcNetworkID: users.ID, DstNetworkID: net.ID, Action: "allow", Proto: "tcp", Ports: "22",
	}, token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("rule: %d %s", rec.Code, rec.Body.String())
	}
}

func TestDeviceEnrollUsesUsersNotInfra(t *testing.T) {
	app, _ := newTestApp(t)
	admin := createTestUser(t, app, "admin", "senha-admin-123")
	invite := createTestInvite(t, app, admin.ID)
	router := NewRouter(app)
	rec := doJSON(t, router, http.MethodPost, "/api/devices/enroll", enrollRequest{
		InviteToken: invite, PublicKey: testPublicKey, DeviceName: "note",
	}, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("enroll: %d %s", rec.Code, rec.Body.String())
	}
	var resp enrollResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if !strings.HasPrefix(resp.AssignedIP, "10.66.80.") {
		t.Fatalf("device deve nascer em users: %s", resp.AssignedIP)
	}
	var d store.Device
	if err := app.Store.DB.First(&d).Error; err != nil {
		t.Fatal(err)
	}
	users, _ := store.NetworkByKind(app.Store.DB, store.NetworkKindUsers)
	if d.NetworkID != users.ID {
		t.Fatalf("network_id=%d want %d", d.NetworkID, users.ID)
	}
}

func TestAdminWithoutCoreCannotCreateNetwork(t *testing.T) {
	f := setupScopedAdmin(t, []store.Product{store.ProductMarketplace})
	rec := doJSON(t, f.router, http.MethodPost, "/api/networks", createNetworkRequest{Slug: "lab"}, f.token)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("esperado 403, obtido %d %s", rec.Code, rec.Body.String())
	}
}

func TestXhubIAM_SystemRuleImmutableAndCrossClient(t *testing.T) {
	app, _ := withProvisioner(t, &fakeUserProvisioner{})
	router := NewRouter(app)
	hubAdmin := createTestUserWithRole(t, app, "hubop", "senha-admin-123", store.RoleAdmin)
	_ = app.Store.DB.Model(&hubAdmin).Select("Products").Updates(store.User{Products: []store.Product{store.ProductHub}}).Error
	hubTok := loginAndGetToken(t, app, router, hubAdmin.Username, "senha-admin-123")
	super := createTestUserWithRole(t, app, "boss", "senha-boss-123", store.RoleSuperAdmin)
	superTok := loginAndGetToken(t, app, router, super.Username, "senha-boss-123")
	member := createTestUserWithRole(t, app, "mem", "senha-mem-123", store.RoleMember)
	memTok := loginAndGetToken(t, app, router, member.Username, "senha-mem-123")

	rec := doJSON(t, router, http.MethodPost, "/api/networks", createNetworkRequest{Slug: "lab-iam"}, memTok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("member create: %d %s", rec.Code, rec.Body.String())
	}

	var sysRule store.NetworkRule
	if err := app.Store.DB.Where("system = ?", true).First(&sysRule).Error; err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodDelete, "/api/networks/rules/"+strconv.FormatUint(uint64(sysRule.ID), 10), nil, hubTok)
	if rec.Code != http.StatusConflict {
		t.Fatalf("system rule delete: %d %s", rec.Code, rec.Body.String())
	}

	c1 := store.Client{Slug: "iam-a", DisplayName: "A", Status: store.ClientStatusActive}
	c2 := store.Client{Slug: "iam-b", DisplayName: "B", Status: store.ClientStatusActive}
	_ = app.Store.DB.Create(&c1).Error
	_ = app.Store.DB.Create(&c2).Error
	n1, err := store.EnsureClientOverlayNetwork(app.Store.DB, &c1)
	if err != nil {
		t.Fatal(err)
	}
	n2, err := store.EnsureClientOverlayNetwork(app.Store.DB, &c2)
	if err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/networks/rules", createRuleRequest{
		Slug: "xcli-deny", SrcNetworkID: n1.ID, DstNetworkID: n2.ID, Action: "allow", Proto: "tcp", Ports: "443",
	}, hubTok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("hub cross-client: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/networks/rules", createRuleRequest{
		Slug: "xcli-ok", SrcNetworkID: n1.ID, DstNetworkID: n2.ID, Action: "allow", Proto: "tcp", Ports: "443",
	}, superTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("super cross-client: %d %s", rec.Code, rec.Body.String())
	}
}
