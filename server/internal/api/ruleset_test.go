package api

import (
	"strings"
	"testing"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestMRChecksBlockRuleset(t *testing.T) {
	app, _ := newTestApp(t)
	org, ok := app.defaultOrganization()
	if !ok {
		t.Fatal("xcorp")
	}
	proj := store.Project{
		OrganizationID: org.ID, Slug: "lab", Name: "Lab", SocialGroupID: 1,
	}
	proj.Organization = org
	if err := app.Store.DB.Create(&proj).Error; err != nil {
		t.Fatal(err)
	}
	mr := store.MergeRequest{
		ProjectID: proj.ID, Number: 1, Title: "t",
		SourceBranch: "feat", TargetBranch: "main",
		AuthorID: 1, Status: store.MROpen, ThreadID: 1,
	}
	if err := app.Store.DB.Create(&mr).Error; err != nil {
		t.Fatal(err)
	}
	rule := store.ProtectedBranch{
		ProjectID: proj.ID, Pattern: "main", MinPushRole: store.ProjectRoleMaintainer,
		RequiredApprovals: 1, RequiredStatusChecks: []string{"ci"},
	}
	if err := app.Store.DB.Create(&rule).Error; err != nil {
		t.Fatal(err)
	}

	reason := app.mrChecksBlock(proj, mr)
	if !strings.Contains(reason, "approval") {
		t.Fatalf("esperava bloqueio por approval, veio %q", reason)
	}

	if err := app.Store.DB.Create(&store.MergeRequestReview{
		MergeRequestID: mr.ID, AuthorID: 2, State: store.MRReviewApprove, Body: "ok",
	}).Error; err != nil {
		t.Fatal(err)
	}
	reason = app.mrChecksBlock(proj, mr)
	if !strings.Contains(reason, "ci") {
		t.Fatalf("esperava bloqueio por check missing, veio %q", reason)
	}

	app.Config.GitDir = t.TempDir()
	// Sem bare: RevParse falha → sha vazio → check still missing
	reason = app.mrChecksBlock(proj, mr)
	if !strings.Contains(reason, "ci") {
		t.Fatalf("ainda deveria exigir ci: %q", reason)
	}

	_ = app.Store.DB.Create(&store.CiJob{
		ProjectID: proj.ID, Number: 1, Trigger: "pull_request", Ref: "feat",
		SHA: "abc", MergeRequestNumber: &mr.Number, Workflow: "ci",
		Status: store.CiSuccess, CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}).Error
	// sha still empty without git — required check looks up by sha; with empty sha no jobs match
	// Force path: set rule only approvals after clearing checks via empty required list test
	_ = app.Store.DB.Model(&rule).Updates(map[string]any{
		"required_approvals": 1, "required_status_checks": nil,
	}).Error
	_ = app.Store.DB.First(&rule, rule.ID)
	rule.RequiredStatusChecks = nil
	_ = app.Store.DB.Save(&rule).Error
	reason = app.mrChecksBlock(proj, mr)
	if reason != "" {
		t.Fatalf("com 1 approval e sem checks, não deveria bloquear: %q", reason)
	}
}
