package monitor

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/store"
	"github.com/rootkit-lab/xvpn/server/internal/wireguard"
	"gorm.io/gorm"
)

const (
	StatusOK       = "ok"
	StatusWarn     = "warn"
	StatusCritical = "critical"
	StatusSkipped  = "skipped"

	// handshakeStaleAfter: peers with a recent-enough handshake stay OK;
	// older than this → warn (notebooks idle overnight are not an outage).
	handshakeStaleAfter = 30 * time.Minute

	defaultRegistryProbeURL = "http://127.0.0.1:5000/v2/"
)

// Result é um probe individual antes de persistir.
type Result struct {
	Slug    string
	Name    string
	Status  string
	Summary string
	Detail  string
}

// Runner executa probes read-only a partir do control-plane.
type Runner struct {
	DB         *gorm.DB
	WG         wireguard.PeerManager
	GitDir     string
	HTTPClient *http.Client
}

func NewRunner(db *gorm.DB, wg wireguard.PeerManager, gitDir string) *Runner {
	return &Runner{
		DB:     db,
		WG:     wg,
		GitDir: strings.TrimSpace(gitDir),
		HTTPClient: &http.Client{
			Timeout: 8 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // probe local nginx/wg0
			},
		},
	}
}

// RunAll executa todos os probes v0 e persiste em monitor_checks.
func (r *Runner) RunAll(ctx context.Context) ([]Result, error) {
	var out []Result
	out = append(out, r.checkCorpHTTP(ctx)...)
	out = append(out, r.checkWireGuard()...)
	out = append(out, r.checkMongoData())
	out = append(out, r.checkRegistryData())
	out = append(out, r.checkGitMount())
	if err := r.persist(out); err != nil {
		return out, err
	}
	return out, nil
}

func (r *Runner) persist(results []Result) error {
	now := time.Now()
	slugs := make([]string, 0, len(results))
	for _, res := range results {
		slugs = append(slugs, res.Slug)
		row := store.MonitorCheck{
			Slug: res.Slug, Name: res.Name, Status: res.Status,
			Summary: res.Summary, Detail: res.Detail, CheckedAt: now,
		}
		var existing store.MonitorCheck
		err := r.DB.Where("slug = ?", res.Slug).First(&existing).Error
		if err == nil {
			row.ID = existing.ID
			if err := r.DB.Save(&row).Error; err != nil {
				return err
			}
			continue
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err := r.DB.Create(&row).Error; err != nil {
			return err
		}
	}
	// Drop probes that no longer exist (e.g. removed WG peers) so criticals
	// from a previous topology do not stick forever.
	if len(slugs) == 0 {
		return nil
	}
	return r.DB.Where("slug NOT IN ?", slugs).Delete(&store.MonitorCheck{}).Error
}

func (r *Runner) checkCorpHTTP(ctx context.Context) []Result {
	var hosts []store.DNSRecord
	if r.DB != nil {
		if err := r.DB.Where("enabled = ?", true).Order("hostname ASC").Find(&hosts).Error; err != nil || len(hosts) == 0 {
			hosts = store.DefaultIntranetHosts
		}
	} else {
		hosts = store.DefaultIntranetHosts
	}

	out := make([]Result, 0, len(hosts))
	for _, rec := range hosts {
		host := strings.TrimSpace(rec.Hostname)
		if host == "" {
			continue
		}
		// Single-node: data.corp apuntava ao peer .2 — não injectar nem
		// tratar dial "sem rota" como critical de produto.
		if host == "data.corp.ihuull.com" {
			out = append(out, Result{
				Slug: "corp-http-" + strings.ReplaceAll(host, ".", "-"),
				Name: "HTTP " + host, Status: StatusSkipped,
				Summary: "single-node — sem peer data dedicado",
			})
			continue
		}
		slug := "corp-http-" + strings.ReplaceAll(host, ".", "-")
		name := "HTTP " + host
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://10.66.66.1/", nil)
		if err != nil {
			sum, detail := NormalizeProbeErr(err)
			out = append(out, Result{Slug: slug, Name: name, Status: StatusCritical, Summary: sum, Detail: detail})
			continue
		}
		req.Host = host
		res, err := r.HTTPClient.Do(req)
		if err != nil {
			sum, detail := NormalizeProbeErr(err)
			status := StatusCritical
			if strings.Contains(strings.ToLower(detail), "no route to host") ||
				strings.Contains(strings.ToLower(detail), "network is unreachable") {
				status = StatusSkipped
			}
			out = append(out, Result{Slug: slug, Name: name, Status: status, Summary: sum, Detail: detail})
			continue
		}
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
		status := StatusOK
		summary := fmt.Sprintf("HTTP %d", res.StatusCode)
		// pages.corp: index `/` is 404 by design (content under /org/slug).
		if isPagesCorpHost(host) && res.StatusCode == http.StatusNotFound {
			status = StatusOK
			summary = "index só em /org/slug (HTTP 404)"
		} else if res.StatusCode >= 500 {
			status = StatusCritical
		} else if res.StatusCode >= 400 {
			status = StatusWarn
		}
		out = append(out, Result{Slug: slug, Name: name, Status: status, Summary: summary})
	}
	return out
}

func isPagesCorpHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	return h == "pages.corp.ihuull.com" || strings.HasPrefix(h, "pages.corp.")
}

