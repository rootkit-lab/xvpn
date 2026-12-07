package provision

import "testing"

func TestIsRouterOS(t *testing.T) {
	if !IsRouterOSImage("linux", XEC2ImageRouterOS) {
		t.Fatal("routeros ami")
	}
	if IsRouterOSImage("linux", XEC2ImageUbuntu2204) {
		t.Fatal("ubuntu not routeros")
	}
}

func TestSupportsSSHKeyInject(t *testing.T) {
	if SupportsSSHKeyInject("linux", XEC2ImageRouterOS) {
		t.Fatal("routeros no inject")
	}
	if !SupportsSSHKeyInject("linux", XEC2ImageAlpine) {
		t.Fatal("alpine inject ok")
	}
}
