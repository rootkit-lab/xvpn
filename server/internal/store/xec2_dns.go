package store

import (
	"errors"
	"fmt"
	"strings"
	"unicode"

	"gorm.io/gorm"

	"github.com/rootkit-lab/xvpn/server/internal/corpdns"
)

// Domain visibility for XEC2 XDNS attach (issue #124).
const (
	XEC2DomainVisibilityPublic = "public"
	XEC2DomainVisibilityVPN    = "vpn"
)

var (
	// ErrXEC2InvalidDomain is returned when visibility/domain fail validation.
	ErrXEC2InvalidDomain = errors.New("xec2_invalid_domain")
	// ErrXEC2DomainInUse is returned when the domain is already attached to a live instance.
	ErrXEC2DomainInUse = errors.New("xec2_domain_in_use")
	// ErrXEC2DomainForbidden is returned when a public domain uses a VPN/corp suffix (or vice versa).
	ErrXEC2DomainForbidden = errors.New("xec2_domain_forbidden")
)

const xec2MaxDomainLen = 255

// ValidateXEC2Domain normalizes and validates a domain for the given visibility.
// Returns the lowercase trimmed domain on success.
func ValidateXEC2Domain(visibility string, domain string) (string, error) {
	vis := strings.ToLower(strings.TrimSpace(visibility))
	d := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(domain, ".")))
	if d == "" {
		return "", fmt.Errorf("%w: empty domain", ErrXEC2InvalidDomain)
	}
	if len(d) > xec2MaxDomainLen {
		return "", fmt.Errorf("%w: domain longer than %d", ErrXEC2InvalidDomain, xec2MaxDomainLen)
	}
	if err := validateRFC1123Hostname(d); err != nil {
		return "", fmt.Errorf("%w: %v", ErrXEC2InvalidDomain, err)
	}

	switch vis {
	case XEC2DomainVisibilityPublic:
		if isVPNCorpDomain(d) {
			return "", fmt.Errorf("%w: public domain cannot use .corp / .corp.ihuull.com", ErrXEC2DomainForbidden)
		}
		// Public must be a multi-label FQDN (e.g. vm1.client.com).
		if !strings.Contains(d, ".") {
			return "", fmt.Errorf("%w: public domain must be a FQDN", ErrXEC2InvalidDomain)
		}
	case XEC2DomainVisibilityVPN:
		if !isVPNCorpDomain(d) {
			return "", fmt.Errorf("%w: vpn domain must end with .corp.ihuull.com or .corp", ErrXEC2DomainForbidden)
		}
	default:
		return "", fmt.Errorf("%w: visibility %q", ErrXEC2InvalidDomain, visibility)
	}
	return d, nil
}

func isVPNCorpDomain(d string) bool {
	return d == "corp" ||
		strings.HasSuffix(d, ".corp") ||
		d == "corp.ihuull.com" ||
		strings.HasSuffix(d, ".corp.ihuull.com")
}

// validateRFC1123Hostname checks hostname syntax (labels, length, charset).
func validateRFC1123Hostname(d string) error {
	if strings.Contains(d, "..") {
		return fmt.Errorf("empty label")
	}
	labels := strings.Split(d, ".")
	if len(labels) == 0 {
		return fmt.Errorf("empty hostname")
	}
	for _, label := range labels {
		if label == "" {
			return fmt.Errorf("empty label")
		}
		if len(label) > 63 {
			return fmt.Errorf("label longer than 63")
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return fmt.Errorf("label cannot start/end with hyphen")
		}
		for _, r := range label {
			if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' {
				continue
			}
			return fmt.Errorf("invalid character %q", r)
		}
	}
	return nil
}

// AttachXEC2Domain sets PublicDomain or VPNDomain after tenant + uniqueness checks.
func (s *Store) AttachXEC2Domain(instanceID uint, clientID uint, visibility string, domain string) (*XEC2Instance, error) {
	if s == nil || s.DB == nil {
		return nil, gorm.ErrInvalidDB
	}
	norm, err := ValidateXEC2Domain(visibility, domain)
	if err != nil {
		return nil, err
	}
	vis := strings.ToLower(strings.TrimSpace(visibility))

	inst, err := s.GetXEC2Instance(instanceID)
	if err != nil {
		return nil, err
	}
	if inst.ClientID != clientID {
		return nil, gorm.ErrRecordNotFound
	}
	if inst.Status == XEC2StatusTerminated {
		return nil, fmt.Errorf("%w: instance terminated", ErrXEC2InvalidDomain)
	}

	var conflict int64
	err = s.DB.Model(&XEC2Instance{}).
		Where("status IN ?", xec2ActiveStatusClause()).
		Where("id != ?", instanceID).
		Where("public_domain = ? OR vpn_domain = ?", norm, norm).
		Count(&conflict).Error
	if err != nil {
		return nil, err
	}
	if conflict > 0 {
		return nil, fmt.Errorf("%w: %s", ErrXEC2DomainInUse, norm)
	}

	updates := map[string]any{}
	switch vis {
	case XEC2DomainVisibilityPublic:
		updates["public_domain"] = norm
	case XEC2DomainVisibilityVPN:
		updates["vpn_domain"] = norm
	}
	if err := s.DB.Model(&XEC2Instance{}).Where("id = ?", instanceID).Updates(updates).Error; err != nil {
		return nil, err
	}
	return s.GetXEC2Instance(instanceID)
}

// DetachXEC2Domain clears PublicDomain or VPNDomain for a tenant-owned instance.
func (s *Store) DetachXEC2Domain(instanceID uint, clientID uint, visibility string) (*XEC2Instance, error) {
	if s == nil || s.DB == nil {
		return nil, gorm.ErrInvalidDB
	}
	vis := strings.ToLower(strings.TrimSpace(visibility))
	switch vis {
	case XEC2DomainVisibilityPublic, XEC2DomainVisibilityVPN:
	default:
		return nil, fmt.Errorf("%w: visibility %q", ErrXEC2InvalidDomain, visibility)
	}

	inst, err := s.GetXEC2Instance(instanceID)
	if err != nil {
		return nil, err
	}
	if inst.ClientID != clientID {
		return nil, gorm.ErrRecordNotFound
	}

	col := "public_domain"
	if vis == XEC2DomainVisibilityVPN {
		col = "vpn_domain"
	}
	// UpdateColumn forces zero-value writes (GORM Updates may skip "").
	if err := s.DB.Model(&XEC2Instance{}).Where("id = ?", instanceID).UpdateColumn(col, "").Error; err != nil {
		return nil, err
	}
	return s.GetXEC2Instance(instanceID)
}

// RenderXEC2CorpDNSRecords builds corp dnsmasq A records from live VPN-attached instances.
func RenderXEC2CorpDNSRecords(instances []XEC2Instance) []corpdns.Record {
	out := make([]corpdns.Record, 0, len(instances))
	for _, inst := range instances {
		if inst.Status == XEC2StatusTerminated {
			continue
		}
		host := strings.TrimSpace(inst.VPNDomain)
		ip := strings.TrimSpace(inst.PrivateIP)
		if host == "" || ip == "" {
			continue
		}
		out = append(out, corpdns.Record{Hostname: host, IPv4: ip})
	}
	return out
}
