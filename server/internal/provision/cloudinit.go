package provision

import (
	"fmt"
	"strings"
)

// CloudInitConfig drives NoCloud meta-data / user-data seed files for XEC2 guests.
type CloudInitConfig struct {
	InstanceID        string
	Hostname          string
	SSHAuthorizedKeys []string
	UserData          string
}

// GenerateMetaData returns cloud-init NoCloud meta-data YAML.
func GenerateMetaData(cfg CloudInitConfig) string {
	id := strings.TrimSpace(cfg.InstanceID)
	host := strings.TrimSpace(cfg.Hostname)
	var b strings.Builder
	b.WriteString("instance-id: ")
	b.WriteString(id)
	b.WriteByte('\n')
	b.WriteString("local-hostname: ")
	b.WriteString(host)
	b.WriteByte('\n')
	return b.String()
}

// isCustomUserData reports whether UserData is a ready-to-use cloud-init or shell script.
func isCustomUserData(s string) bool {
	s = strings.TrimSpace(s)
	return strings.HasPrefix(s, "#cloud-config") || strings.HasPrefix(s, "#!/bin/bash")
}

// GenerateUserData returns custom user-data when provided, otherwise a default #cloud-config.
func GenerateUserData(cfg CloudInitConfig) string {
	if isCustomUserData(cfg.UserData) {
		return strings.TrimSpace(cfg.UserData) + "\n"
	}
	host := strings.TrimSpace(cfg.Hostname)
	var b strings.Builder
	b.WriteString("#cloud-config\n")
	b.WriteString("hostname: ")
	b.WriteString(host)
	b.WriteByte('\n')
	b.WriteString("manage_etc_hosts: true\n")
	keys := normalizeSSHKeys(cfg.SSHAuthorizedKeys)
	if len(keys) > 0 {
		b.WriteString("ssh_authorized_keys:\n")
		for _, k := range keys {
			b.WriteString("  - ")
			b.WriteString(k)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func normalizeSSHKeys(keys []string) []string {
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		out = append(out, k)
	}
	return out
}

// RenderNoCloudSeedFiles builds meta-data and user-data for a NoCloud seed disk.
func RenderNoCloudSeedFiles(cfg CloudInitConfig) (metaData string, userData string, err error) {
	if strings.TrimSpace(cfg.InstanceID) == "" {
		return "", "", fmt.Errorf("cloud-init: instance-id is required")
	}
	if strings.TrimSpace(cfg.Hostname) == "" {
		return "", "", fmt.Errorf("cloud-init: hostname is required")
	}
	return GenerateMetaData(cfg), GenerateUserData(cfg), nil
}
