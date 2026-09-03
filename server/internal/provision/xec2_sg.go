package provision

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
)

const (
	xec2SGNftPath        = "/etc/xvpn/xec2-sg.nft"
	defaultXEC2GuestCIDR = "10.66.96.0/24"
)

// XEC2SGSpec is the stdin JSON for xvpn-user-provision xec2-sg-apply.
// Only guests listed are allowed past default-deny on the XEC2 pool.
type XEC2SGSpec struct {
	GuestCIDR string            `json:"guest_cidr,omitempty"`
	Guests    []XEC2SGGuestSpec `json:"guests"`
}

// XEC2SGGuestSpec is one running guest + its allow rules.
type XEC2SGGuestSpec struct {
	InstanceID uint             `json:"instance_id"`
	PrivateIP  string           `json:"private_ip"`
	Rules      []XEC2SGRuleSpec `json:"rules"`
}

// XEC2SGRuleSpec mirrors store.XEC2SecurityRule fields needed for nft.
type XEC2SGRuleSpec struct {
	Direction string `json:"direction"` // ingress | egress
	Protocol  string `json:"protocol"`  // tcp | udp | icmp | all
	PortMin   int    `json:"port_min"`
	PortMax   int    `json:"port_max"`
	CIDR      string `json:"cidr"`
}

// ParseXEC2SGSpec decodes and validates the apply payload.
func ParseXEC2SGSpec(raw []byte) (XEC2SGSpec, error) {
	var s XEC2SGSpec
	if err := json.Unmarshal(raw, &s); err != nil {
		return XEC2SGSpec{}, fmt.Errorf("JSON xec2-sg inválido")
	}
	if strings.TrimSpace(s.GuestCIDR) == "" {
		s.GuestCIDR = defaultXEC2GuestCIDR
	}
	if _, _, err := net.ParseCIDR(s.GuestCIDR); err != nil {
		return XEC2SGSpec{}, fmt.Errorf("guest_cidr inválido: %s", s.GuestCIDR)
	}
	for i := range s.Guests {
		g := &s.Guests[i]
		ip := strings.TrimSpace(g.PrivateIP)
		if g.InstanceID == 0 || net.ParseIP(ip) == nil {
			return XEC2SGSpec{}, fmt.Errorf("guest incompleto (instance_id/private_ip)")
		}
		g.PrivateIP = ip
		for j := range g.Rules {
			r := &g.Rules[j]
			r.Direction = strings.ToLower(strings.TrimSpace(r.Direction))
			r.Protocol = strings.ToLower(strings.TrimSpace(r.Protocol))
			r.CIDR = strings.TrimSpace(r.CIDR)
			if r.Direction != "ingress" && r.Direction != "egress" {
				return XEC2SGSpec{}, fmt.Errorf("direction inválida %q", r.Direction)
			}
			switch r.Protocol {
			case "tcp", "udp", "icmp", "all":
			default:
				return XEC2SGSpec{}, fmt.Errorf("protocol inválido %q", r.Protocol)
			}
			if _, _, err := net.ParseCIDR(r.CIDR); err != nil {
				return XEC2SGSpec{}, fmt.Errorf("cidr inválido %q", r.CIDR)
			}
		}
	}
	return s, nil
}

