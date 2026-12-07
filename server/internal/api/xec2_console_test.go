package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/rootkit-lab/xvpn/server/internal/auth"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestXEC2ConsoleAndReplaceKey(t *testing.T) {
	app, router, tok := setupXEC2App(t)

	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{
			Name: "test-alpine", PlanName: "ec2.nano", OSType: "linux",
			ImageID: store.XEC2ImageAlpine,
		}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d: %s", rec.Code, rec.Body.String())
	}
	var created store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	if created.Status != store.XEC2StatusRunning {
		t.Fatalf("status: %+v", created)
	}
	base := "/api/v1/xec2/instances/" + strconv.FormatUint(uint64(created.ID), 10)

	rec = doJSON(t, router, http.MethodGet, base+"/console", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("console %d: %s", rec.Code, rec.Body.String())
	}
	var info map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &info)
	if info["serial"] != true {
		t.Fatalf("serial expected: %+v", info)
	}
	if info["has_key_pair"] != false {
		t.Fatalf("no key at launch: %+v", info)
	}

	client, err := store.ResolveClientForUser(app.Store.DB, 0)
	_ = client
	_ = err
	// Create key pair for tenant of admin user
	rec = doJSON(t, router, http.MethodPost, "/api/v1/xec2/key-pairs", map[string]string{
		"name":       "recover",
		"public_key": "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILTYoGsWEHYK4VLPmEChWGOybBFUiOkQ4LIvw5gTf0II xec2-test",
	}, tok)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("create key %d: %s", rec.Code, rec.Body.String())
	}
	var kp store.XEC2KeyPair
	_ = json.Unmarshal(rec.Body.Bytes(), &kp)
	if kp.ID == 0 {
		t.Fatalf("kp: %+v body=%s", kp, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, base+"/replace-key",
		map[string]any{"ssh_key_id": kp.ID, "stop_if_running": true}, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("replace-key %d: %s", rec.Code, rec.Body.String())
	}
	var body struct {
		Injected bool               `json:"injected"`
		SSHUser  string             `json:"ssh_user"`
		Instance store.XEC2Instance `json:"instance"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if !body.Injected || body.SSHUser != "alpine" {
		t.Fatalf("inject result: %+v", body)
	}
	if body.Instance.SSHKeyID == nil || *body.Instance.SSHKeyID != kp.ID {
		t.Fatalf("ssh_key_id not set: %+v", body.Instance)
	}
}

func TestXEC2ReplaceKeyRejectsRouterOS(t *testing.T) {
	_, router, tok := setupXEC2App(t)
	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{Name: "ros-reject", PlanName: "ec2.micro", OSType: "linux", ImageID: store.XEC2ImageRouterOS}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create %d: %s", rec.Code, rec.Body.String())
	}
	var created store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	base := "/api/v1/xec2/instances/" + strconv.FormatUint(uint64(created.ID), 10)
	rec = doJSON(t, router, http.MethodPost, "/api/v1/xec2/key-pairs", map[string]string{
		"name": "ros-key", "public_key": "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILTYoGsWEHYK4VLPmEChWGOybBFUiOkQ4LIvw5gTf0II xec2-test",
	}, tok)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("create key %d: %s", rec.Code, rec.Body.String())
	}
	var kp store.XEC2KeyPair
	_ = json.Unmarshal(rec.Body.Bytes(), &kp)
	rec = doJSON(t, router, http.MethodPost, base+"/replace-key", map[string]any{"ssh_key_id": kp.ID, "stop_if_running": true}, tok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
	var errBody map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &errBody)
	if errBody["code"] != "xec2_routeros_no_ssh_inject" {
		t.Fatalf("%+v", errBody)
	}
	rec = doJSON(t, router, http.MethodGet, base+"/console", nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("console %d: %s", rec.Code, rec.Body.String())
	}
	var info map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &info)
	if info["connect_mode"] != "routeros" {
		t.Fatalf("%+v", info)
	}
}

func TestHandleGetWSToken_CookieSession(t *testing.T) {
	app, _ := newTestApp(t)
	createTestUser(t, app, "alice", "senha-forte-123")
	router := NewRouter(app)
	loginRec := doJSONHost(t, router, http.MethodPost, "/api/auth/login",
		loginRequest{Username: "alice", Password: "senha-forte-123", Audience: "xportal"}, "", "xauth.ihuull.com")
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login %d: %s", loginRec.Code, loginRec.Body.String())
	}
	var resp loginResponse
	_ = json.Unmarshal(loginRec.Body.Bytes(), &resp)

	req := httptest.NewRequest(http.MethodGet, "/api/auth/ws-token", nil)
	req.Host = "corp.ihuull.com"
	req.AddCookie(&http.Cookie{Name: auth.SessionCookieName, Value: resp.Token})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("ws-token %d: %s", rec.Code, rec.Body.String())
	}
}

func TestXEC2ConsoleWS_RejectsPublicHost(t *testing.T) {
	_, router, tok := setupXEC2App(t)
	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{Name: "ws-host-test", PlanName: "ec2.nano", OSType: "linux", ImageID: store.XEC2ImageAlpine}, tok)
	var created store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/xec2/instances/"+strconv.FormatUint(uint64(created.ID), 10)+"/console/ws", nil)
	req.Host = "xportal.ihuull.com"
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("public host should 403, got %d", rec.Code)
	}
}

func TestXEC2ConsoleWS_AuthViaCookie(t *testing.T) {
	_, router, tok := setupXEC2App(t)
	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{Name: "ws-cookie-test", PlanName: "ec2.nano", OSType: "linux", ImageID: store.XEC2ImageAlpine}, tok)
	var created store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/xec2/instances/" + strconv.FormatUint(uint64(created.ID), 10) + "/console/ws"
	header := http.Header{}
	header.Set("Cookie", auth.SessionCookieName+"="+tok)
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	_ = conn.WriteJSON(map[string]string{"type": "auth"})
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, raw, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var msg map[string]string
	_ = json.Unmarshal(raw, &msg)
	if msg["type"] == "error" && msg["payload"] == "auth inválido" {
		t.Fatalf("cookie auth failed: %s", raw)
	}
}

func TestXEC2ConsoleWS_StaleFrameTokenFallsBackToCookie(t *testing.T) {
	_, router, tok := setupXEC2App(t)
	rec := doJSON(t, router, http.MethodPost, "/api/v1/xec2/instances",
		createXEC2InstanceRequest{Name: "ws-stale-frame", PlanName: "ec2.nano", OSType: "linux", ImageID: store.XEC2ImageAlpine}, tok)
	var created store.XEC2Instance
	_ = json.Unmarshal(rec.Body.Bytes(), &created)
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/xec2/instances/" + strconv.FormatUint(uint64(created.ID), 10) + "/console/ws"
	header := http.Header{}
	header.Set("Cookie", auth.SessionCookieName+"="+tok)
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, header)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	stale := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1aWQiOjF9.sig"
	_ = conn.WriteJSON(map[string]string{"type": "auth", "token": stale})
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, raw, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	var msg map[string]string
	_ = json.Unmarshal(raw, &msg)
	if msg["type"] == "error" {
		t.Fatalf("stale frame should fall back to cookie, got: %s", raw)
	}
}
