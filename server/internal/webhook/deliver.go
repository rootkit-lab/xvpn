package webhook

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/store"
	"gorm.io/gorm"
)

const (
	headerEvent     = "X-XGIT-Event"
	headerDelivery  = "X-XGIT-Delivery"
	headerSignature = "X-XGIT-Signature"
	maxAttempts     = 3
)

var httpClient = &http.Client{Timeout: 15 * time.Second}

// SignBody produz o header X-XGIT-Signature (sha256=<hex>) no estilo GitHub.
func SignBody(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func VerifySignature(secret, header string, body []byte) bool {
	header = strings.TrimSpace(header)
	want := SignBody(secret, body)
	return hmac.Equal([]byte(want), []byte(header))
}

func newDeliveryID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func snippet(b []byte) string {
	if len(b) > store.WebhookSnippetMaxBytes {
		b = b[:store.WebhookSnippetMaxBytes]
	}
	return string(b)
}

// Payload é o envelope JSON mínimo enviado ao receptor.
type Payload map[string]any

// Dispatch envia o evento a todos os hooks ativos do projeto que o assinam.
// Roda as entregas em goroutines com até 3 tentativas e backoff.
func Dispatch(db *gorm.DB, proj store.Project, event string, extra Payload) {
	if db == nil || !store.ValidWebhookEvent(event) {
		return
	}
	var hooks []store.ProjectWebhook
	if err := db.Where("project_id = ? AND active = ?", proj.ID, true).Find(&hooks).Error; err != nil {
		return
	}
	fullName := repoFullName(proj)
	for _, h := range hooks {
		if !store.WebhookSubscribes(h.Events, event) {
			continue
		}
		hook := h
		deliveryID := newDeliveryID()
		body := Payload{
			"event":       event,
			"delivery_id": deliveryID,
			"repository": map[string]any{
				"full_name": fullName,
				"org":       orgSlug(proj),
				"slug":      proj.Slug,
				"id":        proj.ID,
			},
		}
		for k, v := range extra {
			if k == "event" || k == "delivery_id" || k == "repository" {
				continue
			}
			body[k] = v
		}
		go deliverWithRetries(db, hook, event, deliveryID, body)
	}
}

func orgSlug(proj store.Project) string {
	if proj.Organization.Slug != "" {
		return proj.Organization.Slug
	}
	return ""
}

func repoFullName(proj store.Project) string {
	o := orgSlug(proj)
	if o == "" || proj.Slug == "" {
		return proj.Slug
	}
	return o + "/" + proj.Slug
}

func deliverWithRetries(db *gorm.DB, hook store.ProjectWebhook, event, deliveryID string, payload Payload) {
	raw, err := json.Marshal(payload)
	if err != nil {
		record(db, hook.ID, deliveryID, event, 0, false, "", "", err.Error())
		return
	}
	var lastCode int
	var lastResp, lastErr string
	ok := false
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Duration(attempt*attempt) * 200 * time.Millisecond)
		}
		code, resp, err := postOnce(hook, deliveryID, event, raw)
		lastCode = code
		lastResp = resp
		if err != nil {
			lastErr = err.Error()
			continue
		}
		lastErr = ""
		if code >= 200 && code < 300 {
			ok = true
			break
		}
		lastErr = fmt.Sprintf("status %d", code)
	}
	record(db, hook.ID, deliveryID, event, lastCode, ok, snippet(raw), lastResp, lastErr)
	prune(db, hook.ID)
}

func postOnce(hook store.ProjectWebhook, deliveryID, event string, body []byte) (int, string, error) {
	if err := store.ResolveWebhookURL(hook.URL); err != nil {
		return 0, "", err
	}
	req, err := http.NewRequest(http.MethodPost, hook.URL, bytes.NewReader(body))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(headerEvent, event)
	req.Header.Set(headerDelivery, deliveryID)
	req.Header.Set("User-Agent", "XGIT-Hookshot")
	if secret := strings.TrimSpace(hook.Secret); secret != "" {
		req.Header.Set(headerSignature, SignBody(secret, body))
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(res.Body, int64(store.WebhookSnippetMaxBytes)))
	return res.StatusCode, snippet(respBody), nil
}

func record(db *gorm.DB, webhookID uint, deliveryID, event string, code int, success bool, reqSnip, respSnip, errMsg string) {
	_ = db.Create(&store.WebhookDelivery{
		WebhookID:       webhookID,
		DeliveryID:      deliveryID,
		Event:           event,
		StatusCode:      code,
		Success:         success,
		RequestSnippet:  reqSnip,
		ResponseSnippet: respSnip,
		Error:           errMsg,
	}).Error
}

func prune(db *gorm.DB, webhookID uint) {
	var ids []uint
	if err := db.Model(&store.WebhookDelivery{}).
		Where("webhook_id = ?", webhookID).
		Order("id desc").
		Offset(store.MaxWebhookDeliveriesKept).
		Pluck("id", &ids).Error; err != nil || len(ids) == 0 {
		return
	}
	_ = db.Where("id IN ?", ids).Delete(&store.WebhookDelivery{}).Error
}
