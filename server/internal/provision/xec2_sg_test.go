package provision

import (
	"strings"
	"testing"
)

func TestRenderXEC2SGNft_DefaultDenyEmptySG(t *testing.T) {
	script := RenderXEC2SGNft(XEC2SGSpec{
		Guests: []XEC2SGGuestSpec{
			{InstanceID: 7, PrivateIP: "10.66.96.5", Rules: nil},
		},
	})
	if !strings.Contains(script, "destroy table inet xvpn-xec2-sg") {
		t.Fatal(script)
	}
	if !strings.Contains(script, "ip daddr 10.66.96.0/24 jump xec2-ingress") {
		t.Fatal(script)
	}
	if !strings.Contains(script, "ip daddr 10.66.96.5 jump xec2-in-7") {
		t.Fatal(script)
	}
	if !strings.Contains(script, "chain xec2-in-7") || !strings.Contains(script, "drop") {
		t.Fatal(script)
	}
	if !strings.Contains(script, "chain xec2-eg-7") {
		t.Fatal(script)
	}
	egIdx := strings.Index(script, "chain xec2-eg-7")
	eg := script[egIdx:]
	if !strings.Contains(eg, "accept") {
		t.Fatal("empty egress must accept:\n" + eg)
	}
	for _, bad := range []string{`iifname "eth0"`, `oifname "eth0"`, `iifname "wan0"`} {
		if strings.Contains(script, bad) {
			t.Fatalf("must not filter on %q:\n%s", bad, script)
		}
	}
}

func TestRenderXEC2SGNft_IngressSSHAllow(t *testing.T) {
	script := RenderXEC2SGNft(XEC2SGSpec{
		Guests: []XEC2SGGuestSpec{
			{
				InstanceID: 3,
				PrivateIP:  "10.66.96.10",
				Rules: []XEC2SGRuleSpec{
					{Direction: "ingress", Protocol: "tcp", PortMin: 22, PortMax: 22, CIDR: "10.66.0.0/16"},
				},
			},
		},
	})
	want := "ip saddr 10.66.0.0/16 tcp dport 22 accept"
	if !strings.Contains(script, want) {
		t.Fatalf("missing %q in:\n%s", want, script)
	}
	for _, bad := range []string{`iifname "eth0"`, `oifname "eth0"`, `iifname "wan0"`} {
		if strings.Contains(script, bad) {
			t.Fatal(script)
		}
	}
}

func TestRenderXEC2SGNft_EgressRestrictive(t *testing.T) {
	script := RenderXEC2SGNft(XEC2SGSpec{
		Guests: []XEC2SGGuestSpec{
			{
				InstanceID: 1,
				PrivateIP:  "10.66.96.2",
				Rules: []XEC2SGRuleSpec{
					{Direction: "egress", Protocol: "tcp", PortMin: 443, PortMax: 443, CIDR: "0.0.0.0/0"},
				},
			},
		},
	})
	if !strings.Contains(script, "ip daddr 0.0.0.0/0 tcp dport 443 accept") {
		t.Fatal(script)
	}
	if !strings.Contains(script, "tcp dport 443 accept\n    drop\n  }\n") {
		t.Fatal("restricted egress must drop after allows:\n" + script)
	}
}

func TestParseXEC2SGSpec_RequiresGuestIP(t *testing.T) {
	if _, err := ParseXEC2SGSpec([]byte(`{"guests":[{"instance_id":1,"private_ip":""}]}`)); err == nil {
		t.Fatal("empty ip")
	}
	s, err := ParseXEC2SGSpec([]byte(`{"guests":[{"instance_id":1,"private_ip":"10.66.96.3","rules":[{"direction":"ingress","protocol":"tcp","port_min":22,"port_max":22,"cidr":"10.66.80.0/24"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.GuestCIDR != defaultXEC2GuestCIDR {
		t.Fatalf("default cidr: %q", s.GuestCIDR)
	}
}

func TestApplyXEC2SG_WritesAndNft(t *testing.T) {
	f := newFakeRunner()
	payload := `{"guests":[{"instance_id":9,"private_ip":"10.66.96.9","rules":[]}]}`
	if err := ApplyXEC2SG(f, strings.NewReader(payload)); err != nil {
		t.Fatal(err)
	}
	foundWrite, foundNft := false, false
	for _, c := range f.calls {
		if strings.HasPrefix(c, "WriteFile(/etc/xvpn/xec2-sg.nft") {
			foundWrite = true
		}
		if c == "NftFile(/etc/xvpn/xec2-sg.nft)" {
			foundNft = true
		}
	}
	if !foundWrite || !foundNft {
		t.Fatalf("calls: %v", f.calls)
	}
	body := f.files["/etc/xvpn/xec2-sg.nft"]
	if !strings.Contains(body, "10.66.96.9") {
		t.Fatalf("nft body: %s", body)
	}
}
