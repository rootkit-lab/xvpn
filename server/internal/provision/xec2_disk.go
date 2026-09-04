package provision

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	// defaultXEC2InstanceDiskDir holds per-instance qcow2 overlays (never mutate catalog AMIs).
	defaultXEC2InstanceDiskDir = "/var/lib/libvirt/images/xec2"
	defaultXEC2CatalogDiskDir  = "/var/lib/libvirt/images"
)

// InstanceDiskPath is the dedicated qcow2 for a named guest.
func InstanceDiskPath(instanceName string) string {
	return filepath.Join(defaultXEC2InstanceDiskDir, instanceName+".qcow2")
}

// IsInstanceDiskPath reports whether path is under the per-instance disk dir.
func IsInstanceDiskPath(path string) bool {
	clean := filepath.Clean(strings.TrimSpace(path))
	prefix := filepath.Clean(defaultXEC2InstanceDiskDir) + string(filepath.Separator)
	return strings.HasPrefix(clean, prefix) && strings.HasSuffix(clean, ".qcow2")
}

// IsCatalogDiskPath reports whether path looks like a shared AMI under the images root
// (not under the per-instance xec2/ subtree).
func IsCatalogDiskPath(path string) bool {
	clean := filepath.Clean(strings.TrimSpace(path))
	if IsInstanceDiskPath(clean) {
		return false
	}
	prefix := filepath.Clean(defaultXEC2CatalogDiskDir) + string(filepath.Separator)
	return strings.HasPrefix(clean, prefix) && strings.HasSuffix(clean, ".qcow2")
}

// CloneInstanceDisk creates a qcow2 overlay (or copy) at InstanceDiskPath from catalogAMI.
func (d *XEC2Driver) CloneInstanceDisk(instanceName, catalogAMI string) (string, error) {
	if err := requireXEC2Name(instanceName); err != nil {
		return "", err
	}
	if !xec2DiskPathRe.MatchString(catalogAMI) || strings.Contains(catalogAMI, "..") {
		return "", fmt.Errorf("xec2: invalid catalog disk_path")
	}
	dest := InstanceDiskPath(instanceName)
	if d.Runner.FileExists(dest) {
		return dest, nil
	}
	dir := filepath.Dir(dest)
	if err := d.Runner.MkdirAll(dir, 0o750); err != nil {
		return "", fmt.Errorf("xec2 instance disk dir: %w", err)
	}
	if !d.Runner.FileExists(catalogAMI) {
		return "", fmt.Errorf("xec2: catalog qcow2 missing at %s", catalogAMI)
	}
	// COW overlay keeps catalog AMI immutable.
	out, err := d.Runner.HostCmd("qemu-img", "create", "-f", "qcow2", "-b", catalogAMI, "-F", "qcow2", dest)
	if err != nil {
		return "", fmt.Errorf("qemu-img create overlay: %w (%s)", err, strings.TrimSpace(out))
	}
	return dest, nil
}

// InjectSSHAuthorizedKey writes pubkey into the guest disk via virt-customize
// and ensures SSH host keys exist (`ssh-keygen -A`). Cloud images (Ubuntu AMI)
// often ship without host keys; without them sshd never listens and clients
// see Connection refused after inject. Disk must be offline (domain shut off).
// Refuses catalog AMI paths.
func (d *XEC2Driver) InjectSSHAuthorizedKey(diskPath, linuxUser, publicKey string) error {
	diskPath = strings.TrimSpace(diskPath)
	linuxUser = strings.TrimSpace(linuxUser)
	publicKey = strings.TrimSpace(publicKey)
	if !IsInstanceDiskPath(diskPath) {
		return fmt.Errorf("xec2: refuse inject on non-instance disk %q (clone first)", diskPath)
	}
	if linuxUser == "" || !isSafeIdent(linuxUser) {
		return fmt.Errorf("xec2: invalid linux user for ssh inject")
	}
	if publicKey == "" || strings.ContainsAny(publicKey, "\n\r") {
		return fmt.Errorf("xec2: invalid public key")
	}
	if !strings.HasPrefix(publicKey, "ssh-") && !strings.HasPrefix(publicKey, "ecdsa-") {
		return fmt.Errorf("xec2: public key must be OpenSSH format")
	}
	spec := fmt.Sprintf("%s:string:%s", linuxUser, publicKey)
	// ssh-keygen -A is idempotent: only creates missing host keys.
	args := []string{"-a", diskPath, "--ssh-inject", spec, "--run-command", "ssh-keygen -A"}
	if PrivilegedXEC2SSHInject != nil {
		return PrivilegedXEC2SSHInject(XEC2SSHInjectPayload{
			DiskPath: diskPath, LinuxUser: linuxUser, PublicKey: publicKey,
		})
	}
	out, err := d.Runner.HostCmd("virt-customize", args...)
	if err != nil {
		return fmt.Errorf("virt-customize ssh-inject: %w (%s)", err, strings.TrimSpace(out))
	}
	return nil
}

