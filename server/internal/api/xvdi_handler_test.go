package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func setupXVDIApp(t *testing.T) (*App, http.Handler, string) {
	t.Helper()
	app, _ := newTestApp(t)
	createTestUser(t, app, "admin", "senha-admin-ok")
	router := NewRouter(app)
	tok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")
	return app, router, tok
}

func TestXVDIRequiresAuth(t *testing.T) {
	_, router, _ := setupXVDIApp(t)
	rec := doJSON(t, router, http.MethodGet, "/api/v1/xvdi/workspaces", nil, "")
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("esperado 401, got %d", rec.Code)
	}
}

func TestXVDICreateListConnectLifecycle(t *testing.T) {
	app, router, tok := setupXVDIApp(t)

	rec := doJSON(t, router, http.MethodPost, "/api/v1/xvdi/workspaces",
		createXVDIWorkspaceRequest{Name: "ws-dev", PlanName: "ec2.small"}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d: %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created["name"] != "ws-dev" || created["status"] != store.XEC2StatusRunning {
		t.Fatalf("created: %+v", created)
	}
	if created["image_id"] != store.XEC2ImageXVDIUbuntu2404 {
		t.Fatalf("image: %v", created["image_id"])
	}
	id := int(created["id"].(float64))
	instanceID := int(created["instance_id"].(float64))
	if id == 0 || instanceID == 0 {
		t.Fatalf("ids: %+v", created)
	}

	var inviteCount int64
	if err := app.Store.DB.Model(&store.InviteToken{}).Count(&inviteCount).Error; err != nil || inviteCount < 1 {
		t.Fatalf("enroll invite expected: count=%d err=%v", inviteCount, err)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v1/xvdi/workspaces", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list %d", rec.Code)
	}
	var list struct {
		Items []map[string]any `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	if len(list.Items) != 1 || list.Items[0]["name"] != "ws-dev" {
		t.Fatalf("list: %+v", list.Items)
	}

	path := "/api/v1/xvdi/workspaces/" + strconv.Itoa(id)
	rec = doJSON(t, router, http.MethodGet, path, nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, path+"/connect", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("connect %d: %s", rec.Code, rec.Body.String())
	}
	var conn xvdiConnectInfo
	if err := json.Unmarshal(rec.Body.Bytes(), &conn); err != nil {
		t.Fatal(err)
	}
	if conn.Method != "vnc" || !conn.Available || conn.VNCWSPath == "" {
		t.Fatalf("connect: %+v", conn)
	}
	if !strings.Contains(conn.VNCWSPath, "/vnc/ws") {
		t.Fatalf("vnc path: %s", conn.VNCWSPath)
	}
	if strings.Contains(strings.ToLower(conn.Note), "eth0") || strings.Contains(conn.Note, "0.0.0.0") {
		t.Fatalf("connect must not suggest public bind: %s", conn.Note)
	}

	// XVDI user-data (enroll token) must be redacted on the XEC2 surface.
	rec = doJSON(t, router, http.MethodGet,
		"/api/v1/xec2/instances/"+strconv.Itoa(instanceID)+"/user-data", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("user-data %d: %s", rec.Code, rec.Body.String())
	}
	var ud struct {
		UserData string `json:"user_data"`
		Encoding string `json:"encoding"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &ud)
	if ud.Encoding != "redacted" || ud.UserData != "" {
		t.Fatalf("want redacted empty user-data, got %+v", ud)
	}

	rec = doJSON(t, router, http.MethodPost, path+"/stop", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("stop %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, path+"/start", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("start %d: %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, path+"/reboot", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("reboot %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodDelete, path, nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("terminate %d: %s", rec.Code, rec.Body.String())
	}
	var term map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &term)
	if term["terminated_at"] == nil {
		t.Fatalf("terminated_at expected: %+v", term)
	}
}

func TestXVDIRejectNonGoldenImage(t *testing.T) {
	_, router, tok := setupXVDIApp(t)
	rec := doJSON(t, router, http.MethodPost, "/api/v1/xvdi/workspaces",
		createXVDIWorkspaceRequest{Name: "ws-bad", ImageID: store.XEC2ImageUbuntu2204}, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "xvdi_invalid_image") {
		t.Fatalf("code: %s", rec.Body.String())
	}
}

func TestXVDIGateDeniesMemberWithoutEntitlement(t *testing.T) {
	app, _ := newTestApp(t)
	createTestUserWithRole(t, app, "member1", "senha-member-ok", store.RoleMember)
	// Strip xvdi from the internal plan so the member is not entitled.
	var plan store.Plan
	if err := app.Store.DB.Where("slug = ?", store.InternalPlanSlug).First(&plan).Error; err != nil {
		t.Fatal(err)
	}
	stripped := make([]store.Entitlement, 0, len(plan.Entitlements))
	for _, e := range plan.Entitlements {
		if e.Product != store.EntitlementXVDI {
			stripped = append(stripped, e)
		}
	}
	plan.Entitlements = stripped
	if err := app.Store.DB.Save(&plan).Error; err != nil {
		t.Fatal(err)
	}
	router := NewRouter(app)
	tok := loginAndGetToken(t, app, router, "member1", "senha-member-ok")
	rec := doJSON(t, router, http.MethodGet, "/api/v1/xvdi/workspaces", nil, tok)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403, got %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "xvdi_not_entitled") {
		t.Fatalf("code: %s", rec.Body.String())
	}
}

