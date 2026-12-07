package provision

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// xec2NameRe mirrors store.ValidXEC2Name — kept local so provision never
// shell-outs with unvalidated names (command-injection gate).
var xec2NameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}[a-z0-9]$`)

var (
	xec2DiskPathRe = regexp.MustCompile(`^/[A-Za-z0-9._/-]+\.qcow2$`)
	xec2SeedPathRe = regexp.MustCompile(`^/[A-Za-z0-9._/-]+\.iso$`)
	xec2MacRe      = regexp.MustCompile(`^[0-9a-fA-F]{2}(:[0-9a-fA-F]{2}){5}$`)
)

const (
	XEC2ActionCreate  = "create"
	XEC2ActionStart   = "start"
	XEC2ActionStop    = "stop"
	XEC2ActionReboot  = "reboot"
	XEC2ActionDestroy = "destroy"

	XEC2OSLinux   = "linux"
	XEC2OSWindows = "windows"

	XEC2ImageUbuntu2404        = "ami-ubuntu-2404"
	XEC2ImageUbuntu2204        = "ami-ubuntu-2204"
	XEC2ImageUbuntu2404Desktop = "ami-ubuntu-2404-desktop"
	XEC2ImageKaliRolling       = "ami-kali-rolling"
	XEC2ImageKaliXFCE          = "ami-kali-xfce"
	XEC2ImagePopOSDesktop      = "ami-pop-os-desktop"
	XEC2ImageParrotDesktop     = "ami-parrot-desktop"
	XEC2ImageXVDIUbuntu2404    = "ami-xvdi-ubuntu-2404"
	XEC2ImageWin2022           = "ami-win-2022"
	XEC2ImageRouterOS          = "ami-routeros"
	XEC2ImageDebian12          = "ami-debian-12"
	XEC2ImageAlpine            = "ami-alpine"
	XEC2ImageFedora            = "ami-fedora"

	XEC2NetworkDefault = "xec2"
	XEC2NetworkLegacy  = "default"
	XEC2NetworkUser    = "user"
	XEC2NetworkBridge  = "bridge"

	defaultXEC2XMLDir = "/var/lib/libvirt/xec2"
)

// XEC2Spec is the stdin/JSON contract for the libvirt provisioner (#120).
type XEC2Spec struct {
	Action        string `json:"action"` // create | start | stop | reboot | destroy
	InstanceName  string `json:"instance_name"`
	VCPU          int    `json:"vcpu,omitempty"`
	MemoryMB      int    `json:"memory_mb,omitempty"`
	DiskPath      string `json:"disk_path,omitempty"`
	ImageID       string `json:"image_id,omitempty"`
	OSType        string `json:"os_type,omitempty"` // linux | windows | ami-*
	MacAddress    string `json:"mac_address,omitempty"`
	KeyPairPublic string `json:"key_pair_public,omitempty"`
	UserData      string `json:"user_data,omitempty"`
	VNCEnabled    bool   `json:"vnc_enabled,omitempty"`
	VNCPassword   string `json:"vnc_password,omitempty"`
	// Network: default (libvirt NAT) | user (qemu user) | bridge.
	Network string `json:"network,omitempty"`
	// Bridge is required when Network == bridge (e.g. virbr0).
	Bridge string `json:"bridge,omitempty"`
	// CloudInitSeed opts into a NoCloud cidata seed (meta-data/user-data) built
	// and attached as a read-only cdrom before start (issue #174). When false the
	// legacy metadata-only behaviour is preserved for existing callers.
	CloudInitSeed bool `json:"cloud_init_seed,omitempty"`
	// SeedISOPath is the NoCloud cidata ISO attached as cdrom. Set internally by
	// DefineAndStart when CloudInitSeed is true; validated as an instance-scoped
	// .iso so guests never boot an attacker-controlled path.
	SeedISOPath string `json:"seed_iso_path,omitempty"`
}

// XEC2Runner isolates virsh/file ops so the driver is unit-testable without
// touching libvirt on the production host.
type XEC2Runner interface {
	Virsh(args ...string) error
	VirshOutput(args ...string) (string, error)
	HostCmd(name string, args ...string) (string, error)
	MkdirAll(path string, perm os.FileMode) error
	WriteFile(path, content string, perm os.FileMode) error
	Remove(path string) error
	FileExists(path string) bool
}

type osXEC2Runner struct{}

// NewXEC2Runner returns the production virsh runner (exec.Command, no shell).
func NewXEC2Runner() XEC2Runner { return osXEC2Runner{} }

func (osXEC2Runner) Virsh(args ...string) error {
	_, err := virshCombined(args...)
	return err
}

func (osXEC2Runner) VirshOutput(args ...string) (string, error) {
	return virshCombined(args...)
}

func (osXEC2Runner) HostCmd(name string, args ...string) (string, error) {
	bin, err := exec.LookPath(name)
	if err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	cmd := exec.Command(bin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

func (osXEC2Runner) MkdirAll(path string, perm os.FileMode) error {
	return os.MkdirAll(path, perm)
}

func (osXEC2Runner) WriteFile(path, content string, perm os.FileMode) error {
	return os.WriteFile(path, []byte(content), perm)
}

func (osXEC2Runner) Remove(path string) error {
	return os.Remove(path)
}

func (osXEC2Runner) FileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func virshCombined(args ...string) (string, error) {
	bin, err := exec.LookPath("virsh")
	if err != nil {
		return "", fmt.Errorf("virsh: %w", err)
	}
	cmd := exec.Command(bin, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("virsh %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// FakeRunner records virsh/file calls for unit tests (no host side effects).
type FakeRunner struct {
	Calls      [][]string
	Files      map[string]string
	Dirs       map[string]bool
	Defined    map[string]bool
	ExistPaths map[string]bool
	// FailVirsh maps the first virsh arg (e.g. "start") to an error.
	FailVirsh map[string]error
	Output    map[string]string
	// DomainStates maps domain name → virsh domstate (mutable on shutdown/destroy).
	DomainStates map[string]string
	// FailHost maps binary name to error for HostCmd.
	FailHost map[string]error
}

func (f *FakeRunner) Virsh(args ...string) error {
	f.Calls = append(f.Calls, append([]string{"virsh"}, args...))
	if len(args) > 0 && f.FailVirsh != nil {
		if err, ok := f.FailVirsh[args[0]]; ok {
			return err
		}
	}
	if len(args) >= 2 && args[0] == "define" {
		base := filepath.Base(args[1])
		name := strings.TrimSuffix(base, filepath.Ext(base))
		if f.Defined == nil {
			f.Defined = map[string]bool{}
		}
		f.Defined[name] = true
	}
	if len(args) >= 2 && (args[0] == "shutdown" || args[0] == "destroy") {
		if f.DomainStates != nil {
			f.DomainStates[args[1]] = "shut off"
		}
	}
	if len(args) >= 2 && args[0] == "undefine" {
		delete(f.Defined, args[1])
	}
	return nil
}

func (f *FakeRunner) VirshOutput(args ...string) (string, error) {
	f.Calls = append(f.Calls, append([]string{"virsh"}, args...))
	if len(args) > 0 && f.FailVirsh != nil {
		if err, ok := f.FailVirsh[args[0]]; ok {
			return "", err
		}
	}
	key := strings.Join(args, " ")
	if f.Output != nil {
		if s, ok := f.Output[key]; ok {
			return s, nil
		}
	}
	if len(args) >= 2 && args[0] == "domstate" {
		if f.DomainStates != nil {
			if s, ok := f.DomainStates[args[1]]; ok {
				return s + "\n", nil
			}
		}
		return "shut off\n", nil
	}
	if len(args) >= 2 && args[0] == "dominfo" {
		if f.Defined != nil && f.Defined[args[1]] {
			return "State: shut off\n", nil
		}
		return "", fmt.Errorf("failed to get domain '%s'", args[1])
	}
	return "", nil
}

func (f *FakeRunner) HostCmd(name string, args ...string) (string, error) {
	f.Calls = append(f.Calls, append([]string{name}, args...))
	if f.FailHost != nil {
		if err, ok := f.FailHost[name]; ok {
			return "", err
		}
	}
	// qemu-img create … dest → mark dest as existing for FileExists.
	if name == "qemu-img" && len(args) >= 1 && args[0] == "create" {
		dest := args[len(args)-1]
		if f.ExistPaths == nil {
			f.ExistPaths = map[string]bool{}
		}
		f.ExistPaths[dest] = true
	}
	// genisoimage -output <iso> … → mark seed ISO as present.
	if name == "genisoimage" {
		for i := 0; i+1 < len(args); i++ {
			if args[i] == "-output" {
				if f.ExistPaths == nil {
					f.ExistPaths = map[string]bool{}
				}
				f.ExistPaths[args[i+1]] = true
				break
			}
		}
	}
	return "", nil
}

func (f *FakeRunner) MkdirAll(path string, _ os.FileMode) error {
	if f.Dirs == nil {
		f.Dirs = map[string]bool{}
	}
	f.Dirs[path] = true
	return nil
}

func (f *FakeRunner) WriteFile(path, content string, _ os.FileMode) error {
	if f.Files == nil {
		f.Files = map[string]string{}
	}
	f.Files[path] = content
	return nil
}

func (f *FakeRunner) Remove(path string) error {
	delete(f.Files, path)
	return nil
}

func (f *FakeRunner) FileExists(path string) bool {
	if f.ExistPaths != nil {
		if v, ok := f.ExistPaths[path]; ok {
			return v
		}
	}
	if f.Files != nil {
		if _, ok := f.Files[path]; ok {
			return true
		}
	}
	// Per-instance overlays do not exist until qemu-img create.
	if IsInstanceDiskPath(path) {
		return false
	}
	return xec2DiskPathRe.MatchString(path)
}

// XEC2Driver drives libvirt guests via virsh (define/start/stop/reboot/destroy).
type XEC2Driver struct {
	Runner XEC2Runner
	XMLDir string
}

// NewXEC2Driver wires a production or test runner.
func NewXEC2Driver(r XEC2Runner) *XEC2Driver {
	if r == nil {
		r = NewXEC2Runner()
	}
	return &XEC2Driver{Runner: r, XMLDir: defaultXEC2XMLDir}
}

// ValidXEC2InstanceName reports whether name is safe for virsh argv.
func ValidXEC2InstanceName(name string) bool {
	return xec2NameRe.MatchString(name)
}

// NormalizeXEC2OS maps AMI ids / aliases to linux|windows.
func NormalizeXEC2OS(osType string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(osType))
	switch s {
	case "", XEC2OSLinux,
		XEC2ImageUbuntu2404, XEC2ImageUbuntu2204, XEC2ImageUbuntu2404Desktop,
		XEC2ImageKaliRolling, XEC2ImageKaliXFCE,
		XEC2ImagePopOSDesktop, XEC2ImageParrotDesktop, XEC2ImageXVDIUbuntu2404,
		XEC2ImageRouterOS, XEC2ImageDebian12, XEC2ImageAlpine, XEC2ImageFedora:
		return XEC2OSLinux, nil
	case XEC2OSWindows, XEC2ImageWin2022:
		return XEC2OSWindows, nil
	default:
		return "", fmt.Errorf("xec2: unsupported os_type %q", osType)
	}
}

func IsWindowsOSType(osType string) bool {
	k, err := NormalizeXEC2OS(osType)
	return err == nil && k == XEC2OSWindows
}

// RenderDomainXML builds a libvirt domain XML for a single-node KVM guest.
// Graphics (when enabled) listen strictly on 127.0.0.1 — never 0.0.0.0.
func RenderDomainXML(spec XEC2Spec) (string, error) {
	if err := validateXEC2CreateSpec(spec); err != nil {
		return "", err
	}
	osKind, err := NormalizeXEC2OS(spec.OSType)
	if err != nil {
		return "", err
	}

	var b strings.Builder
	b.WriteString("<domain type='kvm'>\n")
	fmt.Fprintf(&b, "  <name>%s</name>\n", xmlEscape(spec.InstanceName))
	fmt.Fprintf(&b, "  <memory unit='MiB'>%d</memory>\n", spec.MemoryMB)
	fmt.Fprintf(&b, "  <currentMemory unit='MiB'>%d</currentMemory>\n", spec.MemoryMB)
	fmt.Fprintf(&b, "  <vcpu placement='static'>%d</vcpu>\n", spec.VCPU)
	b.WriteString("  <os>\n")
	b.WriteString("    <type arch='x86_64' machine='q35'>hvm</type>\n")
	b.WriteString("    <boot dev='hd'/>\n")
	b.WriteString("  </os>\n")
	b.WriteString("  <features>\n")
	b.WriteString("    <acpi/>\n")
	b.WriteString("    <apic/>\n")
	if osKind == XEC2OSWindows {
		b.WriteString("    <hyperv>\n")
		b.WriteString("      <relaxed state='on'/>\n")
		b.WriteString("      <vapic state='on'/>\n")
		b.WriteString("      <spinlocks state='on' retries='8191'/>\n")
		b.WriteString("    </hyperv>\n")
	}
	b.WriteString("  </features>\n")
	b.WriteString("  <cpu mode='host-passthrough' check='none'/>\n")
	if osKind == XEC2OSWindows {
		b.WriteString("  <clock offset='localtime'>\n")
		b.WriteString("    <timer name='hypervclock' present='yes'/>\n")
		b.WriteString("  </clock>\n")
	} else {
		b.WriteString("  <clock offset='utc'/>\n")
	}
	b.WriteString("  <on_poweroff>destroy</on_poweroff>\n")
	b.WriteString("  <on_reboot>restart</on_reboot>\n")
	b.WriteString("  <on_crash>destroy</on_crash>\n")
	b.WriteString("  <devices>\n")
	b.WriteString("    <emulator>/usr/bin/qemu-system-x86_64</emulator>\n")
	b.WriteString("    <disk type='file' device='disk'>\n")
	b.WriteString("      <driver name='qemu' type='qcow2'/>\n")
	fmt.Fprintf(&b, "      <source file='%s'/>\n", xmlEscape(spec.DiskPath))
	b.WriteString("      <target dev='vda' bus='virtio'/>\n")
	b.WriteString("    </disk>\n")
	if spec.SeedISOPath != "" {
		// NoCloud cidata seed (cloud-init) — read-only cdrom, issue #174.
		b.WriteString("    <disk type='file' device='cdrom'>\n")
		b.WriteString("      <driver name='qemu' type='raw'/>\n")
		fmt.Fprintf(&b, "      <source file='%s'/>\n", xmlEscape(spec.SeedISOPath))
		b.WriteString("      <target dev='sda' bus='sata'/>\n")
		b.WriteString("      <readonly/>\n")
		b.WriteString("    </disk>\n")
	}
	writeInterfaceXML(&b, spec)
	b.WriteString("    <serial type='pty'>\n")
	b.WriteString("      <target type='isa-serial' port='0'/>\n")
	b.WriteString("    </serial>\n")
	b.WriteString("    <console type='pty'>\n")
	b.WriteString("      <target type='serial' port='0'/>\n")
	b.WriteString("    </console>\n")
	b.WriteString("    <input type='tablet' bus='usb'/>\n")
	b.WriteString("    <input type='keyboard' bus='ps2'/>\n")
	if spec.VNCEnabled {
		passwdAttr := ""
		if spec.VNCPassword != "" {
			passwdAttr = fmt.Sprintf(" passwd='%s'", xmlEscape(spec.VNCPassword))
		}
		// VNC (not Spice): loopback only. Tight/JPEG quality is negotiated by noVNC
		// (qualityLevel/compressionLevel) — libvirt has no portable JPEG attr on VNC.
		fmt.Fprintf(&b, "    <graphics type='vnc' port='-1' autoport='yes' listen='127.0.0.1'%s>\n", passwdAttr)
		b.WriteString("      <listen type='address' address='127.0.0.1'/>\n")
		b.WriteString("    </graphics>\n")
		b.WriteString("    <video>\n")
		b.WriteString("      <model type='virtio' heads='1' primary='yes'/>\n")
		b.WriteString("    </video>\n")
	}
	b.WriteString("    <memballoon model='virtio'/>\n")
	b.WriteString("  </devices>\n")
	if spec.KeyPairPublic != "" || spec.UserData != "" {
		// Metadata only — cloud-init injection is a later phase; keep XML valid.
		b.WriteString("  <metadata>\n")
		b.WriteString("    <xec2:userdata xmlns:xec2='https://ihuull.com/xec2'>\n")
		if spec.KeyPairPublic != "" {
			fmt.Fprintf(&b, "      <xec2:ssh-key>%s</xec2:ssh-key>\n", xmlEscape(spec.KeyPairPublic))
		}
		if spec.UserData != "" {
			fmt.Fprintf(&b, "      <xec2:user-data>%s</xec2:user-data>\n", xmlEscape(spec.UserData))
		}
		b.WriteString("    </xec2:userdata>\n")
		b.WriteString("  </metadata>\n")
	}
	b.WriteString("</domain>\n")
	return b.String(), nil
}

func writeInterfaceXML(b *strings.Builder, spec XEC2Spec) {
	net := strings.TrimSpace(spec.Network)
	if net == "" {
		net = XEC2NetworkDefault
	}
	switch net {
	case XEC2NetworkUser:
		b.WriteString("    <interface type='user'>\n")
		if spec.MacAddress != "" {
			fmt.Fprintf(b, "      <mac address='%s'/>\n", xmlEscape(strings.ToLower(spec.MacAddress)))
		}
		b.WriteString("      <model type='virtio'/>\n")
		b.WriteString("    </interface>\n")
	case XEC2NetworkBridge:
		bridge := strings.TrimSpace(spec.Bridge)
		if bridge == "" {
			bridge = "virbr0"
		}
		b.WriteString("    <interface type='bridge'>\n")
		fmt.Fprintf(b, "      <source bridge='%s'/>\n", xmlEscape(bridge))
		if spec.MacAddress != "" {
			fmt.Fprintf(b, "      <mac address='%s'/>\n", xmlEscape(strings.ToLower(spec.MacAddress)))
		}
		b.WriteString("      <model type='virtio'/>\n")
		b.WriteString("    </interface>\n")
	case XEC2NetworkLegacy:
		b.WriteString("    <interface type='network'>\n")
		b.WriteString("      <source network='default'/>\n")
		if spec.MacAddress != "" {
			fmt.Fprintf(b, "      <mac address='%s'/>\n", xmlEscape(strings.ToLower(spec.MacAddress)))
		}
		b.WriteString("      <model type='virtio'/>\n")
		b.WriteString("    </interface>\n")
	default: // xec2 routed overlay 10.66.96.0/24
		b.WriteString("    <interface type='network'>\n")
		b.WriteString("      <source network='xec2'/>\n")
		if spec.MacAddress != "" {
			fmt.Fprintf(b, "      <mac address='%s'/>\n", xmlEscape(strings.ToLower(spec.MacAddress)))
		}
		b.WriteString("      <model type='virtio'/>\n")
		b.WriteString("    </interface>\n")
	}
}

// PreflightCreate verifies virsh is usable and the guest disk image exists
// before define/start — surfaces clear errors instead of eternal pending.
func (d *XEC2Driver) PreflightCreate(spec XEC2Spec) error {
	if err := validateXEC2CreateSpec(spec); err != nil {
		return err
	}
	if err := d.Runner.Virsh("version"); err != nil {
		return fmt.Errorf("libvirt/virsh unavailable on host (install qemu-kvm + libvirt-daemon): %w", err)
	}
	if !d.Runner.FileExists(spec.DiskPath) {
		return fmt.Errorf("qcow2 image missing at %s (seed catalog images under /var/lib/libvirt/images/)", spec.DiskPath)
	}
	return nil
}

// DomainDefined reports whether a libvirt domain with the given name exists.
func (d *XEC2Driver) DomainDefined(name string) bool {
	if err := requireXEC2Name(name); err != nil {
		return false
	}
	_, err := d.Runner.VirshOutput("dominfo", name)
	return err == nil
}

// DefineAndStart writes domain XML, virsh define, then virsh start.
// When KeyPairPublic is set and DiskPath is an instance disk, injects the
// pubkey offline via virt-customize before start.
func (d *XEC2Driver) DefineAndStart(spec XEC2Spec) error {
	if err := d.PreflightCreate(spec); err != nil {
		return err
	}
	if spec.KeyPairPublic != "" && IsInstanceDiskPath(spec.DiskPath) &&
		SupportsSSHKeyInject(spec.OSType, spec.ImageID) {
		user := LinuxSSHUser(spec.OSType, spec.ImageID)
		if err := d.InjectSSHAuthorizedKey(spec.DiskPath, user, spec.KeyPairPublic); err != nil {
			return err
		}
	}
	if spec.CloudInitSeed && IsInstanceDiskPath(spec.DiskPath) {
		isoPath, err := d.buildCloudInitSeed(spec)
		if err != nil {
			return err
		}
		spec.SeedISOPath = isoPath
	}
	xmlBody, err := RenderDomainXML(spec)
	if err != nil {
		return err
	}
	dir := d.XMLDir
	if dir == "" {
		dir = defaultXEC2XMLDir
	}
	if err := d.Runner.MkdirAll(dir, 0o750); err != nil {
		return fmt.Errorf("xec2 xml dir: %w", err)
	}
	xmlPath := filepath.Join(dir, spec.InstanceName+".xml")
	if err := d.Runner.WriteFile(xmlPath, xmlBody, 0o640); err != nil {
		return fmt.Errorf("xec2 write xml: %w", err)
	}
	if err := d.Runner.Virsh("define", xmlPath); err != nil {
		return err
	}
	if err := d.Runner.Virsh("start", spec.InstanceName); err != nil {
		return err
	}
	return nil
}

// Start boots a previously defined domain.
func (d *XEC2Driver) Start(name string) error {
	if err := requireXEC2Name(name); err != nil {
		return err
	}
	return d.Runner.Virsh("start", name)
}

// DomainState returns trimmed virsh domstate (e.g. "running", "shut off").
func (d *XEC2Driver) DomainState(name string) (string, error) {
	if err := requireXEC2Name(name); err != nil {
		return "", err
	}
	out, err := d.Runner.VirshOutput("domstate", name)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

func isLibvirtShutOff(state string) bool {
	s := strings.ToLower(strings.TrimSpace(state))
	return s == "shut off" || s == "shutoff"
}

func isDomainNotRunningErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "domain is not running") ||
		strings.Contains(msg, "not running")
}

// Stop issues ACPI shutdown. Idempotent when the domain is already shut off
// (avoids "domain is not running" when DB status lags libvirt).
func (d *XEC2Driver) Stop(name string) error {
	if err := requireXEC2Name(name); err != nil {
		return err
	}
	if state, err := d.DomainState(name); err == nil && isLibvirtShutOff(state) {
		return nil
	}
	err := d.Runner.Virsh("shutdown", name)
	if err == nil || isDomainNotRunningErr(err) {
		return nil
	}
	if state, e2 := d.DomainState(name); e2 == nil && isLibvirtShutOff(state) {
		return nil
	}
	return err
}

// EnsureStopped brings the domain offline for offline disk ops (virt-customize).
// Already shut off → OK. Otherwise ACPI shutdown, wait, then destroy fallback.
func (d *XEC2Driver) EnsureStopped(name string) error {
	return d.EnsureStoppedWait(name, 45*time.Second)
}

// EnsureStoppedWait is EnsureStopped with a custom wait budget (tests use short timeouts).
func (d *XEC2Driver) EnsureStoppedWait(name string, timeout time.Duration) error {
	if err := requireXEC2Name(name); err != nil {
		return err
	}
	if timeout <= 0 {
		timeout = 45 * time.Second
	}
	state, err := d.DomainState(name)
	if err != nil {
		return err
	}
	if isLibvirtShutOff(state) {
		return nil
	}
	if err := d.Runner.Virsh("shutdown", name); err != nil && !isDomainNotRunningErr(err) {
		// Still try wait/destroy — guest may race to shut off.
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		state, err = d.DomainState(name)
		if err == nil && isLibvirtShutOff(state) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = d.Runner.Virsh("destroy", name)
	state, err = d.DomainState(name)
	if err == nil && isLibvirtShutOff(state) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("xec2: ensure stopped %s: %w", name, err)
	}
	return fmt.Errorf("xec2: domain %s still %q after ensure stopped", name, state)
}

// Reboot issues ACPI reboot.
func (d *XEC2Driver) Reboot(name string) error {
	if err := requireXEC2Name(name); err != nil {
		return err
	}
	return d.Runner.Virsh("reboot", name)
}

// Destroy force-stops and undefines the domain (disk file left in place).
func (d *XEC2Driver) Destroy(name string) error {
	if err := requireXEC2Name(name); err != nil {
		return err
	}
	// destroy may fail if already shut off — still attempt undefine.
	_ = d.Runner.Virsh("destroy", name)
	if err := d.Runner.Virsh("undefine", name); err != nil {
		return err
	}
	return nil
}

// ApplyXEC2 dispatches on spec.Action (create → DefineAndStart).
func (d *XEC2Driver) ApplyXEC2(spec XEC2Spec) error {
	action := strings.ToLower(strings.TrimSpace(spec.Action))
	switch action {
	case XEC2ActionCreate:
		return d.DefineAndStart(spec)
	case XEC2ActionStart:
		return d.Start(spec.InstanceName)
	case XEC2ActionStop:
		return d.Stop(spec.InstanceName)
	case XEC2ActionReboot:
		return d.Reboot(spec.InstanceName)
	case XEC2ActionDestroy:
		return d.Destroy(spec.InstanceName)
	default:
		return fmt.Errorf("xec2: unknown action %q", spec.Action)
	}
}

func requireXEC2Name(name string) error {
	if !ValidXEC2InstanceName(name) {
		return fmt.Errorf("xec2: invalid instance name %q", name)
	}
	return nil
}

func validateXEC2CreateSpec(spec XEC2Spec) error {
	if err := requireXEC2Name(spec.InstanceName); err != nil {
		return err
	}
	if spec.VCPU < 1 || spec.VCPU > 8 {
		return fmt.Errorf("xec2: vcpu out of range (1..8)")
	}
	if spec.MemoryMB < 512 || spec.MemoryMB > 32768 {
		return fmt.Errorf("xec2: memory_mb out of range (512..32768)")
	}
	if !xec2DiskPathRe.MatchString(spec.DiskPath) || strings.Contains(spec.DiskPath, "..") {
		return fmt.Errorf("xec2: invalid disk_path")
	}
	if spec.SeedISOPath != "" {
		if !xec2SeedPathRe.MatchString(spec.SeedISOPath) || strings.Contains(spec.SeedISOPath, "..") {
			return fmt.Errorf("xec2: invalid seed_iso_path")
		}
	}
	if _, err := NormalizeXEC2OS(spec.OSType); err != nil {
		return err
	}
	if spec.MacAddress != "" && !xec2MacRe.MatchString(spec.MacAddress) {
		return fmt.Errorf("xec2: invalid mac_address")
	}
	net := strings.TrimSpace(spec.Network)
	if net != "" && net != XEC2NetworkDefault && net != XEC2NetworkLegacy && net != XEC2NetworkUser && net != XEC2NetworkBridge {
		return fmt.Errorf("xec2: invalid network %q", net)
	}
	if net == XEC2NetworkBridge {
		br := strings.TrimSpace(spec.Bridge)
		if br != "" && !isSafeIdent(br) {
			return fmt.Errorf("xec2: invalid bridge name")
		}
	}
	if spec.VNCEnabled && spec.VNCPassword != "" {
		if len(spec.VNCPassword) > 8 || !isPrintableASCII(spec.VNCPassword) {
			return fmt.Errorf("xec2: invalid vnc_password (max 8 printable ASCII)")
		}
	}
	return nil
}

func isSafeIdent(s string) bool {
	if len(s) == 0 || len(s) > 32 {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' {
			return false
		}
	}
	return true
}

func isPrintableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

func xmlEscape(s string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		"'", "&apos;",
		`"`, "&quot;",
	)
	return replacer.Replace(s)
}
