package provision

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRenderOverlayNft_DropsCrossNetByDefault(t *testing.T) {
	script := RenderOverlayNft(OverlaySpec{
		Networks: []OverlayNetSpec{
			{ID: 1, CIDR: "10.66.66.0/24"},
			{ID: 2, CIDR: "10.66.80.0/24"},
		},
		Rules: []OverlayRuleSpec{
			{SrcCIDR: "10.66.80.0/24", DstCIDR: "10.66.66.0/24", Action: "allow", Proto: "tcp", Ports: []int{443, 53}},
		},
	})
	if !strings.Contains(script, "destroy table inet xvpn-overlay") {
		t.Fatal(script)
	}
	if strings.Contains(script, "flush table") {
		t.Fatal("flush falha na primeira apply")
	}
	if !strings.Contains(script, "drop") {
		t.Fatal(script)
	}
	if !strings.Contains(script, "tcp dport { 443, 53 } accept") {
		t.Fatal(script)
	}
	if strings.Contains(script, "27017") {
		t.Fatal("mongo não entra no nft")
	}
}

func TestRenderOverlayNft_ExitNATUsesWg0Ingress(t *testing.T) {
	script := RenderOverlayNft(OverlaySpec{
		Networks: []OverlayNetSpec{
			{ID: 1, CIDR: "10.66.66.0/24"},
			{ID: 2, CIDR: "10.66.80.0/24", Exit: true},
		},
	})
	if !strings.Contains(script, `iifname "wg0" ip saddr 10.66.80.0/24 masquerade`) {
		t.Fatalf("NAT de saída deve masqueradar tráfego decapsulado em wg0, obtido:\n%s", script)
	}
	if strings.Contains(script, `oif != "wg0"`) {
		t.Fatal("regra antiga oif != wg0 não deve mais ser gerada")
	}
}

func TestRenderOverlayNft_ClientNetsNoSamba(t *testing.T) {
	script := RenderOverlayNft(OverlaySpec{
		Networks: []OverlayNetSpec{
			{ID: 1, CIDR: "10.66.66.0/24"},
			{ID: 2, CIDR: "10.66.81.0/26", Exit: true},
			{ID: 3, CIDR: "10.66.81.64/26", Exit: true},
		},
		Rules: []OverlayRuleSpec{
			{SrcCIDR: "10.66.81.0/26", DstCIDR: "10.66.66.0/24", Action: "allow", Proto: "tcp", Ports: []int{443, 53, 8080}},
			{SrcCIDR: "10.66.66.0/24", DstCIDR: "10.66.81.0/26", Action: "allow", Proto: "any"},
			{SrcCIDR: "10.66.81.64/26", DstCIDR: "10.66.66.0/24", Action: "allow", Proto: "tcp", Ports: []int{443, 53, 8080}},
			{SrcCIDR: "10.66.66.0/24", DstCIDR: "10.66.81.64/26", Action: "allow", Proto: "any"},
		},
	})
	if strings.Contains(script, "445") {
		t.Fatal("rede de cliente não deve liberar Samba 445")
	}
	if !strings.Contains(script, "10.66.81.0/26") || !strings.Contains(script, "10.66.81.64/26") {
		t.Fatal(script)
	}
	// cross-client chain exists and ends in drop
	if !strings.Contains(script, "xvpn-x-2-3") || !strings.Contains(script, "drop") {
		t.Fatal(script)
	}

	goldenPath := filepath.Join("testdata", "overlay_two_clients.nft")
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.MkdirAll(filepath.Dir(goldenPath), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(goldenPath, []byte(script), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Log("golden actualizado:", goldenPath)
		return
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatalf("leia %s (ou UPDATE_GOLDEN=1): %v", goldenPath, err)
	}
	if script != string(want) {
		t.Fatalf("overlay.nft divergiu do golden %s — regenere com UPDATE_GOLDEN=1 se a mudança for intencional", goldenPath)
	}
}

func TestParseOverlaySpec_RequiresNetworks(t *testing.T) {
	if _, err := ParseOverlaySpec([]byte(`{"networks":[]}`)); err == nil {
		t.Fatal("vazio")
	}
}
