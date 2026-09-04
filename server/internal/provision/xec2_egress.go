package provision

import (
	"fmt"
	"net"
	"regexp"
	"strings"
)

var xec2WanIFRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_.-]{0,14}$`)

const (
	xec2EgressNftPath    = "/etc/xvpn/xec2-egress.nft"
	defaultXEC2EgressWAN = "wan0"
)

// RenderXEC2EgressNft builds MASQUERADE for the XEC2 guest pool toward WAN.
// Routed libvirt network (forward mode=route) does not NAT; without this,
// guests cannot reach the public internet. Egress only — no public expose.
func RenderXEC2EgressNft(guestCIDR, wanIF string) (string, error) {
	guestCIDR = strings.TrimSpace(guestCIDR)
	if guestCIDR == "" {
		guestCIDR = defaultXEC2GuestCIDR
	}
	if _, _, err := net.ParseCIDR(guestCIDR); err != nil {
		return "", fmt.Errorf("guest_cidr inválido: %s", guestCIDR)
	}
	wanIF = strings.TrimSpace(wanIF)
	if wanIF == "" {
		wanIF = defaultXEC2EgressWAN
	}
	if !xec2WanIFRe.MatchString(wanIF) {
		return "", fmt.Errorf("wan interface inválida: %q", wanIF)
	}
	var b strings.Builder
	b.WriteString("# Gerado por xvpn-user-provision xec2-egress-apply. Não edite.\n")
	b.WriteString("# Egress NAT only (")
	b.WriteString(guestCIDR)
	b.WriteString(" → ")
	b.WriteString(wanIF)
	b.WriteString("). Só egress NAT; sem port-forward público para XEC2.\n")
	b.WriteString("destroy table ip xvpn-xec2-nat\n")
	b.WriteString("table ip xvpn-xec2-nat {\n")
	b.WriteString("  chain postrouting {\n")
	b.WriteString("    type nat hook postrouting priority 100; policy accept;\n")
	b.WriteString("    ip saddr " + guestCIDR + " oifname \"" + wanIF + "\" counter masquerade\n")
	b.WriteString("  }\n")
	b.WriteString("}\n")
	return b.String(), nil
}

// ApplyXEC2Egress writes /etc/xvpn/xec2-egress.nft and loads it with nft -f.
func ApplyXEC2Egress(r Runner, guestCIDR, wanIF string) error {
	script, err := RenderXEC2EgressNft(guestCIDR, wanIF)
	if err != nil {
		return err
	}
	if err := r.MkdirAll("/etc/xvpn", 0o755); err != nil {
		return fmt.Errorf("mkdir /etc/xvpn: %w", err)
	}
	if err := r.WriteFile(xec2EgressNftPath, script, 0644); err != nil {
		return fmt.Errorf("gravando %s: %w", xec2EgressNftPath, err)
	}
	return r.NftFile(xec2EgressNftPath)
}
