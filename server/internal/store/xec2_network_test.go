package store

import (
	"errors"
	"net"
	"strings"
	"testing"

	"gorm.io/gorm"
)

func TestXEC2CreateAllocatesPrivateIPAndVPNDomain(t *testing.T) {
	st := openXEC2TestStore(t)
	var client Client
	if err := st.DB.First(&client).Error; err != nil {
		t.Fatal(err)
	}

	inst := &XEC2Instance{
		ClientID: client.ID,
		Name:     "teste",
		PlanName: "ec2.small",
		OSType:   XEC2OSWindows,
	}
	if err := st.CreateXEC2Instance(inst); err != nil {
		t.Fatalf("create: %v", err)
	}
	if inst.PrivateIP == "" {
		t.Fatal("expected private_ip allocated")
	}
	if net.ParseIP(inst.PrivateIP) == nil || !strings.HasPrefix(inst.PrivateIP, "10.66.96.") {
		t.Fatalf("private_ip in XEC2 pool, got %q", inst.PrivateIP)
	}
	wantVPN := "teste.ec2.corp.ihuull.com"
	if inst.VPNDomain != wantVPN {
		t.Fatalf("vpn_domain: got %q want %q", inst.VPNDomain, wantVPN)
	}

	second := &XEC2Instance{
		ClientID: client.ID,
		Name:     "teste-b",
		PlanName: "ec2.nano",
	}
	if err := st.CreateXEC2Instance(second); err != nil {
		t.Fatalf("create second: %v", err)
	}
	if second.PrivateIP == "" || second.PrivateIP == inst.PrivateIP {
		t.Fatalf("second IP must differ: %q vs %q", second.PrivateIP, inst.PrivateIP)
	}
}

func TestEnsureXEC2InstanceNetworkingBackfill(t *testing.T) {
	st := openXEC2TestStore(t)
	var client Client
	_ = st.DB.First(&client)

	legacy := XEC2Instance{
		ClientID: client.ID,
		Name:     "legacy-vm",
		Hostname: "legacy-vm",
		PlanName: "ec2.micro",
		VCPU:     1,
		MemoryMB: 2048,
		DiskGB:   40,
		OSType:   XEC2OSLinux,
		Status:   XEC2StatusRunning,
	}
	if err := st.DB.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}

	got, err := st.EnsureXEC2InstanceNetworking(legacy.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.PrivateIP == "" || got.VPNDomain != "legacy-vm.ec2.corp.ihuull.com" {
		t.Fatalf("backfill: %+v", got)
	}

	again, err := st.EnsureXEC2InstanceNetworking(legacy.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.PrivateIP != got.PrivateIP || again.VPNDomain != got.VPNDomain {
		t.Fatalf("idempotent mismatch: %+v vs %+v", again, got)
	}

	// Intentional VPN detach must not be re-filled once private_ip exists.
	if err := st.DB.Model(&XEC2Instance{}).Where("id = ?", legacy.ID).UpdateColumn("vpn_domain", "").Error; err != nil {
		t.Fatal(err)
	}
	afterDetach, err := st.EnsureXEC2InstanceNetworking(legacy.ID)
	if err != nil {
		t.Fatal(err)
	}
	if afterDetach.VPNDomain != "" {
		t.Fatalf("must not restore vpn after detach: %+v", afterDetach)
	}
	if afterDetach.PrivateIP != got.PrivateIP {
		t.Fatalf("private_ip changed: %q vs %q", afterDetach.PrivateIP, got.PrivateIP)
	}
}

func TestDefaultXEC2VPNDomain(t *testing.T) {
	t.Parallel()
	if DefaultXEC2VPNDomain("Web") != "web.ec2.corp.ihuull.com" {
		t.Fatal(DefaultXEC2VPNDomain("Web"))
	}
	if DefaultXEC2VPNDomain("") != "" {
		t.Fatal("empty")
	}
}

func TestAllocateXEC2PrivateIPNilStore(t *testing.T) {
	t.Parallel()
	var st *Store
	_, err := st.AllocateXEC2PrivateIP()
	if !errors.Is(err, gorm.ErrInvalidDB) {
		t.Fatalf("want ErrInvalidDB, got %v", err)
	}
}
