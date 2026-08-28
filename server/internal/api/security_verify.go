package api

import (
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

var secVerifyHTTPClient = &http.Client{Timeout: 5 * time.Second}

var reSecHostLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)*$`)

func loadSecTargets(db *gorm.DB, projectID uint) []string {
	var rows []store.ProjectSecTarget
	_ = db.Where("project_id = ?", projectID).Order("host asc").Find(&rows).Error
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		h := strings.TrimSpace(strings.ToLower(r.Host))
		if h != "" {
			out = append(out, h)
		}
	}
	return out
}

func secTargetHostOnly(host string) string {
	host = strings.TrimSpace(strings.ToLower(host))
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return host
}

func validSecTargetHost(host string) bool {
	host = strings.TrimSpace(strings.ToLower(host))
	if host == "" || len(host) > 253 {
		return false
	}
	if strings.Contains(host, "://") || strings.Contains(host, "/") {
		return false
	}
	ipHost := secTargetHostOnly(host)
	if ip := net.ParseIP(ipHost); ip != nil {
		if ip.IsLoopback() {
			return true
		}
		return ip.IsPrivate() && strings.HasPrefix(ipHost, "10.66.")
	}
	return reSecHostLabel.MatchString(ipHost)
}

func normalizeSecTargetHosts(hosts []string) ([]string, error) {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(hosts))
	for _, raw := range hosts {
		h := strings.TrimSpace(strings.ToLower(raw))
		if h == "" {
			continue
		}
		if !validSecTargetHost(h) {
			return nil, errInvalidSecTargetHost
		}
		if _, ok := seen[h]; ok {
			continue
		}
		seen[h] = struct{}{}
		out = append(out, h)
	}
	return out, nil
}

var errInvalidSecTargetHost = &secTargetError{msg: "host inválido para allowlist verify"}

type secTargetError struct{ msg string }

func (e *secTargetError) Error() string { return e.msg }

func verifyProbeExpectSubstring(title string) string {
	title = strings.TrimSpace(title)
	if i := strings.LastIndex(title, ":"); i >= 0 && i+1 < len(title) {
		return strings.ToLower(strings.TrimSpace(title[i+1:]))
	}
	return strings.ToLower(title)
}

func verifyAlertHTTP(host, path, expectSubstr string) (bool, error) {
	host = strings.TrimSpace(strings.ToLower(host))
	if !validSecTargetHost(host) {
		return false, errInvalidSecTargetHost
	}
	authority := host
	if !strings.Contains(authority, ":") {
		authority = secTargetHostOnly(host)
	}
	path = strings.TrimSpace(path)
	if path == "" {
		path = "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	expectSubstr = strings.ToLower(strings.TrimSpace(expectSubstr))
	if expectSubstr == "" {
		return false, nil
	}

	schemes := []string{"https", "http"}
	if ip := net.ParseIP(secTargetHostOnly(host)); ip != nil {
		schemes = []string{"http", "https"}
	}

	var lastErr error
	for _, scheme := range schemes {
		url := scheme + "://" + authority + path
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			lastErr = err
			continue
		}
		resp, err := secVerifyHTTPClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		_ = resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 500 && strings.Contains(strings.ToLower(string(body)), expectSubstr) {
			return true, nil
		}
	}
	if lastErr != nil {
		return false, lastErr
	}
	return false, nil
}

func runVerifyForAlert(alert store.SecAlert, targets []string) string {
	if alert.Kind == store.SecKindSecret {
		return store.SecVerificationSkipped
	}
	if len(targets) == 0 {
		return store.SecVerificationSkipped
	}
	expect := verifyProbeExpectSubstring(alert.Title)
	if expect == "" {
		return store.SecVerificationFailed
	}
	for _, host := range targets {
		if !validSecTargetHost(host) {
			continue
		}
		ok, err := verifyAlertHTTP(host, "/", expect)
		if err != nil {
			continue
		}
		if ok {
			return store.SecVerificationVerified
		}
	}
	return store.SecVerificationFailed
}
