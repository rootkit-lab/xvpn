package provision

import (
	"strings"
	"testing"
	"time"
)

func linuxSpec() XEC2Spec {
	return XEC2Spec{
		Action:       XEC2ActionCreate,
		InstanceName: "lab-ubuntu",
		VCPU:         2,
		MemoryMB:     2048,
		DiskPath:     "/var/lib/libvirt/images/lab-ubuntu.qcow2",
		OSType:       XEC2ImageUbuntu2404,
		MacAddress:   "52:54:00:12:34:56",
		VNCEnabled:   true,
		VNCPassword:  "secret01",
		Network:      XEC2NetworkDefault,
	}
}

func windowsSpec() XEC2Spec {
	return XEC2Spec{
		Action:       XEC2ActionCreate,
		InstanceName: "lab-win2022",
		VCPU:         4,
		MemoryMB:     8192,
		DiskPath:     "/var/lib/libvirt/images/lab-win2022.qcow2",
		OSType:       XEC2ImageWin2022,
		MacAddress:   "52:54:00:aa:bb:cc",
		VNCEnabled:   true,
		Network:      XEC2NetworkDefault,
	}
}

func TestXEC2RenderDomainXMLLinux(t *testing.T) {
	xml, err := RenderDomainXML(linuxSpec())
	if err != nil {
		t.Fatal(err)
	}
	mustContain := []string{
		"<domain type='kvm'>",
		"<name>lab-ubuntu</name>",
		"<vcpu placement='static'>2</vcpu>",
		"<memory unit='MiB'>2048</memory>",
		"<type arch='x86_64' machine='q35'>hvm</type>",
		"<boot dev='hd'/>",
		"<features>",
		"<acpi/>",
		"<apic/>",
		"<cpu mode='host-passthrough' check='none'/>",
		"<clock offset='utc'/>",
		"<disk type='file' device='disk'>",
		"<driver name='qemu' type='qcow2'/>",
		"<source file='/var/lib/libvirt/images/lab-ubuntu.qcow2'/>",
		"<target dev='vda' bus='virtio'/>",
		"<interface type='network'>",
		"<source network='xec2'/>",
		"<model type='virtio'/>",
		"<mac address='52:54:00:12:34:56'/>",
		"<serial type='pty'>",
		"<console type='pty'>",
		"listen='127.0.0.1'",
		"<listen type='address' address='127.0.0.1'/>",
		"passwd='secret01'",
		"<model type='virtio' heads='1' primary='yes'/>",
		"<memballoon model='virtio'/>",
	}
	for _, s := range mustContain {
		if !strings.Contains(xml, s) {
			t.Fatalf("linux XML missing %q\n%s", s, xml)
		}
	}
	for _, bad := range []string{"0.0.0.0", "listen='::'", "<hyperv>"} {
		if strings.Contains(xml, bad) {
			t.Fatalf("linux XML must not contain %q", bad)
		}
	}
}

func TestXEC2RenderDomainXMLWindows(t *testing.T) {
	xml, err := RenderDomainXML(windowsSpec())
	if err != nil {
		t.Fatal(err)
	}
	mustContain := []string{
		"<domain type='kvm'>",
		"<name>lab-win2022</name>",
		"<vcpu placement='static'>4</vcpu>",
		"<memory unit='MiB'>8192</memory>",
		"<type arch='x86_64' machine='q35'>hvm</type>",
		"<hyperv>",
		"<clock offset='localtime'>",
		"<target dev='vda' bus='virtio'/>",
		"<model type='virtio'/>",
		"listen='127.0.0.1'",
		"<listen type='address' address='127.0.0.1'/>",
	}
	for _, s := range mustContain {
		if !strings.Contains(xml, s) {
			t.Fatalf("windows XML missing %q\n%s", s, xml)
		}
	}
	if strings.Contains(xml, "0.0.0.0") {
		t.Fatal("VNC must not listen on 0.0.0.0")
	}
}

func TestXEC2RenderDomainXMLNetworkModes(t *testing.T) {
	spec := linuxSpec()
	spec.VNCEnabled = false
	spec.Network = XEC2NetworkUser
	xml, err := RenderDomainXML(spec)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(xml, "<interface type='user'>") {
		t.Fatalf("user net: %s", xml)
	}
	if strings.Contains(xml, "<graphics") {
		t.Fatal("VNC disabled should omit graphics")
	}

	spec.Network = XEC2NetworkBridge
	spec.Bridge = "virbr0"
	xml, err = RenderDomainXML(spec)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(xml, "<interface type='bridge'>") || !strings.Contains(xml, "<source bridge='virbr0'/>") {
		t.Fatalf("bridge: %s", xml)
	}
}

