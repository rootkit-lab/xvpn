package store

import (
	"errors"
	"testing"

	"gorm.io/gorm"
)

// Well-known ed25519 test public key (OpenSSH format).
const testEd25519Pub = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILTYoGsWEHYK4VLPmEChWGOybBFUiOkQ4LIvw5gTf0II xec2-test"

func TestXEC2SecurityGroupCRUD(t *testing.T) {
	st := openXEC2TestStore(t)
	var client Client
	_ = st.DB.First(&client)

	sg := &XEC2SecurityGroup{ClientID: client.ID, Name: "web", Description: "default deny"}
	if err := st.CreateXEC2SecurityGroup(sg); err != nil {
		t.Fatalf("create sg: %v", err)
	}
	if sg.ID == 0 {
		t.Fatal("expected id")
	}

	list, err := st.ListXEC2SecurityGroups(client.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %d %v", len(list), err)
	}
	if len(list[0].Rules) != 0 {
		t.Fatal("new SG must be default-deny (no rules)")
	}

	got, err := st.GetXEC2SecurityGroup(sg.ID)
	if err != nil || got.Name != "web" {
		t.Fatalf("get: %+v %v", got, err)
	}

	rule := &XEC2SecurityRule{
		SecurityGroupID: sg.ID,
		Direction:       XEC2RuleIngress,
		Protocol:        XEC2ProtoTCP,
		PortRangeMin:    22,
		PortRangeMax:    22,
		CIDR:            "10.66.80.0/20",
		Description:     "SSH from VPN",
	}
	if err := st.AddXEC2SecurityRule(rule); err != nil {
		t.Fatalf("add rule: %v", err)
	}
	got, _ = st.GetXEC2SecurityGroup(sg.ID)
	if len(got.Rules) != 1 || got.Rules[0].PortRangeMin != 22 {
		t.Fatalf("rules: %+v", got.Rules)
	}

	if err := st.DeleteXEC2SecurityRule(rule.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteXEC2SecurityRule(rule.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("delete missing: %v", err)
	}
	got, _ = st.GetXEC2SecurityGroup(sg.ID)
	if len(got.Rules) != 0 {
		t.Fatalf("after delete rules: %d", len(got.Rules))
	}
}

func TestXEC2RDPDefaultAndPublicDeny(t *testing.T) {
	t.Parallel()
	def := DefaultWindowsRDPRule(1)
	if def.PortRangeMin != XEC2RDPPort || def.CIDR != XEC2VPNIngressCIDR {
		t.Fatalf("default RDP: %+v", def)
	}
	if !IsXEC2VPNIngressCIDR(def.CIDR) {
		t.Fatal("default CIDR should be VPN")
	}
	if err := ValidateXEC2SecurityRule(&def); err != nil {
		t.Fatalf("default rule valid: %v", err)
	}

	bad := XEC2SecurityRule{
		Direction:    XEC2RuleIngress,
		Protocol:     XEC2ProtoTCP,
		PortRangeMin: 3389,
		PortRangeMax: 3389,
		CIDR:         "0.0.0.0/0",
	}
	if err := ValidateXEC2SecurityRule(&bad); !errors.Is(err, ErrXEC2RDPPublicDenied) {
		t.Fatalf("want rdp public denied, got %v", err)
	}

	// all + public also covers RDP
	badAll := XEC2SecurityRule{
		Direction: XEC2RuleIngress,
		Protocol:  XEC2ProtoAll,
		CIDR:      "0.0.0.0/0",
	}
	if err := ValidateXEC2SecurityRule(&badAll); !errors.Is(err, ErrXEC2RDPPublicDenied) {
		t.Fatalf("all/public: %v", err)
	}

	// SSH public is allowed (not RDP)
	sshPub := XEC2SecurityRule{
		Direction:    XEC2RuleIngress,
		Protocol:     XEC2ProtoTCP,
		PortRangeMin: 22,
		PortRangeMax: 22,
		CIDR:         "0.0.0.0/0",
	}
	if err := ValidateXEC2SecurityRule(&sshPub); err != nil {
		t.Fatalf("ssh public ok: %v", err)
	}
}

func TestXEC2AddRDPPublicRuleRejected(t *testing.T) {
	st := openXEC2TestStore(t)
	var client Client
	_ = st.DB.First(&client)
	sg := &XEC2SecurityGroup{ClientID: client.ID, Name: "win-sg"}
	_ = st.CreateXEC2SecurityGroup(sg)

	err := st.AddXEC2SecurityRule(&XEC2SecurityRule{
		SecurityGroupID: sg.ID,
		Direction:       XEC2RuleIngress,
		Protocol:        XEC2ProtoTCP,
		PortRangeMin:    3389,
		PortRangeMax:    3389,
		CIDR:            "0.0.0.0/0",
	})
	if !errors.Is(err, ErrXEC2RDPPublicDenied) {
		t.Fatalf("want rdp denied, got %v", err)
	}

	ok := DefaultWindowsRDPRule(sg.ID)
	if err := st.AddXEC2SecurityRule(&ok); err != nil {
		t.Fatalf("vpn rdp: %v", err)
	}
}

func TestXEC2KeyPairCRUD(t *testing.T) {
	st := openXEC2TestStore(t)
	var client Client
	_ = st.DB.First(&client)

	kp := &XEC2KeyPair{ClientID: client.ID, Name: "laptop", PublicKey: testEd25519Pub}
	if err := st.CreateXEC2KeyPair(kp); err != nil {
		t.Fatalf("create: %v", err)
	}
	if kp.ID == 0 || kp.Fingerprint == "" || !hasSHA256Prefix(kp.Fingerprint) {
		t.Fatalf("fingerprint: %+v", kp)
	}

	list, err := st.ListXEC2KeyPairs(client.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %d %v", len(list), err)
	}
	got, err := st.GetXEC2KeyPair(kp.ID)
	if err != nil || got.Name != "laptop" {
		t.Fatalf("get: %+v %v", got, err)
	}

	if err := st.CreateXEC2KeyPair(&XEC2KeyPair{
		ClientID: client.ID, Name: "bad", PublicKey: "not-a-key",
	}); !errors.Is(err, ErrXEC2InvalidKeyPair) {
		t.Fatalf("invalid key: %v", err)
	}

	if err := st.DeleteXEC2KeyPair(kp.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetXEC2KeyPair(kp.ID); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("after delete: %v", err)
	}
}

func hasSHA256Prefix(s string) bool {
	return len(s) > 7 && s[:7] == "SHA256:"
}
