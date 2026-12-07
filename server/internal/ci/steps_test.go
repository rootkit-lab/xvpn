package ci

import (
	"strings"
	"testing"
)

func TestParseLogSteps_GroupsAndStarRun(t *testing.T) {
	log := strings.TrimPrefix(`
[changes] ⭐ Run Set up job
[changes] ##[group]Run actions/checkout@v4
[changes] Cloning into...
[changes] ##[endgroup]
[changes] ⭐ Run Detect changes
[changes] ##[group]Run ./scripts/detect.sh
[changes] ok
[changes] ##[endgroup]
[server] ⭐ Run go test
[server] ##[group]Run go test ./...
[server] --- FAIL: TestX
::error file=server/foo.go,line=12::boom
Process completed with exit code 1
[server] ##[endgroup]
`, "\n")

	steps := ParseLogSteps(log)
	if len(steps) < 3 {
		t.Fatalf("steps: %+v", steps)
	}
	if steps[0].Name != "Set up job" || steps[0].JobName != "changes" {
		t.Fatalf("first: %+v", steps[0])
	}
	if steps[0].LogStart != 0 {
		t.Fatalf("log_start: %d", steps[0].LogStart)
	}

	failed := LastFailedStep(steps)
	if failed == nil || failed.JobName != "server" {
		t.Fatalf("last failed: %+v", failed)
	}
	if !strings.Contains(failed.Name, "go test") {
		t.Fatalf("failed name: %q", failed.Name)
	}
	slice := strings.Join(strings.Split(log, "\n")[failed.LogStart:failed.LogEnd], "\n")
	if !strings.Contains(slice, "FAIL") {
		t.Fatalf("slice missing FAIL: %q", slice)
	}

	serverOnly := StepsForJob(steps, "server")
	if len(serverOnly) == 0 {
		t.Fatal("expected server steps")
	}
	for _, s := range serverOnly {
		if s.JobName != "" && s.JobName != "server" {
			t.Fatalf("leak: %+v", s)
		}
	}
}

func TestParseLogSteps_Empty(t *testing.T) {
	if ParseLogSteps("") != nil {
		t.Fatal("empty")
	}
	steps := ParseLogSteps("hello\nworld\n")
	if len(steps) != 1 || steps[0].Name != "Log" {
		t.Fatalf("fallback: %+v", steps)
	}
}
