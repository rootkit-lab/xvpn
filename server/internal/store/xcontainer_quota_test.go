package store

import "testing"

func TestMaxXContainersForRole(t *testing.T) {
	t.Parallel()
	cases := []struct {
		role Role
		want int
	}{
		{RoleSuperAdmin, MaxXContainersPerUserSuper},
		{RoleAdmin, MaxXContainersPerUser},
		{RoleViewer, MaxXContainersPerUser},
		{RoleMember, MaxXContainersPerUser},
	}
	for _, tc := range cases {
		if got := MaxXContainersForRole(tc.role); got != tc.want {
			t.Errorf("role %s: got %d want %d", tc.role, got, tc.want)
		}
	}
	if MaxXContainersPerUserSuper < 50 {
		t.Fatalf("super teto %d < 50", MaxXContainersPerUserSuper)
	}
	if MaxXContainersTotal < MaxXContainersPerUserSuper {
		t.Fatalf("total %d < super per-user %d", MaxXContainersTotal, MaxXContainersPerUserSuper)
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
