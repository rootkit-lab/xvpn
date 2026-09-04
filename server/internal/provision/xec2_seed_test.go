package provision

import (
	"strings"
	"testing"
)

func baseXVDISpec() XEC2Spec {
	return XEC2Spec{
		Action:       XEC2ActionCreate,
		InstanceName: "ws-01",
		VCPU:         2,
		MemoryMB:     4096,
		DiskPath:     "/var/lib/libvirt/images/xec2/ws-01.qcow2",
		ImageID:      XEC2ImageXVDIUbuntu2404,
		OSType:       XEC2ImageXVDIUbuntu2404,
		VNCEnabled:   true,
	}
}

func TestIsXVDIImage(t *testing.T) {
	if !IsXVDIImage("linux", XEC2ImageXVDIUbuntu2404) {
		t.Fatal("xvdi ami should be detected")
	}
	if !IsXVDIImage(XEC2ImageXVDIUbuntu2404, "") {
		t.Fatal("xvdi via os_type should be detected")
	}
	if IsXVDIImage("linux", XEC2ImageUbuntu2404Desktop) {
		t.Fatal("plain desktop is not xvdi")
	}
}

func TestRenderDomainXMLSeedCdrom(t *testing.T) {
	spec := baseXVDISpec()
	spec.SeedISOPath = "/var/lib/libvirt/images/xec2/ws-01-seed.iso"
	xml, err := RenderDomainXML(spec)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(xml, "device='cdrom'") {
		t.Fatalf("expected cdrom seed disk:\n%s", xml)
	}
	if !strings.Contains(xml, "ws-01-seed.iso") {
		t.Fatalf("expected seed iso source:\n%s", xml)
	}
	if !strings.Contains(xml, "<readonly/>") {
		t.Fatalf("seed cdrom must be read-only:\n%s", xml)
	}
	// Invariant: VNC still loopback only.
	if strings.Contains(xml, "0.0.0.0") {
		t.Fatalf("VNC must stay loopback:\n%s", xml)
	}
}

func TestRenderDomainXMLNoSeedByDefault(t *testing.T) {
	xml, err := RenderDomainXML(baseXVDISpec())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(xml, "device='cdrom'") {
		t.Fatalf("no seed cdrom expected when SeedISOPath empty:\n%s", xml)
	}
}

func TestValidateRejectsBadSeedPath(t *testing.T) {
	spec := baseXVDISpec()
	spec.SeedISOPath = "/var/lib/libvirt/images/xec2/../../etc/evil.iso"
	if _, err := RenderDomainXML(spec); err == nil {
		t.Fatal("expected invalid seed_iso_path error")
	}
	spec.SeedISOPath = "/var/lib/libvirt/images/xec2/ws-01.qcow2" // not .iso
	if _, err := RenderDomainXML(spec); err == nil {
		t.Fatal("expected invalid seed_iso_path (non-iso) error")
	}
}

func TestBuildNoCloudSeedISO(t *testing.T) {
	fake := &FakeRunner{}
	d := NewXEC2Driver(fake)
	iso, err := d.BuildNoCloudSeedISO("ws-01", "instance-id: ws-01\n", "#cloud-config\n")
	if err != nil {
		t.Fatal(err)
	}
	if iso != "/var/lib/libvirt/images/xec2/ws-01-seed.iso" {
		t.Fatalf("iso path: %s", iso)
	}
	if _, ok := fake.Files["/var/lib/libvirt/images/xec2/ws-01-meta-data"]; !ok {
		t.Fatal("meta-data not written")
	}
	if _, ok := fake.Files["/var/lib/libvirt/images/xec2/ws-01-user-data"]; !ok {
		t.Fatal("user-data not written")
	}
	var genisoimage bool
	for _, c := range fake.Calls {
		if len(c) > 0 && c[0] == "genisoimage" {
			genisoimage = true
			if !contains(c, "cidata") {
				t.Fatalf("genisoimage must label cidata: %v", c)
			}
			// NoCloud só aceita entradas chamadas exactamente user-data e
			// meta-data na raiz do ISO. Os ficheiros em disco são scoped à
			// instância, logo o graft-point é obrigatório — sem ele o
			// cloud-init rejeita o volume e cai em DataSourceNone (sem enroll).
			if !contains(c, "-graft-points") {
				t.Fatalf("genisoimage must graft the seed names: %v", c)
			}
			if !contains(c, "user-data=/var/lib/libvirt/images/xec2/ws-01-user-data") {
				t.Fatalf("user-data graft-point missing: %v", c)
			}
			if !contains(c, "meta-data=/var/lib/libvirt/images/xec2/ws-01-meta-data") {
				t.Fatalf("meta-data graft-point missing: %v", c)
			}
			// Publicar os caminhos crus poria as entradas com o basename
			// errado (ws-01-user-data) dentro do ISO.
			if contains(c, "/var/lib/libvirt/images/xec2/ws-01-user-data") {
				t.Fatalf("raw path must not be published as an ISO entry: %v", c)
			}
		}
	}
	if !genisoimage {
		t.Fatalf("genisoimage not invoked: %v", fake.Calls)
	}
}

func TestDefineAndStartBuildsSeedWhenOptedIn(t *testing.T) {
	fake := &FakeRunner{ExistPaths: map[string]bool{
		"/var/lib/libvirt/images/xec2/ws-01.qcow2": true,
	}}
	d := NewXEC2Driver(fake)
	spec := baseXVDISpec()
	spec.CloudInitSeed = true
	spec.UserData = "#cloud-config\nruncmd:\n  - echo enroll\n"
	if err := d.DefineAndStart(spec); err != nil {
		t.Fatal(err)
	}
	// Seed ISO built and domain XML written with the cdrom.
	if _, ok := fake.Files["/var/lib/libvirt/xec2/ws-01.xml"]; !ok {
		t.Fatalf("domain xml not written: %v", fake.Files)
	}
	if !strings.Contains(fake.Files["/var/lib/libvirt/xec2/ws-01.xml"], "ws-01-seed.iso") {
		t.Fatalf("domain xml missing seed cdrom:\n%s", fake.Files["/var/lib/libvirt/xec2/ws-01.xml"])
	}
	if !fake.Defined["ws-01"] {
		t.Fatal("domain not defined")
	}
}

// contains helper is defined in provision_test.go.

func TestDefineAndStartNoSeedByDefault(t *testing.T) {
	fake := &FakeRunner{ExistPaths: map[string]bool{
		"/var/lib/libvirt/images/xec2/ws-01.qcow2": true,
	}}
	d := NewXEC2Driver(fake)
	spec := baseXVDISpec()
	spec.UserData = "#cloud-config\n" // legacy path: metadata only, no seed
	if err := d.DefineAndStart(spec); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(fake.Files["/var/lib/libvirt/xec2/ws-01.xml"], "device='cdrom'") {
		t.Fatalf("no seed cdrom expected without CloudInitSeed:\n%s", fake.Files["/var/lib/libvirt/xec2/ws-01.xml"])
	}
}