func TestXEC2RenderDomainXMLValidation(t *testing.T) {
	bad := linuxSpec()
	bad.InstanceName = "Bad;rm -rf"
	if _, err := RenderDomainXML(bad); err == nil {
		t.Fatal("expected inject-like name rejected")
	}
	bad = linuxSpec()
	bad.DiskPath = "/tmp/../etc/passwd.qcow2"
	if _, err := RenderDomainXML(bad); err == nil {
		t.Fatal("expected path traversal rejected")
	}
	bad = linuxSpec()
	bad.DiskPath = "relative.qcow2"
	if _, err := RenderDomainXML(bad); err == nil {
		t.Fatal("expected relative disk rejected")
	}
	bad = linuxSpec()
	bad.VCPU = 0
	if _, err := RenderDomainXML(bad); err == nil {
		t.Fatal("expected vcpu rejected")
	}
	bad = linuxSpec()
	bad.OSType = "ami-solaris"
	if _, err := RenderDomainXML(bad); err == nil {
		t.Fatal("expected unknown os rejected")
	}
	bad = linuxSpec()
	bad.MacAddress = "gg:hh:ii:jj:kk:ll"
	if _, err := RenderDomainXML(bad); err == nil {
		t.Fatal("expected bad mac rejected")
	}
}

func TestXEC2DriverDefineAndStart(t *testing.T) {
	r := &FakeRunner{}
	d := NewXEC2Driver(r)
	d.XMLDir = t.TempDir()
	spec := linuxSpec()
	if err := d.DefineAndStart(spec); err != nil {
		t.Fatal(err)
	}
	xmlPath := d.XMLDir + "/lab-ubuntu.xml"
	body, ok := r.Files[xmlPath]
	if !ok {
		t.Fatalf("xml not written: files=%v", r.Files)
	}
	if !strings.Contains(body, "listen='127.0.0.1'") {
		t.Fatalf("xml missing loopback VNC: %s", body)
	}
	if len(r.Calls) < 3 {
		t.Fatalf("virsh calls: %v", r.Calls)
	}
	if r.Calls[0][0] != "virsh" || r.Calls[0][1] != "version" {
		t.Fatalf("want version: %v", r.Calls[0])
	}
	if r.Calls[1][1] != "define" {
		t.Fatalf("want define: %v", r.Calls[1])
	}
	if r.Calls[2][1] != "start" || r.Calls[2][2] != "lab-ubuntu" {
		t.Fatalf("want start: %v", r.Calls[2])
	}
}

func TestXEC2DriverLifecycle(t *testing.T) {
	r := &FakeRunner{DomainStates: map[string]string{"lab-ubuntu": "running"}}
	d := NewXEC2Driver(r)

	if err := d.Start("lab-ubuntu"); err != nil {
		t.Fatal(err)
	}
	if err := d.Stop("lab-ubuntu"); err != nil {
		t.Fatal(err)
	}
	if err := d.Reboot("lab-ubuntu"); err != nil {
		t.Fatal(err)
	}
	if err := d.Destroy("lab-ubuntu"); err != nil {
		t.Fatal(err)
	}

	ops := []string{}
	for _, c := range r.Calls {
		if len(c) >= 2 && c[0] == "virsh" {
			ops = append(ops, c[1])
		}
	}
	wantSeq := []string{"start", "domstate", "shutdown", "reboot", "destroy", "undefine"}
	if len(ops) < len(wantSeq) {
		t.Fatalf("ops=%v want at least %v", ops, wantSeq)
	}
	// start, then stop path (domstate+shutdown), reboot, destroy+undefine
	if ops[0] != "start" || ops[len(ops)-2] != "destroy" || ops[len(ops)-1] != "undefine" {
		t.Fatalf("ops=%v", ops)
	}
	foundShutdown := false
	for _, op := range ops {
		if op == "shutdown" {
			foundShutdown = true
		}
	}
	if !foundShutdown {
		t.Fatalf("expected shutdown in %v", ops)
	}
}

func TestEnsureStoppedAlreadyShutOff(t *testing.T) {
	r := &FakeRunner{DomainStates: map[string]string{"lab-win": "shut off"}}
	d := NewXEC2Driver(r)
	if err := d.EnsureStoppedWait("lab-win", time.Second); err != nil {
		t.Fatal(err)
	}
	for _, c := range r.Calls {
		if len(c) >= 2 && (c[1] == "shutdown" || c[1] == "destroy") {
			t.Fatalf("already off must not shutdown/destroy: %v", r.Calls)
		}
	}
}

