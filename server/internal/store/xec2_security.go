package store

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"

	"gorm.io/gorm"
)

// Security group / key-pair constants (issue #125).
const (
	XEC2RuleIngress = "ingress"
	XEC2RuleEgress  = "egress"

	XEC2ProtoTCP  = "tcp"
	XEC2ProtoUDP  = "udp"
	XEC2ProtoICMP = "icmp"
	XEC2ProtoAll  = "all"

	// XEC2VPNIngressCIDR is the default allow source for Windows RDP (never 0.0.0.0/0).
	XEC2VPNIngressCIDR = "10.66.0.0/16"
	// XEC2UsersPoolCIDR is the users overlay pool (also accepted for RDP ingress).
	XEC2UsersPoolCIDR = UsersPoolCIDR // 10.66.80.0/20

	XEC2RDPPort = 3389
)

var (
	ErrXEC2InvalidSecurityRule = errors.New("xec2_invalid_security_rule")
	ErrXEC2InvalidKeyPair      = errors.New("xec2_invalid_key_pair")
	ErrXEC2RDPPublicDenied     = errors.New("xec2_rdp_public_denied")
)

// XEC2SecurityGroup is a named firewall policy (default-deny until rules are added).
type XEC2SecurityGroup struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	ClientID    uint      `gorm:"index;not null" json:"client_id"`
	Name        string    `gorm:"not null;size:64" json:"name"`
	Description string    `gorm:"size:512" json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at"`

	Client Client             `gorm:"foreignKey:ClientID" json:"-"`
	Rules  []XEC2SecurityRule `gorm:"foreignKey:SecurityGroupID" json:"rules,omitempty"`
}

