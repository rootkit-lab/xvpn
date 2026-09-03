package store

import (
	"errors"
	"strings"
	"testing"

	"gorm.io/gorm"
)

func TestXEC2ValidateDomain(t *testing.T) {
	t.Parallel()

	ok, err := ValidateXEC2Domain(XEC2DomainVisibilityPublic, "VM1.Client.COM")
	if err != nil {
		t.Fatalf("public normalize: %v", err)
	}
	if ok != "vm1.client.com" {
		t.Fatalf("want lowercase, got %q", ok)
	}

	ok, err = ValidateXEC2Domain(XEC2DomainVisibilityPublic, "vm1.ec2.ihuull.com")
	if err != nil || ok != "vm1.ec2.ihuull.com" {
		t.Fatalf("ec2 public: %q %v", ok, err)
	}

	if _, err := ValidateXEC2Domain(XEC2DomainVisibilityPublic, "vm1"); err == nil {
		t.Fatal("single-label public should fail")
	}
	if _, err := ValidateXEC2Domain(XEC2DomainVisibilityPublic, "bad_host.example.com"); err == nil {
		t.Fatal("underscore should fail")
	}
	if _, err := ValidateXEC2Domain(XEC2DomainVisibilityPublic, "vm.corp.ihuull.com"); !errors.Is(err, ErrXEC2DomainForbidden) {
		t.Fatalf("corp.ihuull public: %v", err)
	}
	if _, err := ValidateXEC2Domain(XEC2DomainVisibilityPublic, "vm.corp"); !errors.Is(err, ErrXEC2DomainForbidden) {
		t.Fatalf(".corp public: %v", err)
	}

	ok, err = ValidateXEC2Domain(XEC2DomainVisibilityVPN, "App-01.CORP.ihuull.com")
	if err != nil || ok != "app-01.corp.ihuull.com" {
		t.Fatalf("vpn normalize: %q %v", ok, err)
	}
	ok, err = ValidateXEC2Domain(XEC2DomainVisibilityVPN, "vm1.corp")
	if err != nil || ok != "vm1.corp" {
		t.Fatalf("vpn .corp: %q %v", ok, err)
	}
	if _, err := ValidateXEC2Domain(XEC2DomainVisibilityVPN, "vm1.client.com"); !errors.Is(err, ErrXEC2DomainForbidden) {
		t.Fatalf("vpn public FQDN: %v", err)
	}
	if _, err := ValidateXEC2Domain("weird", "a.b.com"); !errors.Is(err, ErrXEC2InvalidDomain) {
		t.Fatalf("bad visibility: %v", err)
	}

	long := strings.Repeat("a", 252) + ".com" // 256 chars
	if _, err := ValidateXEC2Domain(XEC2DomainVisibilityPublic, long); err == nil {
		t.Fatal("overlong domain should fail")
	}
}

func TestXEC2AttachDetachDomain(t *testing.T) {
	st := openXEC2TestStore(t)
	client := Client{}
	if err := st.DB.First(&client).Error; err != nil {
		t.Fatal(err)
	}
	other := Client{Slug: "other", DisplayName: "Other"}
	if err := st.DB.Create(&other).Error; err != nil {
		t.Fatal(err)
	}

	a := &XEC2Instance{ClientID: client.ID, Name: "dns-a", PlanName: "ec2.nano", OSType: XEC2OSLinux}
	if err := st.CreateXEC2Instance(a); err != nil {
		t.Fatal(err)
	}
	b := &XEC2Instance{ClientID: client.ID, Name: "dns-b", PlanName: "ec2.nano", OSType: XEC2OSLinux}
	if err := st.CreateXEC2Instance(b); err != nil {
		t.Fatal(err)
	}

	updated, err := st.AttachXEC2Domain(a.ID, client.ID, XEC2DomainVisibilityPublic, "VM1.Client.COM")
	if err != nil {
		t.Fatal(err)
	}
	if updated.PublicDomain != "vm1.client.com" {
		t.Fatalf("public: %+v", updated)
	}

	updated, err = st.AttachXEC2Domain(a.ID, client.ID, XEC2DomainVisibilityVPN, "vm1.corp.ihuull.com")
	if err != nil {
		t.Fatal(err)
	}
	if updated.VPNDomain != "vm1.corp.ihuull.com" || updated.PublicDomain != "vm1.client.com" {
		t.Fatalf("both domains: %+v", updated)
	}

	_, err = st.AttachXEC2Domain(b.ID, client.ID, XEC2DomainVisibilityPublic, "vm1.client.com")
	if !errors.Is(err, ErrXEC2DomainInUse) {
		t.Fatalf("duplicate public: %v", err)
	}
	_, err = st.AttachXEC2Domain(b.ID, client.ID, XEC2DomainVisibilityVPN, "vm1.corp.ihuull.com")
	if !errors.Is(err, ErrXEC2DomainInUse) {
		t.Fatalf("duplicate vpn: %v", err)
	}

	_, err = st.AttachXEC2Domain(a.ID, other.ID, XEC2DomainVisibilityPublic, "other.example.com")
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("cross-tenant attach: %v", err)
	}

	cleared, err := st.DetachXEC2Domain(a.ID, client.ID, XEC2DomainVisibilityPublic)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.PublicDomain != "" || cleared.VPNDomain != "vm1.corp.ihuull.com" {
		t.Fatalf("detach public: %+v", cleared)
	}
	cleared, err = st.DetachXEC2Domain(a.ID, client.ID, XEC2DomainVisibilityVPN)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.VPNDomain != "" {
		t.Fatalf("detach vpn: %+v", cleared)
	}

	again, err := st.AttachXEC2Domain(b.ID, client.ID, XEC2DomainVisibilityPublic, "vm1.client.com")
	if err != nil || again.PublicDomain != "vm1.client.com" {
		t.Fatalf("reattach: %+v %v", again, err)
	}

	_, err = st.DetachXEC2Domain(a.ID, other.ID, XEC2DomainVisibilityPublic)
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("cross-tenant detach: %v", err)
	}
}

func TestXEC2RenderCorpDNSRecords(t *testing.T) {
	t.Parallel()
	rows := []XEC2Instance{
		{Status: XEC2StatusRunning, VPNDomain: "a.corp.ihuull.com", PrivateIP: "10.66.66.10"},
		{Status: XEC2StatusStopped, VPNDomain: "b.corp", PrivateIP: "10.66.66.11"},
		{Status: XEC2StatusTerminated, VPNDomain: "dead.corp.ihuull.com", PrivateIP: "10.66.66.12"},
		{Status: XEC2StatusRunning, VPNDomain: "", PrivateIP: "10.66.66.13"},
		{Status: XEC2StatusRunning, VPNDomain: "c.corp.ihuull.com", PrivateIP: ""},
		{Status: XEC2StatusPending, VPNDomain: "d.corp.ihuull.com", PrivateIP: "10.66.66.14"},
	}
	got := RenderXEC2CorpDNSRecords(rows)
	if len(got) != 3 {
		t.Fatalf("want 3 records, got %+v", got)
	}
	if got[0].Hostname != "a.corp.ihuull.com" || got[0].IPv4 != "10.66.66.10" {
		t.Fatalf("first: %+v", got[0])
	}
	if got[1].Hostname != "b.corp" || got[2].Hostname != "d.corp.ihuull.com" {
		t.Fatalf("rest: %+v", got)
	}
}
