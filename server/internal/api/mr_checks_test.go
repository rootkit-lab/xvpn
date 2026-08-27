package api

import (
	"strings"
	"testing"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/ci"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestMRChecksBlockRequiredJob(t *testing.T) {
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
		RequiredApprovals: 0, RequiredStatusChecks: []string{"server"},
	}
	if err := app.Store.DB.Create(&rule).Error; err != nil {
		t.Fatal(err)
	}

	stepsJSON := ci.MarshalJobSteps([]ci.JobStep{
		{ID: "changes", Name: "changes", Status: "success"},
		{ID: "server", Name: "server", Status: "success"},
		{ID: "web", Name: "web", Status: "failed"},
	})
	job := store.CiJob{
		ProjectID: proj.ID, Number: 1, Trigger: "pull_request", Ref: "feat",
		SHA: "abc123", MergeRequestNumber: &mr.Number, Workflow: "ci",
		Status: store.CiFailed, JobsJSON: stepsJSON,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := app.Store.DB.Create(&job).Error; err != nil {
		t.Fatal(err)
	}

	app.Config.GitDir = t.TempDir()
	// RevParse fails → empty sha; fall back to MR-scoped jobs without sha filter.
	reason := app.mrChecksBlock(proj, mr)
	if reason != "" {
		t.Fatalf("required job server should pass despite web failed: %q", reason)
	}

	_ = app.Store.DB.Model(&job).Updates(map[string]any{
		"jobs_json": ci.MarshalJobSteps([]ci.JobStep{
			{ID: "server", Name: "server", Status: "failed"},
		}),
	}).Error
	reason = app.mrChecksBlock(proj, mr)
	if !strings.Contains(reason, "server") {
		t.Fatalf("expected server failed block, got %q", reason)
	}
}

func TestMRChecksBlockRequiredWorkflow(t *testing.T) {
	app, _ := newTestApp(t)
	org, ok := app.defaultOrganization()
	if !ok {
		t.Fatal("xcorp")
	}
	proj := store.Project{
		OrganizationID: org.ID, Slug: "lab2", Name: "Lab2", SocialGroupID: 1,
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
		RequiredStatusChecks: []string{"ci"},
	}
	if err := app.Store.DB.Create(&rule).Error; err != nil {
		t.Fatal(err)
	}
	job := store.CiJob{
		ProjectID: proj.ID, Number: 1, Trigger: "pull_request", Ref: "feat",
		SHA: "def", MergeRequestNumber: &mr.Number, Workflow: "ci",
		Status:    store.CiSuccess,
		JobsJSON:  ci.MarshalJobSteps([]ci.JobStep{{ID: "server", Status: "success"}}),
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := app.Store.DB.Create(&job).Error; err != nil {
		t.Fatal(err)
	}
	app.Config.GitDir = t.TempDir()
	if reason := app.mrChecksBlock(proj, mr); reason != "" {
		t.Fatalf("workflow ci success: %q", reason)
	}
}
