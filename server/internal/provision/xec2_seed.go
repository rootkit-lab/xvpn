package provision

import (
	"fmt"
	"path/filepath"
	"strings"
)

// buildCloudInitSeed renders NoCloud meta-data/user-data for the instance and
// builds the cidata ISO attached as a read-only cdrom (issue #174). Only called
// for instance-scoped disks; the caller gates on IsInstanceDiskPath.
func (d *XEC2Driver) buildCloudInitSeed(spec XEC2Spec) (string, error) {
	meta, user, err := RenderNoCloudSeedFiles(CloudInitConfig{
		InstanceID: spec.InstanceName,
		Hostname:   spec.InstanceName,
		UserData:   spec.UserData,
	})
	if err != nil {
		return "", err
	}
	return d.BuildNoCloudSeedISO(spec.InstanceName, meta, user)
}

// BuildNoCloudSeedISO writes meta-data/user-data next to the instance disk and
// packs them into a `cidata`-labelled ISO via genisoimage, returning the ISO
// path. cloud-init in the guest mounts the cidata volume on first boot. The ISO
// is instance-scoped so a guest never boots an attacker-controlled seed path.
func (d *XEC2Driver) BuildNoCloudSeedISO(instanceName, metaData, userData string) (string, error) {
	if err := requireXEC2Name(instanceName); err != nil {
		return "", err
	}
	dir := defaultXEC2InstanceDiskDir
	if err := d.Runner.MkdirAll(dir, 0o750); err != nil {
		return "", fmt.Errorf("xec2 seed dir: %w", err)
	}
	metaPath := filepath.Join(dir, instanceName+"-meta-data")
	userPath := filepath.Join(dir, instanceName+"-user-data")
	if err := d.Runner.WriteFile(metaPath, metaData, 0o640); err != nil {
		return "", fmt.Errorf("xec2 write meta-data: %w", err)
	}
	if err := d.Runner.WriteFile(userPath, userData, 0o640); err != nil {
		return "", fmt.Errorf("xec2 write user-data: %w", err)
	}
	isoPath := filepath.Join(dir, instanceName+"-seed.iso")
	// cidata volume label is required by the NoCloud datasource. genisoimage is
	// available on the host; cloud-image-utils' cloud-localds wraps the same.
	out, err := d.Runner.HostCmd("genisoimage",
		"-output", isoPath, "-volid", "cidata", "-joliet", "-rock", userPath, metaPath)
	if err != nil {
		return "", fmt.Errorf("genisoimage cidata: %w (%s)", err, strings.TrimSpace(out))
	}
	return isoPath, nil
}
