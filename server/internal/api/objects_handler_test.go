package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestObjects_UploadGetDelete_Smoke(t *testing.T) {
	app, _ := newTestApp(t)
	createTestUser(t, app, "admin", "senha-forte-123")
	router := NewRouter(app)

	login := doJSON(t, router, http.MethodPost, "/api/auth/login", loginRequest{Username: "admin", Password: "senha-forte-123"}, "")
	if login.Code != http.StatusOK {
		t.Fatalf("login %d", login.Code)
	}
	var lr loginResponse
	_ = json.Unmarshal(login.Body.Bytes(), &lr)

	rec := doJSON(t, router, http.MethodPost, "/api/v1/service-accounts", createSARequest{Name: "es-ck-collector"}, lr.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create sa %d: %s", rec.Code, rec.Body.String())
	}
	var sa saResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &sa)

	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts/"+sa.ID+"/keys",
		createKeyRequest{Scopes: []string{"objects"}}, lr.Token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create key %d: %s", rec.Code, rec.Body.String())
	}
	var key keyCreatedResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &key)

	payload := []byte(`{"browser":"chrome","profile":"Default","cookies":[]}`)
	wantSHA := sha256.Sum256(payload)
	wantHex := hex.EncodeToString(wantSHA[:])

	// Unauthorized → 401
	req := httptest.NewRequest(http.MethodPost, "/api/v1/objects?prefix=es-ck", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("want 401 without token, got %d", rec.Code)
	}

	// Missing prefix → 400
	req = httptest.NewRequest(http.MethodPost, "/api/v1/objects", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key.Secret)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400 missing prefix, got %d: %s", rec.Code, rec.Body.String())
	}

	// Upload
	req = httptest.NewRequest(http.MethodPost, "/api/v1/objects?prefix=es-ck&hub_id=lab1", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key.Secret)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("upload %d: %s", rec.Code, rec.Body.String())
	}
	var up objectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &up); err != nil {
		t.Fatal(err)
	}
	if up.SHA256 != wantHex || up.Size != int64(len(payload)) || up.Prefix != "es-ck" {
		t.Fatalf("upload resp: %+v", up)
	}
	if up.URL != "/api/v1/objects/"+wantHex {
		t.Fatalf("url: %q", up.URL)
	}

	// Dedup
	req = httptest.NewRequest(http.MethodPost, "/api/v1/objects?prefix=es-ck", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key.Secret)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("dedup %d: %s", rec.Code, rec.Body.String())
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &up)
	if !up.Deduped {
		t.Fatalf("expected deduped flag: %+v", up)
	}

	// GET bytes
	req = httptest.NewRequest(http.MethodGet, "/api/v1/objects/"+wantHex, nil)
	req.Header.Set("Authorization", "Bearer "+key.Secret)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get %d: %s", rec.Code, rec.Body.String())
	}
	got, _ := io.ReadAll(rec.Body)
	if !bytes.Equal(got, payload) {
		t.Fatalf("bytes mismatch")
	}

	// GET meta
	req = httptest.NewRequest(http.MethodGet, "/api/v1/objects/"+wantHex+"?meta=1", nil)
	req.Header.Set("Authorization", "Bearer "+key.Secret)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("meta %d", rec.Code)
	}

	// Wrong scope key cannot read
	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts/"+sa.ID+"/keys",
		createKeyRequest{Scopes: []string{"networks"}}, lr.Token)
	var badKey keyCreatedResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &badKey)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/objects/"+wantHex, nil)
	req.Header.Set("Authorization", "Bearer "+badKey.Secret)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("want 403 wrong scope, got %d", rec.Code)
	}

	// DELETE
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/objects/"+wantHex, nil)
	req.Header.Set("Authorization", "Bearer "+key.Secret)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete %d: %s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/objects/"+wantHex, nil)
	req.Header.Set("Authorization", "Bearer "+key.Secret)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("want 404 after delete, got %d", rec.Code)
	}

	var n int64
	_ = app.Store.DB.Model(&store.ObjectMeta{}).Count(&n)
	if n != 0 {
		t.Fatalf("meta rows left: %d", n)
	}
}

func TestObjects_QuotaExceeded(t *testing.T) {
	app, _ := newTestApp(t)
	app.Config.ObjectsPrefixQuotaBytes = 20
	createTestUser(t, app, "admin", "senha-forte-123")
	router := NewRouter(app)
	login := doJSON(t, router, http.MethodPost, "/api/auth/login", loginRequest{Username: "admin", Password: "senha-forte-123"}, "")
	var lr loginResponse
	_ = json.Unmarshal(login.Body.Bytes(), &lr)

	rec := doJSON(t, router, http.MethodPost, "/api/v1/service-accounts", createSARequest{Name: "quota"}, lr.Token)
	var sa saResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &sa)
	rec = doJSON(t, router, http.MethodPost, "/api/v1/service-accounts/"+sa.ID+"/keys",
		createKeyRequest{Scopes: []string{"objects"}}, lr.Token)
	var key keyCreatedResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &key)

	body := []byte(strings.Repeat("x", 15))
	req := httptest.NewRequest(http.MethodPost, "/api/v1/objects?prefix=es-ck", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Authorization", "Bearer "+key.Secret)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated && rec.Code != http.StatusOK {
		t.Fatalf("first upload %d: %s", rec.Code, rec.Body.String())
	}

	body2 := []byte(strings.Repeat("y", 10))
	req = httptest.NewRequest(http.MethodPost, "/api/v1/objects?prefix=es-ck", bytes.NewReader(body2))
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Authorization", "Bearer "+key.Secret)
	req.ContentLength = int64(len(body2))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("want 413 quota, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "quota_exceeded") {
		t.Fatalf("expected quota_exceeded code: %s", rec.Body.String())
	}
}
