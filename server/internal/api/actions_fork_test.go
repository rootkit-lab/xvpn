package api

import (
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestAllowActionsForPRAuthor(t *testing.T) {
	app, _ := newTestApp(t)
	org, ok := app.defaultOrganization()
	if !ok {
		t.Fatal("xcorp")
	}
	proj := store.Project{OrganizationID: org.ID, Slug: "lab", Name: "Lab", SocialGroupID: 1}
	if err := app.Store.DB.Create(&proj).Error; err != nil {
		t.Fatal(err)
	}
	guest := createTestUserWithRole(t, app, "guestu", "senha-guest-ok1", store.RoleMember)
	dev := createTestUserWithRole(t, app, "devu", "senha-devu-ok-1", store.RoleMember)
	_ = app.Store.DB.Create(&store.ProjectMember{ProjectID: proj.ID, UserID: guest.ID, Role: store.ProjectRoleGuest}).Error
	_ = app.Store.DB.Create(&store.ProjectMember{ProjectID: proj.ID, UserID: dev.ID, Role: store.ProjectRoleDeveloper}).Error

	if app.allowActionsForPRAuthor(proj, guest) {
		t.Fatal("guest não deveria disparar Actions com fork_prs off")
	}
	if !app.allowActionsForPRAuthor(proj, dev) {
		t.Fatal("developer deveria disparar")
	}
	proj.ActionsForkPRs = true
	if !app.allowActionsForPRAuthor(proj, guest) {
		t.Fatal("com fork_prs on, guest dispara")
	}
}
