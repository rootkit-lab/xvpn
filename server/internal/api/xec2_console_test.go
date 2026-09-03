package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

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
