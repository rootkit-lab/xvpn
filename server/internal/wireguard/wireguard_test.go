package wireguard

import (
	"testing"
)

func TestParsePeerAllowedIPs_IncludesExtra(t *testing.T) {
	got, err := parsePeerAllowedIPs(PeerSpec{
		AllowedIP:       "10.66.81.4/32",
		ExtraAllowedIPs: []string{"10.66.80.2/32", "10.66.81.4/32", ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len=%d want 2: %v", len(got), got)
	}
	if got[0].String() != "10.66.81.4/32" || got[1].String() != "10.66.80.2/32" {
		t.Fatalf("got %v", got)
	}
}

func TestParsePeerAllowedIPs_RejectsEmpty(t *testing.T) {
	if _, err := parsePeerAllowedIPs(PeerSpec{}); err == nil {
		t.Fatal("vazio deveria falhar")
	}
}

func TestEnsureReturnRoutes_RejectsInvalidCIDR(t *testing.T) {
	m := &Manager{ifaceName: "wg0"}
	if err := m.EnsureReturnRoutes([]string{"not-a-cidr"}); err == nil {
		t.Fatal("cidr inválido deveria falhar")
	}
}
