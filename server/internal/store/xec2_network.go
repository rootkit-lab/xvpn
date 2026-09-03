package store

import (
	"errors"
	"fmt"
	"net"
	"strings"

	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/wireguard"
)

// XEC2 guest overlay pool (control-plane allocation).
// Outside client tenancy /20 (10.66.80.0–10.66.95.255) and infra 10.66.66.0/24.
// Data-plane wiring to libvirt/dnsmasq is a later phase — see discussion #1.
const (
	XEC2PrivateSubnetCIDR = "10.66.96.0/24"
	XEC2VPNDomainSuffix   = ".ec2.corp.ihuull.com"
)

var (
	// ErrXEC2IPExhausted is returned when the XEC2 private pool has no free host.
	ErrXEC2IPExhausted = errors.New("xec2_ip_exhausted")
)

// DefaultXEC2VPNDomain builds the default VPN FQDN for an instance name.
func DefaultXEC2VPNDomain(name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return ""
	}
	return name + XEC2VPNDomainSuffix
}

// AllocateXEC2PrivateIP returns the next free address in XEC2PrivateSubnetCIDR
// among non-terminated instances (plain IPv4, no /32 suffix).
func (s *Store) AllocateXEC2PrivateIP() (string, error) {
	if s == nil || s.DB == nil {
		return "", gorm.ErrInvalidDB
	}
	var used []string
	err := s.DB.Model(&XEC2Instance{}).
		Where("status IN ?", xec2ActiveStatusClause()).
		Where("private_ip != '' AND private_ip IS NOT NULL").
		Pluck("private_ip", &used).Error
	if err != nil {
		return "", err
	}
	raw, err := wireguard.AllocateIP(XEC2PrivateSubnetCIDR, used)
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrXEC2IPExhausted, err)
	}
	ip, _, err := net.ParseCIDR(raw)
	if err != nil {
		// AllocateIP may already return bare IP in edge cases; accept plain.
		if parsed := net.ParseIP(strings.TrimSpace(raw)); parsed != nil {
			return parsed.String(), nil
		}
		return "", fmt.Errorf("%w: bad allocate result %q", ErrXEC2IPExhausted, raw)
	}
	return ip.String(), nil
}

// assignXEC2NetworkingDefaults fills PrivateIP and VPNDomain when empty.
// Does not overwrite caller-supplied values. Does not persist.
func (s *Store) assignXEC2NetworkingDefaults(inst *XEC2Instance) error {
	if inst == nil {
		return fmt.Errorf("xec2 instance nil")
	}
	if strings.TrimSpace(inst.PrivateIP) == "" {
		ip, err := s.AllocateXEC2PrivateIP()
		if err != nil {
			return err
		}
		inst.PrivateIP = ip
	}
	if strings.TrimSpace(inst.VPNDomain) == "" {
		inst.VPNDomain = DefaultXEC2VPNDomain(inst.Name)
	}
	return nil
}

// EnsureXEC2InstanceNetworking persists missing private_ip for any live instance.
// VPN domain is backfilled only for legacy rows that still lack both fields —
// intentional Detach(vpn) must not be undone on the next List/Get.
func (s *Store) EnsureXEC2InstanceNetworking(id uint) (*XEC2Instance, error) {
	if s == nil || s.DB == nil {
		return nil, gorm.ErrInvalidDB
	}
	inst, err := s.GetXEC2Instance(id)
	if err != nil {
		return nil, err
	}
	if inst.Status == XEC2StatusTerminated {
		return inst, nil
	}
	needIP := strings.TrimSpace(inst.PrivateIP) == ""
	needVPN := strings.TrimSpace(inst.VPNDomain) == "" && needIP
	if !needIP && !needVPN {
		return inst, nil
	}
	updates := map[string]any{}
	if needIP {
		ip, err := s.AllocateXEC2PrivateIP()
		if err != nil {
			return nil, err
		}
		updates["private_ip"] = ip
		inst.PrivateIP = ip
	}
	if needVPN {
		dom := DefaultXEC2VPNDomain(inst.Name)
		updates["vpn_domain"] = dom
		inst.VPNDomain = dom
	}
	if err := s.DB.Model(&XEC2Instance{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		return nil, err
	}
	return inst, nil
}
