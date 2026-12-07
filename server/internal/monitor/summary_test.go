package monitor

import (
	"errors"
	"strings"
	"testing"
)

func TestNormalizeProbeErr(t *testing.T) {
	cases := []struct {
		err     string
		wantSum string
	}{
		{`Get "http://10.66.66.2:5000/v2/": dial tcp 10.66.66.2:5000: connect: no route to host`, "sem rota até o host"},
		{`dial tcp 10.66.66.1:443: connect: connection refused`, "conexão recusada"},
		{`Get "https://10.66.66.1/": context deadline exceeded`, "timeout"},
		{`dial tcp: lookup x.corp: no such host`, "DNS / host desconhecido"},
		{`open /opt/xvpn/data/git: no such file or directory`, "caminho inexistente"},
		{`permission denied`, "permissão negada"},
		{`tls: handshake failure`, "falha TLS"},
		{`algo curto`, "algo curto"},
	}
	for _, tc := range cases {
		sum, detail := NormalizeProbeErr(errors.New(tc.err))
		if sum != tc.wantSum {
			t.Errorf("summary(%q) = %q, want %q", tc.err, sum, tc.wantSum)
		}
		if detail != tc.err {
			t.Errorf("detail(%q) = %q, want full err", tc.err, detail)
		}
		if strings.Contains(sum, "dial tcp") || strings.HasPrefix(sum, "Get ") {
			t.Errorf("summary still looks like raw dial/Get: %q", sum)
		}
	}
}

func TestNormalizeProbeErr_nil(t *testing.T) {
	sum, detail := NormalizeProbeErr(nil)
	if sum != "" || detail != "" {
		t.Fatalf("nil → %q %q", sum, detail)
	}
}