func VNCLoopbackTCPAddr(display string) (string, error) {
	display = strings.TrimSpace(display)
	if display == "" {
		return "", fmt.Errorf("xec2: empty vnc display")
	}
	host, disp := "127.0.0.1", display
	if i := strings.LastIndex(display, ":"); i >= 0 {
		host, disp = display[:i], display[i+1:]
	}
	if strings.TrimSpace(host) != "127.0.0.1" && strings.TrimSpace(host) != "::1" {
		return "", fmt.Errorf("xec2: refuse VNC outside loopback")
	}
	n, err := strconv.Atoi(strings.TrimSpace(disp))
	if err != nil || n < 0 || n > 99 {
		return "", fmt.Errorf("xec2: invalid vnc display %q", display)
	}
	return fmt.Sprintf("127.0.0.1:%d", 5900+n), nil
}
func (d *XEC2Driver) DomainHasVNCLoopback(instanceName string) bool {
	out, err := d.Runner.VirshOutput("dumpxml", instanceName)
	return err == nil && strings.Contains(out, "type='vnc'") && strings.Contains(out, "127.0.0.1")
}
func (d *XEC2Driver) RedefineDomain(spec XEC2Spec) error {
	xmlBody, err := RenderDomainXML(spec)
	if err != nil {
		return err
	}
	dir := d.XMLDir
	if dir == "" {
		dir = defaultXEC2XMLDir
	}
	if err := d.Runner.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	xmlPath := filepath.Join(dir, spec.InstanceName+".xml")
	if err := d.Runner.WriteFile(xmlPath, xmlBody, 0o640); err != nil {
		return err
	}
	return d.Runner.Virsh("define", xmlPath)
}
func (d *XEC2Driver) EnsureVNCLoopback(spec XEC2Spec) (bool, error) {
	if d.DomainHasVNCLoopback(spec.InstanceName) {
		return false, nil
	}
	spec.VNCEnabled = true
	state, err := d.Runner.VirshOutput("domstate", spec.InstanceName)
	if err != nil || strings.TrimSpace(state) != "shut off" {
		return false, fmt.Errorf("xec2: stop guest before adding VNC")
	}
	return true, d.RedefineDomain(spec)
}
func (d *XEC2Driver) ResetWindowsAdministratorPassword(diskPath, password string) error {
	if !IsInstanceDiskPath(strings.TrimSpace(diskPath)) {
		return fmt.Errorf("xec2: refuse password reset on non-instance disk")
	}
	password = strings.TrimSpace(password)
	if len(password) < 8 || strings.Contains(password, ":") {
		return fmt.Errorf("xec2: invalid windows password")
	}
	out, err := d.Runner.HostCmd("virt-customize", "-a", diskPath, "--password", "Administrator:password:"+password)
	if err != nil {
		return fmt.Errorf("virt-customize: %w (%s)", err, strings.TrimSpace(out))
	}
	return nil
}

// VNCDisplay returns virsh vncdisplay output (e.g. "127.0.0.1:0") or empty when none.
func (d *XEC2Driver) VNCDisplay(instanceName string) (string, error) {
	if err := requireXEC2Name(instanceName); err != nil {
		return "", err
	}
	out, err := d.Runner.VirshOutput("vncdisplay", instanceName)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(out), nil
}

// DomainDiskPath reads the first file disk source from virsh dumpxml (best-effort).
func (d *XEC2Driver) DomainDiskPath(instanceName string) (string, error) {
	if err := requireXEC2Name(instanceName); err != nil {
		return "", err
	}
	out, err := d.Runner.VirshOutput("domblklist", instanceName, "--details")
	if err != nil {
		return "", err
	}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		// Type Source … — look for file + .qcow2
		if fields[0] == "file" {
			src := fields[len(fields)-1]
			if strings.HasSuffix(src, ".qcow2") {
				return src, nil
			}
		}
	}
	return "", fmt.Errorf("xec2: no qcow2 disk listed for %s", instanceName)
}

// LinuxSSHUser picks a default cloud-image login for ssh-inject / Connect hints.
func LinuxSSHUser(osType, imageID string) string {
	hay := strings.ToLower(osType + " " + imageID)
	switch {
	case strings.Contains(hay, "alpine"):
		return "alpine"
	case strings.Contains(hay, "debian"):
		return "debian"
	case strings.Contains(hay, "centos"), strings.Contains(hay, "rocky"), strings.Contains(hay, "alma"):
		return "centos"
	case strings.Contains(hay, "fedora"):
		return "fedora"
	case strings.Contains(hay, "kali"):
		return "kali"
	case strings.Contains(hay, "parrot"):
		return "user"
	default:
		return "ubuntu"
	}
}
