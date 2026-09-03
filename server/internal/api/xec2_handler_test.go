package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/provision"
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
	if created.ID == 0 || created.Status != store.XEC2StatusRunning || created.VCPU != 1 {
		t.Fatalf("created (expect running after provision): %+v", created)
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
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("start running: want 400, got %d %s", rec.Code, rec.Body.String())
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
	var restarted store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &restarted)
	if restarted.Status != store.XEC2StatusRunning {
		t.Fatalf("after restart: %s", restarted.Status)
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

func TestXEC2CreateProvisionFailureMarksError(t *testing.T) {
	app, router, tok := setupXEC2App(t)
	fail := &provision.FakeRunner{
		FailVirsh: map[string]error{"version": fmt.Errorf("virsh: executable file not found")},
	}
	app.XEC2 = provision.NewXEC2Driver(fail)

	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{Name: "no-kvm", PlanName: "ec2.nano", OSType: "linux"}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d: %s", rec.Code, rec.Body.String())
	}
	var created store.XEC2Instance
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Status != store.XEC2StatusError {
		t.Fatalf("want error status, got %s", created.Status)
	}
	if created.StatusMessage == "" || !strings.Contains(created.StatusMessage, "libvirt/virsh") {
		t.Fatalf("status_message: %q", created.StatusMessage)
	}

	path := "/api/v1/xec2/instances/" + strconv.FormatUint(uint64(created.ID), 10)
	rec = doJSON(t, router, http.MethodPost, path+"/start", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("start retry %d: %s", rec.Code, rec.Body.String())
	}
	var again store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &again)
	if again.Status != store.XEC2StatusError {
		t.Fatalf("retry want error, got %s", again.Status)
	}
}

