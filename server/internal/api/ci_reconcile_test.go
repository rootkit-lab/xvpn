package api

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/auth"
	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestReconcileStaleCiJobs(t *testing.T) {
	app, router, adminTok := setupGitApp(t)
	app.Config.CIStaleAfter = time.Minute
	app.Config.DriverProjectsDir = t.TempDir()
	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "lab", Name: "Lab"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d", rec.Code)
	}
	var row store.Project
	if err := app.Store.DB.Where("slug = ?", "lab").First(&row).Error; err != nil {
		t.Fatal(err)
	}

	stale := store.CiJob{
		ProjectID: row.ID, Number: 1, Trigger: ciTriggerPush,
		Ref: "refs/heads/main", SHA: strings.Repeat("a", 40), Workflow: "ci",
		Status: store.CiRunning,
	}
	if err := app.Store.DB.Create(&stale).Error; err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Minute)
	if err := app.Store.DB.Model(&stale).Updates(map[string]any{
		"updated_at": old,
		"started_at": old,
	}).Error; err != nil {
		t.Fatal(err)
	}

	n, err := app.ReconcileStaleCiJobs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("reaped %d want 1", n)
	}
	var after store.CiJob
	if err := app.Store.DB.First(&after, stale.ID).Error; err != nil {
		t.Fatal(err)
	}
	if after.Status != store.CiFailed || !strings.Contains(after.Error, "stale job reaper") {
		t.Fatalf("job: %+v", after)
	}
}

func TestCiRunnerReconcileEndpoint(t *testing.T) {
	app, router, adminTok := setupGitApp(t)
	app.Config.DriverProjectsDir = t.TempDir()
	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "lab", Name: "Lab"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d", rec.Code)
	}
	var proj store.Project
	if err := app.Store.DB.Where("slug = ?", "lab").First(&proj).Error; err != nil {
		t.Fatal(err)
	}

	token := "runner-reconcile-token"
	hash, err := auth.HashPassword(token)
	if err != nil {
		t.Fatal(err)
	}
	srv := store.MeshServer{
		BitLaunchID: "ci-reconcile", Name: "runner-r", Hostname: "runner-r",
		Role: store.ServerRoleRunner, WgIP: "10.66.66.19", Labels: []string{"runner"},
		RunnerTokenHash: hash, Status: "active",
	}
	if err := app.Store.DB.Create(&srv).Error; err != nil {
		t.Fatal(err)
	}
	rid := srv.ID
	job := store.CiJob{
		ProjectID: proj.ID, Number: 99, Trigger: ciTriggerPush,
		Ref: "refs/heads/main", SHA: strings.Repeat("b", 40), Workflow: "ci",
		Status: store.CiRunning, RunnerID: &rid,
	}
	if err := app.Store.DB.Create(&job).Error; err != nil {
		t.Fatal(err)
	}

	rec = doRunner(t, router, http.MethodPost, "/api/ci/runners/reconcile", nil, token, "10.66.66.19:9")
	if rec.Code != http.StatusOK {
		t.Fatalf("reconcile: %d %s", rec.Code, rec.Body.String())
	}
	var after store.CiJob
	if err := app.Store.DB.First(&after, job.ID).Error; err != nil {
		t.Fatal(err)
	}
	if after.Status != store.CiFailed || after.FinishedAt == nil {
		t.Fatalf("job: %+v", after)
	}
}

func TestConcurrencyCancelInProgress(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git não está no PATH")
	}
	app, router, adminTok := setupGitApp(t)
	app.Config.DriverProjectsDir = t.TempDir()
	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "lab", Name: "Lab"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d", rec.Code)
	}
	var row store.Project
	if err := app.Store.DB.Where("slug = ?", "lab").First(&row).Error; err != nil {
		t.Fatal(err)
	}

	wf := `name: ci
concurrency:
  group: ci-${{ github.ref }}
  cancel-in-progress: true
on:
  push:
jobs:
  test:
    runs-on: ubuntu-latest
    steps:
      - run: echo ok
`
	sha := seedCIWorkflowOnMain(t, app.Config.GitDir, "xcorp/lab", wf)

	old := app.enqueueCiJobAs(row, ciTriggerPush, "refs/heads/main", sha, nil, "admin", store.CiRunning, "ci")
	if old == nil {
		t.Fatal("old job nil")
	}

	next := app.enqueueCiJobAs(row, ciTriggerPush, "refs/heads/main", sha, nil, "admin", store.CiPending, "ci")
	if next == nil {
		t.Fatal("next job nil")
	}

	var refreshed store.CiJob
	if err := app.Store.DB.First(&refreshed, old.ID).Error; err != nil {
		t.Fatal(err)
	}
	if refreshed.Status != store.CiCanceled {
		t.Fatalf("old job status=%s want canceled", refreshed.Status)
	}
	if next.ConcurrencyGroup != "ci-refs/heads/main" {
		t.Fatalf("new group=%q", next.ConcurrencyGroup)
	}
}

func seedCIWorkflowOnMain(t *testing.T, root, slug, wfBody string) string {
	t.Helper()
	if err := forge.InitBare(root, slug); err != nil {
		t.Fatal(err)
	}
	dir, err := forge.RepoPath(root, slug)
	if err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(t.TempDir(), "w")
	runGitTest(t, "", "clone", dir, work)
	if err := os.MkdirAll(filepath.Join(work, ".github", "workflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, ".github", "workflows", "ci.yml"), []byte(wfBody), 0o644); err != nil {
		t.Fatal(err)
	}
	runGitTest(t, work, "add", ".github/workflows/ci.yml")
	runGitTest(t, work, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-m", "ci")
	runGitTest(t, work, "branch", "-M", "main")
	runGitTest(t, work, "push", "-u", "origin", "main")
	sha, err := forge.RevParse(root, slug, "main")
	if err != nil {
		t.Fatal(err)
	}
	return sha
}

func runGitTest(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