func (r *Runner) devicePublicKeys() map[string]struct{} {
	out := map[string]struct{}{}
	if r.DB == nil {
		return out
	}
	var keys []string
	_ = r.DB.Model(&store.Device{}).Pluck("public_key", &keys).Error
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k != "" {
			out[k] = struct{}{}
		}
	}
	return out
}

func (r *Runner) checkWireGuard() []Result {
	if r.WG == nil {
		return []Result{{Slug: "wg-peers", Name: "WireGuard peers", Status: StatusSkipped, Summary: "sem interface WG"}}
	}
	peers, err := r.WG.ListPeers()
	if err != nil {
		sum, detail := NormalizeProbeErr(err)
		return []Result{{Slug: "wg-peers", Name: "WireGuard peers", Status: StatusCritical, Summary: sum, Detail: detail}}
	}
	if len(peers) == 0 {
		return []Result{{Slug: "wg-peers", Name: "WireGuard peers", Status: StatusWarn, Summary: "nenhum peer"}}
	}
	known := r.devicePublicKeys()
	out := make([]Result, 0, len(peers))
	worst := StatusOK
	tracked := 0
	for _, p := range peers {
		keyPrefix := p.PublicKey
		if len(keyPrefix) > 8 {
			keyPrefix = keyPrefix[:8]
		}
		slug := "wg-peer-" + keyPrefix
		ip := ""
		if len(p.AllowedIPs) > 0 {
			ip = p.AllowedIPs[0]
		}
		name := "WG " + ip
		_, inStore := known[p.PublicKey]
		status := StatusOK
		summary := "handshake recente"
		if !inStore {
			status = StatusWarn
			summary = "órfão no kernel (sem Device)"
		} else if p.LastHandshake == nil {
			// Enrolled but never connected — warn, not hub outage.
			status = StatusWarn
			summary = "sem handshake"
		} else if time.Since(*p.LastHandshake) > handshakeStaleAfter {
			status = StatusWarn
			summary = fmt.Sprintf("handshake há %s", time.Since(*p.LastHandshake).Round(time.Second))
		}
		if inStore {
			tracked++
		}
		if status == StatusCritical {
			worst = StatusCritical
		} else if status == StatusWarn && worst != StatusCritical {
			worst = StatusWarn
		}
		out = append(out, Result{Slug: slug, Name: name, Status: status, Summary: summary})
	}
	out = append([]Result{{
		Slug: "wg-peers", Name: "WireGuard peers", Status: worst,
		Summary: fmt.Sprintf("%d peer(s) · %d no painel", len(peers), tracked),
	}}, out...)
	return out
}

func (r *Runner) checkMongoData() Result {
	const slug = "mongo-data"
	conn, err := net.DialTimeout("tcp", "10.66.66.2:27017", 2*time.Second)
	if err != nil {
		return Result{Slug: slug, Name: "Mongo no data", Status: StatusSkipped, Summary: "não escutando (SQLite em prod)"}
	}
	_ = conn.Close()
	return Result{Slug: slug, Name: "Mongo no data", Status: StatusOK, Summary: "porta 27017 aberta na infra"}
}

func registryProbeURL() string {
	base := strings.TrimSpace(os.Getenv("XVPN_REGISTRY_INTERNAL_URL"))
	if base == "" {
		return defaultRegistryProbeURL
	}
	base = strings.TrimRight(base, "/")
	if strings.HasSuffix(base, "/v2") {
		return base + "/"
	}
	return base + "/v2/"
}

func (r *Runner) checkRegistryData() Result {
	const slug = "registry-data"
	const name = "Registry local"
	url := registryProbeURL()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		sum, detail := NormalizeProbeErr(err)
		return Result{Slug: slug, Name: name, Status: StatusSkipped, Summary: sum, Detail: detail}
	}
	res, err := r.HTTPClient.Do(req)
	if err != nil {
		sum, detail := NormalizeProbeErr(err)
		// Single-node: registry down locally is ops warn/skip, not "data offline".
		return Result{Slug: slug, Name: name, Status: StatusSkipped, Summary: sum, Detail: detail}
	}
	_, _ = io.Copy(io.Discard, res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return Result{Slug: slug, Name: name, Status: StatusWarn, Summary: fmt.Sprintf("HTTP %d", res.StatusCode)}
	}
	return Result{Slug: slug, Name: name, Status: StatusOK, Summary: "registry:2 em loopback"}
}

func (r *Runner) checkGitMount() Result {
	const slug = "git-bare"
	dir := r.GitDir
	if dir == "" {
		dir = "/opt/xvpn/data/git"
	}
	info, err := os.Stat(dir)
	if err != nil {
		sum, detail := NormalizeProbeErr(err)
		return Result{Slug: slug, Name: "Git bare", Status: StatusCritical, Summary: sum, Detail: detail}
	}
	if !info.IsDir() {
		return Result{Slug: slug, Name: "Git bare", Status: StatusCritical, Summary: "não é diretório"}
	}
	// NFS mount em Linux expõe st_dev diferente; checamos presença de org.
	if _, err := os.Stat(filepath.Join(dir, "xcorp")); err != nil {
		return Result{Slug: slug, Name: "Git bare", Status: StatusWarn, Summary: "sem xcorp/"}
	}
	return Result{Slug: slug, Name: "Git bare", Status: StatusOK, Summary: "xcorp/ acessível"}
}
