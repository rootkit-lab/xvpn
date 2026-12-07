package auth

import "testing"

func TestForgeAPIPath(t *testing.T) {
	ok := []string{
		"/api/projects",
		"/api/projects/xcorp/xvpn/issues",
		"/api/orgs/xcorp",
		"/api/xgit/repos",
		"/api/search",
		"/api/auth/me",
		"/api/status",
		"projects/x/y",
		"/api/graphql",
		"/graphql",
		"/api/v3/user",
		"/repos/xcorp/xvpn",
		"/user",
	}
	for _, p := range ok {
		if !ForgeAPIPath(p) {
			t.Errorf("esperava allow: %q", p)
		}
	}
	deny := []string{
		"/api/me/devices",
		"/api/social/feed",
		"/api/admin/users",
		"/api/v1/me",
		"/api/marketplace/apps",
	}
	for _, p := range deny {
		if ForgeAPIPath(p) {
			t.Errorf("esperava deny: %q", p)
		}
	}
}