// XEC2SecurityRule is one allow rule (empty group = default-deny).
type XEC2SecurityRule struct {
	ID              uint      `gorm:"primaryKey" json:"id"`
	SecurityGroupID uint      `gorm:"index;not null" json:"security_group_id"`
	Direction       string    `gorm:"not null;size:16" json:"direction"`
	Protocol        string    `gorm:"not null;size:16" json:"protocol"`
	PortRangeMin    int       `gorm:"column:port_range_min" json:"port_range_min"`
	PortRangeMax    int       `gorm:"column:port_range_max" json:"port_range_max"`
	CIDR            string    `gorm:"column:cidr;not null;size:64" json:"cidr"`
	Description     string    `gorm:"size:512" json:"description,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
}

// XEC2KeyPair stores an OpenSSH public key for Linux VM inject / Windows optional.
type XEC2KeyPair struct {
	ID          uint      `gorm:"primaryKey" json:"id"`
	ClientID    uint      `gorm:"index;not null" json:"client_id"`
	Name        string    `gorm:"not null;size:64" json:"name"`
	Fingerprint string    `gorm:"not null;size:128;index" json:"fingerprint"`
	PublicKey   string    `gorm:"type:text;not null" json:"public_key"`
	CreatedAt   time.Time `json:"created_at"`

	Client Client `gorm:"foreignKey:ClientID" json:"-"`
}

// IsXEC2VPNIngressCIDR reports whether cidr is an allowed VPN source for RDP defaults.
func IsXEC2VPNIngressCIDR(cidr string) bool {
	cidr = strings.TrimSpace(cidr)
	return cidr == XEC2VPNIngressCIDR || cidr == XEC2UsersPoolCIDR || cidr == UsersCIDR
}

// DefaultWindowsRDPRule returns the default-deny-safe RDP ingress rule (VPN CIDR only).
func DefaultWindowsRDPRule(securityGroupID uint) XEC2SecurityRule {
	return XEC2SecurityRule{
		SecurityGroupID: securityGroupID,
		Direction:       XEC2RuleIngress,
		Protocol:        XEC2ProtoTCP,
		PortRangeMin:    XEC2RDPPort,
		PortRangeMax:    XEC2RDPPort,
		CIDR:            XEC2VPNIngressCIDR,
		Description:     "RDP (Windows) — VPN overlay only",
	}
}

// ValidateXEC2SecurityRule checks direction/protocol/ports/CIDR and RDP public deny.
func ValidateXEC2SecurityRule(rule *XEC2SecurityRule) error {
	if rule == nil {
		return fmt.Errorf("%w: nil", ErrXEC2InvalidSecurityRule)
	}
	dir := strings.ToLower(strings.TrimSpace(rule.Direction))
	switch dir {
	case XEC2RuleIngress, XEC2RuleEgress:
		rule.Direction = dir
	default:
		return fmt.Errorf("%w: direction %q", ErrXEC2InvalidSecurityRule, rule.Direction)
	}
	proto := strings.ToLower(strings.TrimSpace(rule.Protocol))
	switch proto {
	case XEC2ProtoTCP, XEC2ProtoUDP, XEC2ProtoICMP, XEC2ProtoAll:
		rule.Protocol = proto
	default:
		return fmt.Errorf("%w: protocol %q", ErrXEC2InvalidSecurityRule, rule.Protocol)
	}
	cidr := strings.TrimSpace(rule.CIDR)
	if _, _, err := net.ParseCIDR(cidr); err != nil {
		return fmt.Errorf("%w: cidr %q", ErrXEC2InvalidSecurityRule, rule.CIDR)
	}
	rule.CIDR = cidr

	if proto == XEC2ProtoTCP || proto == XEC2ProtoUDP {
		if rule.PortRangeMin < 0 || rule.PortRangeMax < 0 ||
			rule.PortRangeMin > 65535 || rule.PortRangeMax > 65535 ||
			rule.PortRangeMin > rule.PortRangeMax {
			return fmt.Errorf("%w: invalid port range %d-%d", ErrXEC2InvalidSecurityRule, rule.PortRangeMin, rule.PortRangeMax)
		}
	}

	// Invariant: RDP ingress must never default / open to the public Internet.
	if dir == XEC2RuleIngress && coversRDPPort(rule) && isPublicCIDR(cidr) {
		return fmt.Errorf("%w: RDP ingress must use VPN CIDR (e.g. %s), not %s",
			ErrXEC2RDPPublicDenied, XEC2VPNIngressCIDR, cidr)
	}
	return nil
}

func coversRDPPort(rule *XEC2SecurityRule) bool {
	if rule.Protocol == XEC2ProtoAll {
		return true
	}
	if rule.Protocol != XEC2ProtoTCP {
		return false
	}
	return rule.PortRangeMin <= XEC2RDPPort && rule.PortRangeMax >= XEC2RDPPort
}

func isPublicCIDR(cidr string) bool {
	return cidr == "0.0.0.0/0" || cidr == "::/0"
}

// XEC2SSHKeyFingerprint returns SHA256 fingerprint like ssh-keygen -lf.
func XEC2SSHKeyFingerprint(publicKey string) (string, error) {
	fields := strings.Fields(strings.TrimSpace(publicKey))
	if len(fields) < 2 {
		return "", fmt.Errorf("%w: expected OpenSSH public key line", ErrXEC2InvalidKeyPair)
	}
	typ := fields[0]
	if typ != "ssh-ed25519" && typ != "ssh-rsa" && !strings.HasPrefix(typ, "ecdsa-sha2-") {
		return "", fmt.Errorf("%w: unsupported key type %q", ErrXEC2InvalidKeyPair, typ)
	}
	blob, err := base64.StdEncoding.DecodeString(fields[1])
	if err != nil {
		return "", fmt.Errorf("%w: invalid key blob", ErrXEC2InvalidKeyPair)
	}
	sum := sha256.Sum256(blob)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(sum[:]), nil
}

// CreateXEC2SecurityGroup persists a new empty (default-deny) security group.
func (s *Store) CreateXEC2SecurityGroup(sg *XEC2SecurityGroup) error {
	if s == nil || s.DB == nil {
		return gorm.ErrInvalidDB
	}
	if sg == nil {
		return fmt.Errorf("xec2 security group nil")
	}
	if sg.ClientID == 0 {
		return fmt.Errorf("client_id required")
	}
	name := strings.TrimSpace(sg.Name)
	if name == "" || len(name) > 64 {
		return fmt.Errorf("%w: name", ErrXEC2InvalidSecurityRule)
	}
	sg.Name = name
	sg.Description = strings.TrimSpace(sg.Description)
	return s.DB.Create(sg).Error
}

// ListXEC2SecurityGroups returns groups for a client (newest first), with rules.
func (s *Store) ListXEC2SecurityGroups(clientID uint) ([]XEC2SecurityGroup, error) {
	if s == nil || s.DB == nil {
		return nil, gorm.ErrInvalidDB
	}
	var rows []XEC2SecurityGroup
	err := s.DB.Where("client_id = ?", clientID).
		Preload("Rules").
		Order("id DESC").
		Find(&rows).Error
	return rows, err
}

// GetXEC2SecurityGroup loads one group by id (with rules).
func (s *Store) GetXEC2SecurityGroup(id uint) (*XEC2SecurityGroup, error) {
	if s == nil || s.DB == nil {
		return nil, gorm.ErrInvalidDB
	}
	var sg XEC2SecurityGroup
	if err := s.DB.Preload("Rules").First(&sg, id).Error; err != nil {
		return nil, err
	}
	return &sg, nil
}

// AddXEC2SecurityRule validates and appends a rule to a security group.
func (s *Store) AddXEC2SecurityRule(rule *XEC2SecurityRule) error {
	if s == nil || s.DB == nil {
		return gorm.ErrInvalidDB
	}
	if rule == nil || rule.SecurityGroupID == 0 {
		return fmt.Errorf("%w: security_group_id required", ErrXEC2InvalidSecurityRule)
	}
	if _, err := s.GetXEC2SecurityGroup(rule.SecurityGroupID); err != nil {
		return err
	}
	if err := ValidateXEC2SecurityRule(rule); err != nil {
		return err
	}
	return s.DB.Create(rule).Error
}

// DeleteXEC2SecurityRule removes a rule by primary key.
func (s *Store) DeleteXEC2SecurityRule(id uint) error {
	if s == nil || s.DB == nil {
		return gorm.ErrInvalidDB
	}
	res := s.DB.Delete(&XEC2SecurityRule{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// CreateXEC2KeyPair validates the OpenSSH public key and persists fingerprint.
func (s *Store) CreateXEC2KeyPair(kp *XEC2KeyPair) error {
	if s == nil || s.DB == nil {
		return gorm.ErrInvalidDB
	}
	if kp == nil {
		return fmt.Errorf("xec2 key pair nil")
	}
	if kp.ClientID == 0 {
		return fmt.Errorf("client_id required")
	}
	name := strings.TrimSpace(kp.Name)
	if name == "" || len(name) > 64 {
		return fmt.Errorf("%w: name", ErrXEC2InvalidKeyPair)
	}
	pub := strings.TrimSpace(kp.PublicKey)
	fp, err := XEC2SSHKeyFingerprint(pub)
	if err != nil {
		return err
	}
	kp.Name = name
	kp.PublicKey = pub
	kp.Fingerprint = fp
	return s.DB.Create(kp).Error
}

// ListXEC2KeyPairs returns key pairs for a client (newest first).
func (s *Store) ListXEC2KeyPairs(clientID uint) ([]XEC2KeyPair, error) {
	if s == nil || s.DB == nil {
		return nil, gorm.ErrInvalidDB
	}
	var rows []XEC2KeyPair
	err := s.DB.Where("client_id = ?", clientID).Order("id DESC").Find(&rows).Error
	return rows, err
}

// GetXEC2KeyPair loads one key pair by id.
func (s *Store) GetXEC2KeyPair(id uint) (*XEC2KeyPair, error) {
	if s == nil || s.DB == nil {
		return nil, gorm.ErrInvalidDB
	}
	var kp XEC2KeyPair
	if err := s.DB.First(&kp, id).Error; err != nil {
		return nil, err
	}
	return &kp, nil
}

// DeleteXEC2KeyPair removes a key pair by primary key.
func (s *Store) DeleteXEC2KeyPair(id uint) error {
	if s == nil || s.DB == nil {
		return gorm.ErrInvalidDB
	}
	res := s.DB.Delete(&XEC2KeyPair{}, id)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
