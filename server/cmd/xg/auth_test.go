package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsPlatformAPIKey(t *testing.T) {
	if !isPlatformAPIKey("xvpn_abc") {
		t.Fatal("expected api key")
	}
	if !isPlatformAPIKey("  xvpn_abc\n") {
		t.Fatal("trim")
	}
	if isPlatformAPIKey("eyJhbGciOi") {
		t.Fatal("jwe must not match")
	}
	if isPlatformAPIKey("") {
		t.Fatal("empty")
	}
}

func TestInstallAuthTokenFileMode(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := installAuthToken("xvpn_testsecret"); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "xg", "token")
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode().Perm()&0o077 != 0 {
		t.Fatalf("token perms too open: %o", st.Mode().Perm())
	}
	data, _ := os.ReadFile(path)
	if string(data) != "xvpn_testsecret\n" {
		t.Fatalf("content %q", data)
	}
}

func TestAuthLoginTokenFlag(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := authLogin([]string{"--token", "xvpn_fromflag"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "xg", "token"))
	if err != nil || string(data) != "xvpn_fromflag\n" {
		t.Fatalf("%q %v", data, err)
	}
}

func TestAuthLoginTokenFileStdin(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	os.Stdin = r
	defer func() { os.Stdin = old }()
	go func() {
		_, _ = w.Write([]byte("xvpn_stdin\n"))
		_ = w.Close()
	}()
	if err := authLogin([]string{"--token-file", "-"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "xg", "token"))
	if string(data) != "xvpn_stdin\n" {
		t.Fatalf("%q", data)
	}
}
