package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestRunVerifyForAlertSkippedWithoutTargets(t *testing.T) {
	alert := store.SecAlert{Kind: store.SecKindCode, Title: "gosec: findings"}
	if got := runVerifyForAlert(alert, nil); got != store.SecVerificationSkipped {
		t.Fatalf("got %q want skipped", got)
	}
}

func TestRunVerifyForAlertSkippedForSecret(t *testing.T) {
	alert := store.SecAlert{Kind: store.SecKindSecret, Title: "chave privada"}
	if got := runVerifyForAlert(alert, []string{"lab.example.com"}); got != store.SecVerificationSkipped {
		t.Fatalf("got %q want skipped", got)
	}
}

func TestVerifyAlertHTTPWithTestServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("probe confirmed gosec findings here"))
	}))
	defer srv.Close()

	old := secVerifyHTTPClient
	secVerifyHTTPClient = srv.Client()
	defer func() { secVerifyHTTPClient = old }()

	addr := srv.Listener.Addr().String()
	ok, err := verifyAlertHTTP(addr, "/", "findings")
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected verified probe match")
	}
}

func TestRunVerifyForAlertVerified(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("findings confirmed"))
	}))
	defer srv.Close()

	old := secVerifyHTTPClient
	secVerifyHTTPClient = srv.Client()
	defer func() { secVerifyHTTPClient = old }()

	host := srv.Listener.Addr().String()
	alert := store.SecAlert{Kind: store.SecKindCode, Title: "gosec: findings"}
	got := runVerifyForAlert(alert, []string{host})
	if got != store.SecVerificationVerified {
		t.Fatalf("got %q want verified", got)
	}
}

func TestValidSecTargetHost(t *testing.T) {
	if !validSecTargetHost("lab.example.com") {
		t.Fatal("expected valid hostname")
	}
	if !validSecTargetHost("10.66.66.50") {
		t.Fatal("expected valid lab IP")
	}
	if validSecTargetHost("8.8.8.8") {
		t.Fatal("public IP should be rejected")
	}
	if validSecTargetHost("bad_host") {
		t.Fatal("invalid hostname should fail")
	}
}

func TestNormalizeSecTargetHostsDedup(t *testing.T) {
	out, err := normalizeSecTargetHosts([]string{"Lab.Example.com", "lab.example.com", "10.66.66.1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Fatalf("len=%d", len(out))
	}
}
