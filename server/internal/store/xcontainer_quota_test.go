package store

import "testing"

func TestXContainerQuotaConstants(t *testing.T) {
	t.Parallel()
	if MaxXContainersPerUser < 1 {
		t.Fatalf("fallback per-user %d", MaxXContainersPerUser)
	}
	if MaxXContainersTotal < MaxXContainersPerUser {
		t.Fatalf("total %d < fallback %d", MaxXContainersTotal, MaxXContainersPerUser)
	}
	httpSlots := XContainerPortMax - XContainerPortMin + 1
	if httpSlots < MaxXContainersTotal {
		t.Fatalf("HTTP ports %d < total %d", httpSlots, MaxXContainersTotal)
	}
	ttydSlots := XContainerTtydPortMax - XContainerTtydPortMin + 1
	if ttydSlots < MaxXContainersTotal {
		t.Fatalf("ttyd ports %d < total %d", ttydSlots, MaxXContainersTotal)
	}
}

func TestClientDockerNetwork(t *testing.T) {
	t.Parallel()
	if got := ClientDockerNetwork("acme"); got != "xvpn-cli-acme" {
		t.Fatalf("got %q", got)
	}
	if got := ClientDockerNetwork(""); got != "xvpn-cli-"+LegacyClientSlug {
		t.Fatalf("empty: %q", got)
	}
	if got := ClientDockerNetwork("Bad_Slug!"); got != "xvpn-cli-"+LegacyClientSlug {
		t.Fatalf("invalid: %q", got)
	}
}