func TestEnsureStoppedFromRunning(t *testing.T) {
	r := &FakeRunner{DomainStates: map[string]string{"lab-win": "running"}}
	d := NewXEC2Driver(r)
	if err := d.EnsureStoppedWait("lab-win", time.Second); err != nil {
		t.Fatal(err)
	}
	if got := r.DomainStates["lab-win"]; got != "shut off" {
		t.Fatalf("state=%q", got)
	}
}

func TestStopIdempotentWhenShutOff(t *testing.T) {
	r := &FakeRunner{
		DomainStates: map[string]string{"lab-win": "shut off"},
		FailVirsh:    map[string]error{"shutdown": errXEC2Test("error: Domain is not running")},
	}
	d := NewXEC2Driver(r)
	if err := d.Stop("lab-win"); err != nil {
		t.Fatalf("Stop must be idempotent when shut off: %v", err)
	}
	for _, c := range r.Calls {
		if len(c) >= 2 && c[1] == "shutdown" {
			t.Fatalf("must not call shutdown when already off: %v", r.Calls)
		}
	}
}

func TestStopTreatsNotRunningAsOK(t *testing.T) {
	// shutdown returns "not running" but flips state — post-check sees shut off.
	r := &notRunningRaceRunner{FakeRunner: FakeRunner{
		DomainStates: map[string]string{"lab-win": "running"},
	}}
	d := NewXEC2Driver(r)
	if err := d.Stop("lab-win"); err != nil {
		t.Fatalf("race shut-off must succeed: %v", err)
	}
}

// notRunningRaceRunner: shutdown fails with "not running" but flips state to shut off
// so the post-check succeeds (DB/libvirt race).
type notRunningRaceRunner struct {
	FakeRunner
}

func (f *notRunningRaceRunner) Virsh(args ...string) error {
	f.Calls = append(f.Calls, append([]string{"virsh"}, args...))
	if len(args) >= 2 && args[0] == "shutdown" {
		if f.DomainStates == nil {
			f.DomainStates = map[string]string{}
		}
		f.DomainStates[args[1]] = "shut off"
		return errXEC2Test("error: Domain is not running")
	}
	if len(args) >= 2 && args[0] == "destroy" {
		if f.DomainStates == nil {
			f.DomainStates = map[string]string{}
		}
		f.DomainStates[args[1]] = "shut off"
		return nil
	}
	if len(args) >= 2 && args[0] == "undefine" {
		delete(f.Defined, args[1])
		return nil
	}
	if len(args) > 0 && f.FailVirsh != nil {
		if err, ok := f.FailVirsh[args[0]]; ok {
			return err
		}
	}
	return nil
}

func TestXEC2DriverApplyActions(t *testing.T) {
	r := &FakeRunner{}
	d := NewXEC2Driver(r)
	d.XMLDir = t.TempDir()

	if err := d.ApplyXEC2(linuxSpec()); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{XEC2ActionStart, XEC2ActionStop, XEC2ActionReboot, XEC2ActionDestroy} {
		if err := d.ApplyXEC2(XEC2Spec{Action: action, InstanceName: "lab-ubuntu"}); err != nil {
			t.Fatalf("%s: %v", action, err)
		}
	}
	if err := d.ApplyXEC2(XEC2Spec{Action: "pause", InstanceName: "lab-ubuntu"}); err == nil {
		t.Fatal("expected unknown action error")
	}
}

func TestXEC2DriverRejectsInjection(t *testing.T) {
	r := &FakeRunner{}
	d := NewXEC2Driver(r)
	evil := "lab;curl evil"
	if err := d.Start(evil); err == nil {
		t.Fatal("start must reject")
	}
	if err := d.Stop(evil); err == nil {
		t.Fatal("stop must reject")
	}
	if err := d.Reboot(evil); err == nil {
		t.Fatal("reboot must reject")
	}
	if err := d.Destroy(evil); err == nil {
		t.Fatal("destroy must reject")
	}
	if len(r.Calls) != 0 {
		t.Fatalf("virsh must not run on bad names: %v", r.Calls)
	}
}

func TestXEC2DriverVirshError(t *testing.T) {
	r := &FakeRunner{FailVirsh: map[string]error{
		"start": errXEC2Test("boom"),
	}}
	d := NewXEC2Driver(r)
	if err := d.Start("lab-ubuntu"); err == nil {
		t.Fatal("expected start error")
	}
}

func TestXEC2ValidInstanceName(t *testing.T) {
	if !ValidXEC2InstanceName("lab-ubuntu") {
		t.Fatal("lab-ubuntu should be valid")
	}
	if ValidXEC2InstanceName("X") || ValidXEC2InstanceName("-bad") || ValidXEC2InstanceName("a") {
		t.Fatal("expected invalid names rejected")
	}
}

type errXEC2Test string

func (e errXEC2Test) Error() string { return string(e) }