func TestXVDIMemberWithEntitlementCanList(t *testing.T) {
	app, _ := newTestApp(t)
	createTestUserWithRole(t, app, "dev1", "senha-dev-ok", store.RoleMember)
	router := NewRouter(app)
	tok := loginAndGetToken(t, app, router, "dev1", "senha-dev-ok")
	rec := doJSON(t, router, http.MethodGet, "/api/v1/xvdi/workspaces", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("want 200 (internal plan has xvdi), got %d %s", rec.Code, rec.Body.String())
	}
}

func TestXVDIEnrollUserDataSafe(t *testing.T) {
	ud, err := xvdiEnrollUserData("https://xvpn.ihuull.com", "XVPN-ABCD-EFGH")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ud, "/etc/xvpn-enroll/invite") || !strings.Contains(ud, "XVPN-ABCD-EFGH") {
		t.Fatalf("invite missing: %s", ud)
	}
	if !strings.Contains(ud, "xvdi-enroll.service") {
		t.Fatal("runcmd enroll missing")
	}
	if _, err := xvdiEnrollUserData("https://x.com\n evil", "tok"); err == nil {
		t.Fatal("newline must be rejected")
	}
	if _, err := xvdiEnrollUserData("https://x.com", `tok"break`); err == nil {
		t.Fatal("quote must be rejected")
	}
}

func TestXVDIOwnerIsolation(t *testing.T) {
	app, _ := newTestApp(t)
	createTestUser(t, app, "admin", "senha-admin-ok")
	owner := createTestUserWithRole(t, app, "owner1", "senha-owner-ok", store.RoleMember)
	other := createTestUserWithRole(t, app, "other1", "senha-other-ok", store.RoleMember)
	router := NewRouter(app)
	adminTok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")

	rec := doJSON(t, router, http.MethodPost, "/api/v1/xvdi/workspaces",
		createXVDIWorkspaceRequest{Name: "ws-own", OwnerUserID: owner.ID}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d: %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	id := int(created["id"].(float64))
	if int(created["owner_user_id"].(float64)) != int(owner.ID) {
		t.Fatalf("owner: %+v", created)
	}

	otherTok := loginAndGetToken(t, app, router, "other1", "senha-other-ok")
	rec = doJSON(t, router, http.MethodGet, "/api/v1/xvdi/workspaces/"+strconv.Itoa(id), nil, otherTok)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-owner get want 404, got %d %s", rec.Code, rec.Body.String())
	}
	_ = other
}

// A consola de uma estação XVDI pertence ao dono. As consolas do XEC2 são
// escopadas ao cliente, o que deixaria um co-membro abrir o VNC do desktop de
// outro utilizador enumerando ids de instância — a estação é pessoal (#175).
func TestXVDIConsoleAllowedOwnerOnly(t *testing.T) {
	app, _ := newTestApp(t)
	admin := createTestUser(t, app, "admin", "senha-admin-ok")
	owner := createTestUserWithRole(t, app, "owner2", "senha-owner-ok", store.RoleMember)
	other := createTestUserWithRole(t, app, "other2", "senha-other-ok", store.RoleMember)
	router := NewRouter(app)
	adminTok := loginAndGetToken(t, app, router, "admin", "senha-admin-ok")

	rec := doJSON(t, router, http.MethodPost, "/api/v1/xvdi/workspaces",
		createXVDIWorkspaceRequest{Name: "ws-console", OwnerUserID: owner.ID}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d: %s", rec.Code, rec.Body.String())
	}
	var created map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	inst, err := app.Store.GetXEC2Instance(uint(created["instance_id"].(float64)))
	if err != nil {
		t.Fatal(err)
	}

	if !app.xvdiConsoleAllowed(owner, inst) {
		t.Fatal("dono deve abrir a consola da própria estação")
	}
	if app.xvdiConsoleAllowed(other, inst) {
		t.Fatal("co-membro não deve abrir a consola da estação de outro")
	}
	if !app.xvdiConsoleAllowed(admin, inst) {
		t.Fatal("operador deve abrir a consola de qualquer estação")
	}

	// Instância comum do XEC2 mantém o escopo de cliente (sem regressão).
	plain := &store.XEC2Instance{ImageID: store.XEC2ImageUbuntu2404Desktop}
	if !app.xvdiConsoleAllowed(other, plain) {
		t.Fatal("instância não-XVDI deve manter o escopo de cliente do XEC2")
	}
}
