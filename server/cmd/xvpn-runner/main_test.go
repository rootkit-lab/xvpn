package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestActPlatformArgs(t *testing.T) {
	t.Setenv("XVPN_ACT_PLATFORMS", "ubuntu-latest=registry.corp/xcorp/xvpn:ci-1,ubuntu-22.04=other:2")
	args := actPlatformArgs(nil)
	want := []string{
		"-P", "ubuntu-latest=registry.corp/xcorp/xvpn:ci-1",
		"-P", "ubuntu-22.04=other:2",
	}
	if len(args) != len(want) {
		t.Fatalf("got %v want %v", args, want)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("args[%d]=%q want %q", i, args[i], want[i])
		}
	}
	jobArgs := actPlatformArgs([]string{"ubuntu-latest=registry.corp/xcorp/teste:ci-1"})
	if len(jobArgs) != 2 || jobArgs[1] != "ubuntu-latest=registry.corp/xcorp/teste:ci-1" {
		t.Fatalf("job platforms should override env: %v", jobArgs)
	}
	t.Setenv("XVPN_ACT_PLATFORMS", "")
	if got := actPlatformArgs(nil); got != nil {
		t.Fatalf("empty env should return nil, got %v", got)
	}
}

func TestRunnerWorkers(t *testing.T) {
	t.Setenv("XVPN_RUNNER_WORKERS", "")
	if runnerWorkers() != 1 {
		t.Fatal("default workers should be 1")
	}
	t.Setenv("XVPN_RUNNER_WORKERS", "3")
	if runnerWorkers() != 3 {
		t.Fatal("expected 3 workers")
	}
	t.Setenv("XVPN_RUNNER_WORKERS", "99")
	if runnerWorkers() != 8 {
		t.Fatal("workers capped at 8")
	}
}

func TestLooksLikeForgeJWE(t *testing.T) {
	if !looksLikeForgeJWE("a.b.c.d.e") {
		t.Fatal("expected JWE")
	}
	if looksLikeForgeJWE("ghp_abc") || looksLikeForgeJWE("github_pat_x") || looksLikeForgeJWE("") {
		t.Fatal("github tokens / empty must not look like forge JWE")
	}
}

func TestRunJobExecutesWorkflowWithAct(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git não está no PATH")
	}
	work := t.TempDir()
	repo := filepath.Join(work, "repo")
	runTestCommand(t, work, git, "init", repo)
	runTestCommand(t, repo, git, "config", "user.email", "test@example.com")
	runTestCommand(t, repo, git, "config", "user.name", "xvpn-test")
	workflow := filepath.Join(repo, ".github", "workflows")
	if err := os.MkdirAll(workflow, 0o755); err != nil {
		t.Fatal(err)
	}
	workflowPath := filepath.Join(workflow, "ci.yml")
	if err := os.WriteFile(workflowPath, []byte("name: ci\non: pull_request\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestCommand(t, repo, git, "add", ".")
	runTestCommand(t, repo, git, "commit", "-m", "test")
	sha := strings.TrimSpace(string(runTestCommand(t, repo, git, "rev-parse", "HEAD")))
	appDir := filepath.Join(repo, "apps", "xvpn-client")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "marketplace.yaml"), []byte("slug: xvpn-client\nurl: main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "app.txt"), []byte("main-src\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestCommand(t, repo, git, "add", ".")
	runTestCommand(t, repo, git, "commit", "-m", "main app")
	sha = strings.TrimSpace(string(runTestCommand(t, repo, git, "rev-parse", "HEAD")))
	if err := os.WriteFile(filepath.Join(appDir, "app.txt"), []byte("tag-src\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(appDir, "marketplace.yaml"), []byte("slug: xvpn-client\nurl: tag-github\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runTestCommand(t, repo, git, "add", ".")
	runTestCommand(t, repo, git, "commit", "-m", "tag app")
	runTestCommand(t, repo, git, "tag", "xvpn-client-v0.1.7")
	runTestCommand(t, repo, git, "checkout", "-B", "main", sha)

	argsFile := filepath.Join(work, "act-args")
	act := filepath.Join(work, "act")
	if err := os.WriteFile(act, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$XVPN_TEST_ACT_ARGS\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XVPN_ACT_BIN", act)
	t.Setenv("XVPN_TEST_ACT_ARGS", argsFile)
	t.Setenv("XVPN_PUBLISH_TOKEN", "publish-secret")
	t.Setenv("XVPN_ACT_PLATFORMS", "ubuntu-latest=registry.corp.ihuull.com/xcorp/xvpn:ci-test")

	var buf bytes.Buffer
	status, artifact := runJob(context.Background(), &claimJob{
		Slug:         "xcorp/lab",
		SHA:          sha,
		Ref:          "refs/heads/main",
		Workflow:     "ci",
		CloneURL:     repo,
		WorkflowPath: ".github/workflows/ci.yml",
		ActEvent:     "pull_request",
		ActPlatforms: []string{"ubuntu-latest=registry.corp.ihuull.com/xcorp/xvpn:ci-test"},
		Secrets:      map[string]string{"XVPN_PUBLISH_TOKEN": "publish-secret"},
		Variables:    map[string]string{"XVPN_SYNC_URL": "https://sync.example"},
		Inputs:       map[string]string{"tag": "xvpn-client-v0.1.7"},
	}, "runner-token", "https://xgit.example", &buf, nil)
	logText := buf.String()
	if status != "success" || artifact != "" {
		t.Fatalf("runJob: status=%s artifact=%q log=%s", status, artifact, logText)
	}
	if !strings.Contains(logText, "+ overlay app from dispatch tag xvpn-client-v0.1.7") {
		t.Fatalf("expected tag overlay log, got: %s", logText)
	}
	// Workspace after runJob is deleted; trust log line for keep marketplace.
	if !strings.Contains(logText, "+ keep apps/xvpn-client/marketplace.yaml from main") {
		t.Fatalf("expected marketplace keep log, got: %s", logText)
	}
	args, err := os.ReadFile(argsFile)
	if err != nil {
		t.Fatal(err)
	}
	got := string(args)
	for _, expected := range []string{
		"pull_request",
		"-W", ".github/workflows/ci.yml",
		"-P", "ubuntu-latest=registry.corp.ihuull.com/xcorp/xvpn:ci-test",
		"--artifact-server-path",
		"--secret", "XVPN_PUBLISH_TOKEN=publish-secret",
		"--env", "XVPN_SYNC_URL=https://sync.example",
		"--env", "GITHUB_REPOSITORY=xcorp/lab",
		"--env", "GITHUB_REPOSITORY_OWNER=xcorp",
		"--input", "tag=xvpn-client-v0.1.7",
	} {
		if !strings.Contains(got, expected) {
			t.Fatalf("act args missing %q: %s", expected, got)
		}
	}
	if strings.Contains(got, "--github-instance") {
		t.Fatalf("must not pass --github-instance (breaks github.com action clone): %s", got)
	}
}

func runTestCommand(t *testing.T, dir, name string, args ...string) []byte {
	t.Helper()
	command := exec.Command(name, args...)
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, output)
	}
	return output
}
