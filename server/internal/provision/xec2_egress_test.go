package provision

import (
	"strings"
	"testing"
)

func TestRenderXEC2EgressNft_MasqueradeWan0(t *testing.T) {
	script, err := RenderXEC2EgressNft("", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(script, "destroy table ip xvpn-xec2-nat") {
		t.Fatal(script)
	}
	want := `ip saddr 10.66.96.0/24 oifname "wan0" counter masquerade`
	if !strings.Contains(script, want) {
		t.Fatal(script)
	}
	if strings.Contains(script, "dnat to") || strings.Contains(script, "redirect to") {
		t.Fatal("must not port-forward")
	}
	if strings.Contains(script, "eth0") {
		t.Fatal("must target wan0, not eth0")
	}
}

func TestRenderXEC2EgressNft_RejectsBadIF(t *testing.T) {
	if _, err := RenderXEC2EgressNft("10.66.96.0/24", "wan0;rm"); err == nil {
		t.Fatal("expected error")
	}
	if _, err := RenderXEC2EgressNft("not-a-cidr", "wan0"); err == nil {
		t.Fatal("expected error")
	}
}

func TestApplyXEC2Egress_WritesAndNft(t *testing.T) {
	f := newFakeRunner()
	if err := ApplyXEC2Egress(f, "", ""); err != nil {
		t.Fatal(err)
	}
	body := f.files["/etc/xvpn/xec2-egress.nft"]
	if !strings.Contains(body, "10.66.96.0/24") {
		t.Fatal(body)
	}
	foundWrite, foundNft := false, false
	for _, c := range f.calls {
		if strings.HasPrefix(c, "WriteFile(/etc/xvpn/xec2-egress.nft") {
			foundWrite = true
		}
		if c == "NftFile(/etc/xvpn/xec2-egress.nft)" {
			foundNft = true
		}
	}
	if !foundWrite || !foundNft {
		t.Fatalf("calls=%v", f.calls)
	}
}
