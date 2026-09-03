package api

import (
	"strings"
	"testing"
)

func TestGenerateSSHKeyPair(t *testing.T) {
	t.Run("ed25519 pem", func(t *testing.T) {
		gen, err := generateSSHKeyPair("ed25519", "test-key", "pem")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(gen.PublicKey, "ssh-ed25519 ") {
			t.Fatalf("pub: %q", gen.PublicKey)
		}
		if !strings.Contains(string(gen.PrivateKey), "OPENSSH PRIVATE KEY") {
			t.Fatalf("pem header missing")
		}
	})

	t.Run("rsa pem", func(t *testing.T) {
		gen, err := generateSSHKeyPair("rsa", "rsa-key", "pem")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(gen.PublicKey, "ssh-rsa ") {
			t.Fatalf("pub: %q", gen.PublicKey)
		}
	})

	t.Run("rsa ppk", func(t *testing.T) {
		gen, err := generateSSHKeyPair("rsa", "rsa-key", "ppk")
		if err != nil {
			t.Fatal(err)
		}
		body := string(gen.PrivateKey)
		if !strings.HasPrefix(body, "PuTTY-User-Key-File-3:") {
			t.Fatalf("ppk header missing: %q", body[:60])
		}
	})

	t.Run("ed25519 ppk rejected", func(t *testing.T) {
		if _, err := generateSSHKeyPair("ed25519", "x", "ppk"); err == nil {
			t.Fatal("expected error")
		}
	})
}
