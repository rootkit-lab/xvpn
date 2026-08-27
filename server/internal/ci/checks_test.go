package ci

import "testing"

func TestRequiredCheckBlockReason_workflow(t *testing.T) {
	runs := []RunSnapshot{
		{Workflow: "ci", Status: "success", Steps: []JobStep{{ID: "server", Status: "success"}}},
	}
	if msg := RequiredCheckBlockReason("ci", runs); msg != "" {
		t.Fatalf("ci success: %q", msg)
	}
	runs[0].Status = "failed"
	if msg := RequiredCheckBlockReason("ci", runs); msg == "" {
		t.Fatal("ci failed should block")
	}
}

func TestRequiredCheckBlockReason_jobSuccess(t *testing.T) {
	runs := []RunSnapshot{{
		Workflow: "ci",
		Status:   "success",
		Steps: []JobStep{
			{ID: "changes", Status: "success"},
			{ID: "server", Status: "success"},
			{ID: "web", Status: "skipped"},
		},
	}}
	if msg := RequiredCheckBlockReason("server", runs); msg != "" {
		t.Fatalf("server: %q", msg)
	}
	if msg := RequiredCheckBlockReason("web", runs); msg != "" {
		t.Fatalf("skipped web: %q", msg)
	}
}

func TestRequiredCheckBlockReason_jobFailedIgnoredWhenNotRequired(t *testing.T) {
	runs := []RunSnapshot{{
		Workflow: "ci",
		Status:   "failed",
		Steps: []JobStep{
			{ID: "server", Status: "success"},
			{ID: "web", Status: "failed"},
		},
	}}
	if msg := RequiredCheckBlockReason("server", runs); msg != "" {
		t.Fatalf("required server should pass despite web failed: %q", msg)
	}
	if msg := RequiredCheckBlockReason("web", runs); msg == "" {
		t.Fatal("required web should block")
	}
}

func TestRequiredCheckBlockReason_skippedJobInSteps(t *testing.T) {
	runs := []RunSnapshot{{
		Workflow: "ci",
		Status:   "success",
		Steps: []JobStep{
			{ID: "changes", Status: "success"},
			{ID: "server", Status: "success"},
			{ID: "web", Status: "skipped"},
		},
	}}
	if msg := RequiredCheckBlockReason("web", runs); msg != "" {
		t.Fatalf("skipped web in steps: %q", msg)
	}
}

func TestRequiredCheckBlockReason_missing(t *testing.T) {
	if msg := RequiredCheckBlockReason("server", nil); msg == "" {
		t.Fatal("expected missing")
	}
}

func TestJobStepSatisfied(t *testing.T) {
	for _, st := range []string{"success", "skipped", "SUCCESS", "Skipped"} {
		if !JobStepSatisfied(st) {
			t.Fatalf("%q should satisfy", st)
		}
	}
	if JobStepSatisfied("failed") {
		t.Fatal("failed should not satisfy")
	}
}
