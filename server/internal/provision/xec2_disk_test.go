package provision

import (
	"strings"
	"testing"
)

func TestInstanceDiskPathHelpers(t *testing.T) {
	p := InstanceDiskPath("test-alpine")
	if p != "/var/lib/libvirt/images/xec2/test-alpine.qcow2" {
		t.Fatalf("path: %s", p)
	}
	if !IsInstanceDiskPath(p) {
		t.Fatal("expected instance disk")
	}
	if IsCatalogDiskPath(p) {
		t.Fatal("instance must not be catalog")
	}
	cat := "/var/lib/libvirt/images/alpine.qcow2"
	if !IsCatalogDiskPath(cat) {
		t.Fatal("expected catalog")
	}
	if IsInstanceDiskPath(cat) {
		t.Fatal("catalog must not be instance")
	}
}

func TestLinuxSSHUser(t *testing.T) {
	if got := LinuxSSHUser("linux", "ami-alpine"); got != "alpine" {
		t.Fatalf("alpine: %s", got)
	}
	if got := LinuxSSHUser("linux", "ami-ubuntu-2404"); got != "ubuntu" {
		t.Fatalf("ubuntu: %s", got)
	}
	if got := LinuxSSHUser("linux", "ami-kali-xfce"); got != "kali" {
		t.Fatalf("kali: %s", got)
	}
	if got := LinuxSSHUser("linux", "ami-parrot-desktop"); got != "user" {
		t.Fatalf("parrot: %s", got)
	}
	if got := LinuxSSHUser("linux", "ami-pop-os-desktop"); got != "ubuntu" {
		t.Fatalf("pop: %s", got)
	}
}

func TestVNCLoopbackTCPAddr(t *testing.T) {
	a, e := VNCLoopbackTCPAddr("127.0.0.1:0")
	if e != nil || a != "127.0.0.1:5900" {
		t.Fatal(e, a)
	}
}

func TestCloneAndInjectSSH(t *testing.T) {
	r := &FakeRunner{}
	d := NewXEC2Driver(r)
	dest, err := d.CloneInstanceDisk("lab-key", "/var/lib/libvirt/images/alpine.qcow2")
	if err != nil {
		t.Fatal(err)
	}
	if dest != InstanceDiskPath("lab-key") {
		t.Fatalf("dest: %s", dest)
	}
	if !r.FileExists(dest) {
		t.Fatal("overlay should exist after clone")
	}
	pub := "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFakeKeyForUnitTestOnly root@test"
	if err := d.InjectSSHAuthorizedKey(dest, "alpine", pub); err != nil {
		t.Fatal(err)
	}
	if err := d.InjectSSHAuthorizedKey("/var/lib/libvirt/images/alpine.qcow2", "alpine", pub); err == nil {
		t.Fatal("must refuse catalog AMI inject")
	}
	found := false
	hostKeys := false
	for _, c := range r.Calls {
		if len(c) < 1 || c[0] != "virt-customize" {
			continue
		}
		found = true
		joined := strings.Join(c, " ")
		if strings.Contains(joined, "--run-command") && strings.Contains(joined, "ssh-keygen -A") {
			hostKeys = true
		}
	}
	if !found {
		t.Fatalf("expected virt-customize call: %v", r.Calls)
	}
	if !hostKeys {
		t.Fatalf("expected virt-customize --run-command ssh-keygen -A: %v", r.Calls)
	}
}