func TestXEC2ReconcilePendingMarksError(t *testing.T) {
	app, _ := newTestApp(t)
	user := createTestUser(t, app, "admin", "senha-admin-ok")
	client, err := store.ResolveClientForUser(app.Store.DB, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	inst := &store.XEC2Instance{
		ClientID: client.ID, Name: "orphan-01", PlanName: "ec2.nano", OSType: "linux",
		Status: store.XEC2StatusPending,
	}
	if err := app.Store.CreateXEC2Instance(inst); err != nil {
		t.Fatal(err)
	}
	fail := &provision.FakeRunner{
		FailVirsh:  map[string]error{"version": fmt.Errorf("virsh missing")},
		ExistPaths: map[string]bool{},
	}
	app.XEC2 = provision.NewXEC2Driver(fail)
	if err := app.ReconcileXEC2Pending(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err := app.Store.GetXEC2Instance(inst.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != store.XEC2StatusError || got.StatusMessage == "" {
		t.Fatalf("reconcile: %+v", got)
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
		if inst.Status != store.XEC2StatusRunning {
			if err := app.Store.UpdateXEC2InstanceStatus(inst.ID, store.XEC2StatusRunning); err != nil {
				t.Fatal(err)
			}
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
	if created.Status != store.XEC2StatusRunning {
		t.Fatalf("create should provision to running, got %s", created.Status)
	}
	path := fmt.Sprintf("/api/v1/xec2/instances/%d", created.ID)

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

func TestXEC2MetadataAndUserData(t *testing.T) {
	app, router, tok := setupXEC2App(t)

	userData := "#cloud-config\nhostname: meta-vm\n"
	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{
			Name: "meta-vm", PlanName: "ec2.nano", OSType: "linux",
			Hostname: "meta-vm.local", UserData: userData,
		}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d: %s", rec.Code, rec.Body.String())
	}
	var created store.XEC2Instance
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if err := app.Store.DB.Model(&store.XEC2Instance{}).Where("id = ?", created.ID).Updates(map[string]any{
		"private_ip":    "10.66.66.50",
		"public_domain": "meta.example.com",
		"vpn_domain":    "meta-vm.corp.ihuull.com",
		"status":        store.XEC2StatusRunning,
	}).Error; err != nil {
		t.Fatal(err)
	}

	base := fmt.Sprintf("/api/v1/xec2/instances/%d", created.ID)
	rec = doJSON(t, router, http.MethodGet, base+"/metadata", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("metadata %d: %s", rec.Code, rec.Body.String())
	}
	var meta map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &meta); err != nil {
		t.Fatal(err)
	}
	if meta["instance_id"] != strconv.FormatUint(uint64(created.ID), 10) {
		t.Fatalf("instance_id: %v", meta["instance_id"])
	}
	if meta["hostname"] != "meta-vm.local" {
		t.Fatalf("hostname: %v", meta["hostname"])
	}
	if meta["plan"] != "ec2.nano" {
		t.Fatalf("plan: %v", meta["plan"])
	}
	if meta["vcpu"] != float64(1) || meta["memory_mb"] != float64(1024) || meta["disk_gb"] != float64(20) {
		t.Fatalf("resources: %+v", meta)
	}
	if meta["os_type"] != "linux" || meta["status"] != store.XEC2StatusRunning {
		t.Fatalf("os/status: %+v", meta)
	}
	if meta["private_ip"] != "10.66.66.50" || meta["public_domain"] != "meta.example.com" {
		t.Fatalf("network: %+v", meta)
	}
	if meta["vpn_domain"] != "meta-vm.corp.ihuull.com" {
		t.Fatalf("vpn_domain: %v", meta["vpn_domain"])
	}
	if _, ok := meta["created_at"].(string); !ok || meta["created_at"] == "" {
		t.Fatalf("created_at: %v", meta["created_at"])
	}

	rec = doJSON(t, router, http.MethodGet, base+"/user-data", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("user-data %d: %s", rec.Code, rec.Body.String())
	}
	var ud map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &ud); err != nil {
		t.Fatal(err)
	}
	if ud["user_data"] != userData || ud["encoding"] != "plain" {
		t.Fatalf("user-data body: %+v", ud)
	}

	rec = doJSON(t, router, http.MethodGet, base+"/metadata", nil, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("metadata unauth: want 401, got %d", rec.Code)
	}
}

func TestXEC2ListImages(t *testing.T) {
	_, router, tok := setupXEC2App(t)
	rec := doJSON(t, router, http.MethodGet, "/api/v1/xec2/images", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("images %d: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Items []store.XEC2Image `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Items) < 8 {
		t.Fatalf("want ≥8 images, got %d", len(body.Items))
	}
	if body.Items[0].ImageID != store.XEC2ImageUbuntu2404 {
		t.Fatalf("first image: %+v", body.Items[0])
	}
	var win *store.XEC2Image
	for i := range body.Items {
		if body.Items[i].ImageID == store.XEC2ImageWin2022 {
			win = &body.Items[i]
			break
		}
	}
	if win == nil || win.MinRAMMB != 4096 {
		t.Fatalf("windows: %+v", win)
	}
}

func TestXEC2CreateWithImageValidation(t *testing.T) {
	_, router, tok := setupXEC2App(t)

	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{Name: "win-nano", PlanName: "ec2.nano", ImageID: store.XEC2ImageWin2022}, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("windows on nano: want 400, got %d %s", rec.Code, rec.Body.String())
	}
	var errBody map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &errBody)
	if errBody["code"] != "xec2_image_plan_too_small" {
		t.Fatalf("code: %v", errBody["code"])
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{Name: "ubu-ok", PlanName: "ec2.micro", ImageID: store.XEC2ImageUbuntu2404}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("ubuntu create: %d %s", rec.Code, rec.Body.String())
	}
	var created store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.ImageID != store.XEC2ImageUbuntu2404 || created.OSType != store.XEC2OSLinux {
		t.Fatalf("created: %+v", created)
	}
}

func TestXEC2SecurityGroupsAndKeyPairs(t *testing.T) {
	_, router, tok := setupXEC2App(t)

	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/security-groups",
		createXEC2SecurityGroupRequest{Name: "default", Description: "deny all"}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create sg: %d %s", rec.Code, rec.Body.String())
	}
	var sg store.XEC2SecurityGroup
	_ = json.Unmarshal(rec.Body.Bytes(), &sg)
	if sg.ID == 0 {
		t.Fatal("sg id")
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v1/xec2/security-groups", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list sg: %d", rec.Code)
	}

	// RDP public denied
	rec = doJSON(t, router, http.MethodPost,
		fmt.Sprintf("/api/v1/xec2/security-groups/%d/rules", sg.ID),
		addXEC2SecurityRuleRequest{
			Direction: "ingress", Protocol: "tcp",
			PortRangeMin: 3389, PortRangeMax: 3389, CIDR: "0.0.0.0/0",
		}, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("rdp public: want 400, got %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost,
		fmt.Sprintf("/api/v1/xec2/security-groups/%d/rules", sg.ID),
		addXEC2SecurityRuleRequest{
			Direction: "ingress", Protocol: "tcp",
			PortRangeMin: 3389, PortRangeMax: 3389, CIDR: store.XEC2VPNIngressCIDR,
			Description: "RDP VPN",
		}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("rdp vpn: %d %s", rec.Code, rec.Body.String())
	}

	pub := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILTYoGsWEHYK4VLPmEChWGOybBFUiOkQ4LIvw5gTf0II xec2-test"
	rec = doJSON(t, router, http.MethodPost, "/api/v1/xec2/key-pairs",
		createXEC2KeyPairRequest{Name: "dev", PublicKey: pub}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("keypair: %d %s", rec.Code, rec.Body.String())
	}
	var kp store.XEC2KeyPair
	_ = json.Unmarshal(rec.Body.Bytes(), &kp)
	if kp.Fingerprint == "" || kp.Name != "dev" {
		t.Fatalf("kp: %+v", kp)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v1/xec2/key-pairs", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list kp: %d", rec.Code)
	}
	var kpList struct {
		Items []store.XEC2KeyPair `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &kpList)
	if len(kpList.Items) != 1 {
		t.Fatalf("kp list: %+v", kpList.Items)
	}
}

func TestXEC2AttachDetachDomain(t *testing.T) {
	_, router, tok := setupXEC2App(t)

	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{Name: "dns-vm", PlanName: "ec2.nano"}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	base := fmt.Sprintf("/api/v1/xec2/instances/%d/domains", created.ID)

	rec = doJSON(t, router, http.MethodPost, base+"/attach",
		attachXEC2DomainRequest{Visibility: "public", Domain: "VM1.Client.COM"}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("attach public: %d %s", rec.Code, rec.Body.String())
	}
	var withPublic store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &withPublic)
	if withPublic.PublicDomain != "vm1.client.com" {
		t.Fatalf("public domain: %+v", withPublic)
	}

	rec = doJSON(t, router, http.MethodPost, base+"/attach",
		attachXEC2DomainRequest{Visibility: "vpn", Domain: "dns-vm.corp.ihuull.com"}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("attach vpn: %d %s", rec.Code, rec.Body.String())
	}
	var withVPN store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &withVPN)
	if withVPN.VPNDomain != "dns-vm.corp.ihuull.com" || withVPN.PublicDomain != "vm1.client.com" {
		t.Fatalf("vpn domain: %+v", withVPN)
	}

	rec = doJSON(t, router, http.MethodPost, base+"/attach",
		attachXEC2DomainRequest{Visibility: "public", Domain: "vm.corp"}, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("public .corp: want 400, got %d %s", rec.Code, rec.Body.String())
	}

	// Second instance cannot steal the domain.
	rec = doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{Name: "dns-vm-2", PlanName: "ec2.nano"}, tok)
	var other store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &other)
	rec = doJSON(t, router, http.MethodPost,
		fmt.Sprintf("/api/v1/xec2/instances/%d/domains/attach", other.ID),
		attachXEC2DomainRequest{Visibility: "public", Domain: "vm1.client.com"}, tok)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate: want 409, got %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, base+"/detach",
		detachXEC2DomainRequest{Visibility: "public"}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("detach public: %d %s", rec.Code, rec.Body.String())
	}
	var detached store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &detached)
	if detached.PublicDomain != "" || detached.VPNDomain != "dns-vm.corp.ihuull.com" {
		t.Fatalf("after detach public: %+v", detached)
	}

	rec = doJSON(t, router, http.MethodPost, base+"/detach",
		detachXEC2DomainRequest{Visibility: "vpn"}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("detach vpn: %d %s", rec.Code, rec.Body.String())
	}
	var detachedVPN store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &detachedVPN)
	if detachedVPN.VPNDomain != "" {
		t.Fatalf("after detach vpn: %+v", detachedVPN)
	}
}

func TestXEC2LaunchP3CreateInstance(t *testing.T) {
	_, router, tok := setupXEC2App(t)

	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/security-groups",
		createXEC2SecurityGroupRequest{Name: "launch-sg", Description: "wizard"}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create sg: %d %s", rec.Code, rec.Body.String())
	}
	var sg store.XEC2SecurityGroup
	_ = json.Unmarshal(rec.Body.Bytes(), &sg)

	disk := 30
	rec = doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{
			Name:            "p3-launch",
			PlanName:        "ec2.micro",
			OSType:          "linux",
			ImageID:         store.XEC2ImageUbuntu2404,
			SecurityGroupID: &sg.ID,
			DiskGB:          &disk,
			Tags:            map[string]string{"Name": "p3-launch", "env": "test"},
		}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create with sg/disk/tags: %d %s", rec.Code, rec.Body.String())
	}
	var body map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["disk_gb"] != float64(30) {
		t.Fatalf("disk_gb: %+v", body["disk_gb"])
	}
	if body["security_group_id"] != float64(sg.ID) {
		t.Fatalf("security_group_id: %+v", body["security_group_id"])
	}
	tags, _ := body["tags"].(map[string]any)
	if tags["env"] != "test" {
		t.Fatalf("tags: %+v", body["tags"])
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/xec2/key-pairs",
		createXEC2KeyPairRequest{Name: "gen-key", KeyType: "ed25519", Format: "pem"}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("generate key: %d %s", rec.Code, rec.Body.String())
	}
	var kpBody map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &kpBody)
	if kpBody["private_key"] == nil || kpBody["private_key"] == "" {
		t.Fatal("expected one-shot private_key in create response")
	}
}

func TestXEC2LaunchP3InvalidDisk(t *testing.T) {
	_, router, tok := setupXEC2App(t)
	tooBig := 999
	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{
			Name:     "bad-disk",
			PlanName: "ec2.micro",
			DiskGB:   &tooBig,
		}, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400 for disk > plan, got %d %s", rec.Code, rec.Body.String())
	}
}


func TestXEC2AttachSecurityGroupAppliesNft(t *testing.T) {
	fp := &fakeUserProvisioner{}
	app, _ := withProvisioner(t, fp)
	createTestUser(t, app, "admin", "senha-admin-ok")
	router := NewRouter(app)
	tok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")

	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/security-groups",
		createXEC2SecurityGroupRequest{Name: "web"}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("sg: %d %s", rec.Code, rec.Body.String())
	}
	var sg store.XEC2SecurityGroup
	_ = json.Unmarshal(rec.Body.Bytes(), &sg)

	rec = doJSON(t, router, http.MethodPost,
		fmt.Sprintf("/api/v1/xec2/security-groups/%d/rules", sg.ID),
		addXEC2SecurityRuleRequest{
			Direction: "ingress", Protocol: "tcp",
			PortRangeMin: 22, PortRangeMax: 22, CIDR: "10.66.0.0/16",
		}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("rule: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{Name: "sg-guest", PlanName: "ec2.nano", SecurityGroupID: &sg.ID}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	res := app.Store.DB.Model(&store.XEC2Instance{}).Where("id = ?", created.ID).Updates(map[string]any{
		"status":            store.XEC2StatusRunning,
		"private_ip":        "10.66.96.50",
		"security_group_id": sg.ID,
	})
	if res.Error != nil || res.RowsAffected != 1 {
		t.Fatalf("seed running: err=%v rows=%d", res.Error, res.RowsAffected)
	}
	got, err := app.Store.ListXEC2InstancesByStatus(store.XEC2StatusRunning)
	if err != nil || len(got) != 1 {
		t.Fatalf("list running: err=%v n=%d", err, len(got))
	}
	if got[0].PrivateIP != "10.66.96.50" {
		t.Fatalf("private_ip after seed: %+v", got[0])
	}

	fp.calls = nil
	rec = doJSON(t, router, http.MethodPost,
		fmt.Sprintf("/api/v1/xec2/instances/%d/security-group", created.ID),
		attachXEC2SecurityGroupRequest{SecurityGroupID: &sg.ID}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("attach: %d %s", rec.Code, rec.Body.String())
	}

	found := false
	for _, c := range fp.calls {
		if strings.HasPrefix(c, "ApplyXEC2SG(") {
			found = true
			if !strings.Contains(c, "10.66.96.50") || !strings.Contains(c, "10.66.0.0/16") {
				t.Fatalf("payload missing guest/rule: %s", c)
			}
			break
		}
	}
	if !found {
		t.Fatalf("ApplyXEC2SG not called; calls=%v", fp.calls)
	}
}
