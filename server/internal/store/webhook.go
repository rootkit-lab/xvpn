package store

import (
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"
)

const (
	MaxProjectWebhooks       = 20
	MaxWebhookDeliveriesKept = 50
	MaxWebhookURLRunes       = 2048
	MaxWebhookSecretBytes    = 256
	WebhookSnippetMaxBytes   = 512
)

// Eventos suportados pelo MVP de webhooks do XGIT.
const (
	WebhookEventPush        = "push"
	WebhookEventPullRequest = "pull_request"
	WebhookEventRelease     = "release"
)

// ProjectWebhook é um hook HTTP do repositório (Settings → Webhooks).
type ProjectWebhook struct {
	ID        uint     `gorm:"primaryKey"`
	ProjectID uint     `gorm:"index;not null"`
	URL       string   `gorm:"not null;size:2048"`
	Secret    string   `gorm:"type:text" json:"-"`
	Events    []string `gorm:"serializer:json"`
	Active    bool     `gorm:"not null;default:true"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// WebhookDelivery guarda o histórico recente de entregas (últimas N por hook).
type WebhookDelivery struct {
	ID              uint   `gorm:"primaryKey"`
	WebhookID       uint   `gorm:"index;not null"`
	DeliveryID      string `gorm:"not null;size:64;index"`
	Event           string `gorm:"not null;size:64"`
	StatusCode      int
	Success         bool
	RequestSnippet  string `gorm:"type:text"`
	ResponseSnippet string `gorm:"type:text"`
	Error           string `gorm:"type:text"`
	CreatedAt       time.Time
}

func ValidWebhookEvent(e string) bool {
	switch e {
	case WebhookEventPush, WebhookEventPullRequest, WebhookEventRelease:
		return true
	default:
		return false
	}
}

func NormalizeWebhookEvents(in []string) ([]string, error) {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		e := strings.TrimSpace(raw)
		if e == "" {
			continue
		}
		if !ValidWebhookEvent(e) {
			return nil, fmt.Errorf("evento inválido: %s", e)
		}
		if _, ok := seen[e]; ok {
			continue
		}
		seen[e] = struct{}{}
		out = append(out, e)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("ao menos um evento")
	}
	return out, nil
}

func WebhookSubscribes(events []string, event string) bool {
	for _, e := range events {
		if e == event {
			return true
		}
	}
	return false
}

// ValidateWebhookURL exige http(s) e rejeita loopback / link-local / metadata.
// Redes privadas RFC1918 (ex.: 10.66.66.0/24 da malha) são permitidas de propósito —
// hooks internos no corp/VPN são o caso de uso principal. Documentado em docs/areas/xgit.md.
func ValidateWebhookURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > MaxWebhookURLRunes {
		return fmt.Errorf("url inválida")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return fmt.Errorf("url inválida")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("url deve ser http ou https")
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("url inválida")
	}
	lower := strings.ToLower(host)
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") || lower == "metadata.google.internal" {
		if !(WebhookAllowLoopback && (lower == "localhost" || strings.HasSuffix(lower, ".localhost"))) {
			return fmt.Errorf("url bloqueada (ssrf)")
		}
	}
	if ip := net.ParseIP(host); ip != nil {
		if blockedWebhookIP(ip) {
			return fmt.Errorf("url bloqueada (ssrf)")
		}
		return nil
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		// DNS falhou no create — ainda aceita; a entrega revalida.
		return nil
	}
	for _, ip := range ips {
		if blockedWebhookIP(ip) {
			return fmt.Errorf("url bloqueada (ssrf)")
		}
	}
	return nil
}

func blockedWebhookIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	// WebhookAllowLoopback libera 127.0.0.0/8 e ::1 (só testes).
	if WebhookAllowLoopback && ip.IsLoopback() {
		return false
	}
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
		return true
	}
	// AWS/GCP/Azure metadata e link-local clássico.
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 169 && ip4[1] == 254 {
			return true
		}
	}
	return false
}

// WebhookAllowLoopback libera loopback na validação SSRF (apenas testes).
var WebhookAllowLoopback bool

// ResolveWebhookURL revalida o destino imediatamente antes do POST (anti DNS rebinding).
func ResolveWebhookURL(raw string) error {
	if err := ValidateWebhookURL(raw); err != nil {
		return err
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("url inválida")
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); ip != nil {
		if blockedWebhookIP(ip) {
			return fmt.Errorf("url bloqueada (ssrf)")
		}
		return nil
	}
	ips, err := net.LookupIP(host)
	if err != nil || len(ips) == 0 {
		return fmt.Errorf("falha ao resolver host")
	}
	for _, ip := range ips {
		if blockedWebhookIP(ip) {
			return fmt.Errorf("url bloqueada (ssrf)")
		}
	}
	return nil
}
