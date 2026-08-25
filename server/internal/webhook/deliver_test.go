package webhook

import (
	"crypto/hmac"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/store"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestSignBodyAndVerify(t *testing.T) {
	body := []byte(`{"event":"push"}`)
	sig := SignBody("s3cret", body)
	if !VerifySignature("s3cret", sig, body) {
		t.Fatal("verify failed")
	}
	if VerifySignature("other", sig, body) {
		t.Fatal("wrong secret should fail")
	}
	if !hmac.Equal([]byte(sig[:7]), []byte("sha256=")) {
		t.Fatalf("prefix: %s", sig)
	}
}

func TestDispatchDeliversWithSignature(t *testing.T) {
	store.WebhookAllowLoopback = true
	t.Cleanup(func() { store.WebhookAllowLoopback = false })

	var gotSig, gotEvent, gotDelivery string
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		gotEvent = r.Header.Get("X-XGIT-Event")
		gotDelivery = r.Header.Get("X-XGIT-Delivery")
		gotSig = r.Header.Get("X-XGIT-Signature")
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["event"] != "push" {
			t.Errorf("body event=%v", body["event"])
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`ok`))
	}))
	defer srv.Close()

	db, err := gorm.Open(sqlite.Open("file:webhook_deliver?mode=memory&cache=shared"), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&store.ProjectWebhook{}, &store.WebhookDelivery{}); err != nil {
		t.Fatal(err)
	}
	hook := store.ProjectWebhook{
		ProjectID: 1,
		URL:       srv.URL + "/hook",
		Secret:    "topsecret",
		Events:    []string{"push"},
		Active:    true,
	}
	if err := db.Create(&hook).Error; err != nil {
		t.Fatal(err)
	}
	proj := store.Project{ID: 1, Slug: "lab"}
	proj.Organization.Slug = "xcorp"

	Dispatch(db, proj, store.WebhookEventPush, Payload{"ref": "refs/heads/main", "pusher": "alice"})

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if hits.Load() >= 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if hits.Load() < 1 {
		t.Fatal("nenhuma entrega")
	}
	if gotEvent != "push" || gotDelivery == "" {
		t.Fatalf("headers event=%q delivery=%q", gotEvent, gotDelivery)
	}
	if gotSig == "" || gotSig[:7] != "sha256=" {
		t.Fatalf("signature=%q", gotSig)
	}

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		var n int64
		_ = db.Model(&store.WebhookDelivery{}).Where("webhook_id = ? AND success = ?", hook.ID, true).Count(&n).Error
		if n >= 1 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("delivery não gravada")
}
