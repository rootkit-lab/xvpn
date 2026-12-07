//go:build windows

package helper

import "testing"

func TestWindowsServiceConstants(t *testing.T) {
	if WindowsServiceName != "xvpn-client-helper" {
		t.Fatalf("WindowsServiceName=%q", WindowsServiceName)
	}
	if WindowsServiceDisplayName == "" {
		t.Fatal("WindowsServiceDisplayName vazio")
	}
}
