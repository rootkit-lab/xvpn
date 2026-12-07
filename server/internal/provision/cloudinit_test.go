package provision

import (
	"strings"
	"testing"
)

func TestCloudInitGenerateMetaData(t *testing.T) {
	got := GenerateMetaData(CloudInitConfig{
		InstanceID: "i-abc123",
		Hostname:   "web-01",
	})
	want := "instance-id: i-abc123\nlocal-hostname: web-01\n"
	if got != want {
		t.Fatalf("meta-data:\n got %q\nwant %q", got, want)
	}
}

func TestCloudInitGenerateUserDataDefault(t *testing.T) {
	got := GenerateUserData(CloudInitConfig{
		Hostname: "web-01",
		SSHAuthorizedKeys: []string{
			"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILTYoGsWEHYK4VLPmEChWGOybBFUiOkQ4LIvw5gTf0II user@host",
			"  ",
			"ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQC legacy",
		},
	})
	if !strings.HasPrefix(got, "#cloud-config\n") {
		t.Fatalf("prefix: %q", got)
	}
	if !strings.Contains(got, "hostname: web-01\n") {
		t.Fatalf("hostname missing: %q", got)
	}
	if !strings.Contains(got, "manage_etc_hosts: true\n") {
		t.Fatalf("manage_etc_hosts missing: %q", got)
	}
	if !strings.Contains(got, "ssh_authorized_keys:\n") {
		t.Fatalf("keys header missing: %q", got)
	}
	if !strings.Contains(got, "  - ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILTYoGsWEHYK4VLPmEChWGOybBFUiOkQ4LIvw5gTf0II user@host\n") {
		t.Fatalf("ed25519 key formatting: %q", got)
	}
	if !strings.Contains(got, "  - ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQC legacy\n") {
		t.Fatalf("rsa key formatting: %q", got)
	}
	// Blank key entry must be skipped (no empty "- " line).
	if strings.Contains(got, "  - \n") {
		t.Fatalf("empty key line: %q", got)
	}
}

func TestCloudInitGenerateUserDataNoKeys(t *testing.T) {
	got := GenerateUserData(CloudInitConfig{Hostname: "solo"})
	if strings.Contains(got, "ssh_authorized_keys") {
		t.Fatalf("unexpected keys block: %q", got)
	}
	if !strings.Contains(got, "hostname: solo\n") {
		t.Fatalf("hostname: %q", got)
	}
}

func TestCloudInitGenerateUserDataCustomCloudConfig(t *testing.T) {
	custom := "#cloud-config\npackages:\n  - nginx\n"
	got := GenerateUserData(CloudInitConfig{
		Hostname:          "ignored",
		SSHAuthorizedKeys: []string{"ssh-ed25519 AAAA should-not-appear"},
		UserData:          custom,
	})
	if got != custom {
		t.Fatalf("custom cloud-config not preserved:\n got %q\nwant %q", got, custom)
	}
}

func TestCloudInitGenerateUserDataCustomBash(t *testing.T) {
	script := "#!/bin/bash\necho hello\n"
	got := GenerateUserData(CloudInitConfig{UserData: script})
	if got != script {
		t.Fatalf("custom bash not preserved:\n got %q\nwant %q", got, script)
	}
}

func TestCloudInitRenderNoCloudSeedFiles(t *testing.T) {
	meta, user, err := RenderNoCloudSeedFiles(CloudInitConfig{
		InstanceID:        "i-1",
		Hostname:          "node-a",
		SSHAuthorizedKeys: []string{"ssh-ed25519 AAAA key"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(meta, "instance-id: i-1\n") {
		t.Fatalf("meta: %q", meta)
	}
	if !strings.HasPrefix(user, "#cloud-config\n") {
		t.Fatalf("user: %q", user)
	}
}

func TestCloudInitRenderNoCloudSeedFilesValidation(t *testing.T) {
	if _, _, err := RenderNoCloudSeedFiles(CloudInitConfig{Hostname: "x"}); err == nil {
		t.Fatal("expected error for empty instance-id")
	}
	if _, _, err := RenderNoCloudSeedFiles(CloudInitConfig{InstanceID: "i-1"}); err == nil {
		t.Fatal("expected error for empty hostname")
	}
}