// RenderXEC2SGNft builds an nftables script: FORWARD filter for the XEC2
// guest pool only (never eth0/wan0). Ingress is default-deny per guest;
// egress is allow-all when the guest has no egress rules (AWS-like),
// otherwise default-deny + listed allows.
func RenderXEC2SGNft(s XEC2SGSpec) string {
	guestCIDR := strings.TrimSpace(s.GuestCIDR)
	if guestCIDR == "" {
		guestCIDR = defaultXEC2GuestCIDR
	}
	var b strings.Builder
	b.WriteString("# Gerado por xvpn-user-provision xec2-sg-apply. Não edite.\n")
	b.WriteString("# Scope: só pool XEC2 (")
	b.WriteString(guestCIDR)
	b.WriteString("). Sem regras em eth0/wan0.\n")
	b.WriteString("destroy table inet xvpn-xec2-sg\n")
	b.WriteString("table inet xvpn-xec2-sg {\n")
	b.WriteString("  chain forward {\n")
	b.WriteString("    type filter hook forward priority 5; policy accept;\n")
	b.WriteString("    ip daddr " + guestCIDR + " jump xec2-ingress\n")
	b.WriteString("    ip saddr " + guestCIDR + " jump xec2-egress\n")
	b.WriteString("  }\n")
	b.WriteString("  chain xec2-ingress {\n")
	b.WriteString("    ct state established,related accept\n")
	for _, g := range s.Guests {
		b.WriteString("    ip daddr " + g.PrivateIP + " jump xec2-in-" + strconv.FormatUint(uint64(g.InstanceID), 10) + "\n")
	}
	b.WriteString("    drop\n")
	b.WriteString("  }\n")
	b.WriteString("  chain xec2-egress {\n")
	b.WriteString("    ct state established,related accept\n")
	for _, g := range s.Guests {
		b.WriteString("    ip saddr " + g.PrivateIP + " jump xec2-eg-" + strconv.FormatUint(uint64(g.InstanceID), 10) + "\n")
	}
	b.WriteString("    drop\n")
	b.WriteString("  }\n")
	for _, g := range s.Guests {
		id := strconv.FormatUint(uint64(g.InstanceID), 10)
		b.WriteString("  chain xec2-in-" + id + " {\n")
		for _, r := range g.Rules {
			if r.Direction != "ingress" {
				continue
			}
			writeXEC2SGAllow(&b, "saddr", r)
		}
		b.WriteString("    drop\n")
		b.WriteString("  }\n")
		b.WriteString("  chain xec2-eg-" + id + " {\n")
		var egress []XEC2SGRuleSpec
		for _, r := range g.Rules {
			if r.Direction == "egress" {
				egress = append(egress, r)
			}
		}
		if len(egress) == 0 {
			b.WriteString("    accept\n")
		} else {
			for _, r := range egress {
				writeXEC2SGAllow(&b, "daddr", r)
			}
			b.WriteString("    drop\n")
		}
		b.WriteString("  }\n")
	}
	b.WriteString("}\n")
	return b.String()
}

func writeXEC2SGAllow(b *strings.Builder, peerAddrField string, r XEC2SGRuleSpec) {
	peer := "ip " + peerAddrField + " " + r.CIDR
	proto := r.Protocol
	switch proto {
	case "all":
		b.WriteString("    " + peer + " accept\n")
	case "icmp":
		b.WriteString("    " + peer + " meta l4proto icmp accept\n")
	case "tcp", "udp":
		ports := formatNftPortRange(r.PortMin, r.PortMax)
		if ports == "" {
			b.WriteString("    " + peer + " meta l4proto " + proto + " accept\n")
			return
		}
		b.WriteString("    " + peer + " " + proto + " dport " + ports + " accept\n")
	}
}

func formatNftPortRange(min, max int) string {
	if min <= 0 && max <= 0 {
		return ""
	}
	if min <= 0 {
		min = max
	}
	if max <= 0 {
		max = min
	}
	if min == max {
		return strconv.Itoa(min)
	}
	return strconv.Itoa(min) + "-" + strconv.Itoa(max)
}

// ApplyXEC2SG writes /etc/xvpn/xec2-sg.nft and loads it with nft -f.
func ApplyXEC2SG(r Runner, stdin io.Reader) error {
	raw, err := io.ReadAll(stdin)
	if err != nil {
		return fmt.Errorf("lendo payload xec2-sg: %w", err)
	}
	s, err := ParseXEC2SGSpec(raw)
	if err != nil {
		return err
	}
	script := RenderXEC2SGNft(s)
	if err := r.MkdirAll("/etc/xvpn", 0o755); err != nil {
		return fmt.Errorf("mkdir /etc/xvpn: %w", err)
	}
	if err := r.WriteFile(xec2SGNftPath, script, 0644); err != nil {
		return fmt.Errorf("gravando %s: %w", xec2SGNftPath, err)
	}
	return r.NftFile(xec2SGNftPath)
}
