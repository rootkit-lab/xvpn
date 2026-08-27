package ci

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// JobStep is a persisted GHA job status (child of a CiJob workflow run).
type JobStep struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Status string   `json:"status"`
	Needs  []string `json:"needs,omitempty"`
}

// RunSnapshot is the latest workflow run used for required-check evaluation.
type RunSnapshot struct {
	Workflow string
	Status   string
	Steps    []JobStep
}

// BuildJobSteps derives per-job statuses from workflow YAML, run status and act log.
func BuildJobSteps(workflowYAML, log, runStatus string) []JobStep {
	g := ParseWorkflowGraph(workflowYAML)
	if len(g.Jobs) == 0 {
		return nil
	}
	g = ApplyRunStatus(g, runStatus)
	g = InferJobStatusesFromLog(g, log)
	out := make([]JobStep, 0, len(g.Jobs))
	for _, j := range g.Jobs {
		st := strings.TrimSpace(j.Status)
		if st == "" {
			st = "pending"
		}
		out = append(out, JobStep{
			ID: j.ID, Name: j.Name, Status: st, Needs: append([]string(nil), j.Needs...),
		})
	}
	return out
}

func MarshalJobSteps(steps []JobStep) string {
	if len(steps) == 0 {
		return ""
	}
	b, err := json.Marshal(steps)
	if err != nil {
		return ""
	}
	return string(b)
}

func ParseJobStepsJSON(raw string) []JobStep {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var steps []JobStep
	if err := json.Unmarshal([]byte(raw), &steps); err != nil {
		return nil
	}
	return steps
}

// JobStepSatisfied reports whether a job-level check passes (skipped counts as success).
func JobStepSatisfied(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "success", "skipped":
		return true
	default:
		return false
	}
}

func runStatusTerminal(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "success", "failed", "canceled", "cancelled":
		return true
	default:
		return false
	}
}

func findJobStep(steps []JobStep, name string) *JobStep {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	for i := range steps {
		if strings.EqualFold(steps[i].ID, name) || strings.EqualFold(steps[i].Name, name) {
			return &steps[i]
		}
	}
	return nil
}

func orderRunsForJobLookup(runs []RunSnapshot) []RunSnapshot {
	out := append([]RunSnapshot(nil), runs...)
	sort.SliceStable(out, func(i, j int) bool {
		wi := strings.ToLower(strings.TrimSpace(out[i].Workflow))
		wj := strings.ToLower(strings.TrimSpace(out[j].Workflow))
		if wi == "ci" && wj != "ci" {
			return true
		}
		if wj == "ci" && wi != "ci" {
			return false
		}
		return wi < wj
	})
	return out
}

// RequiredCheckBlockReason returns a merge-block message for a single required check name,
// or "" when satisfied. Names match workflow (whole run) or GHA job id/name.
func RequiredCheckBlockReason(name string, runs []RunSnapshot) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	for _, r := range runs {
		wf := strings.TrimSpace(r.Workflow)
		if wf == "" {
			wf = "ci"
		}
		if strings.EqualFold(wf, name) {
			return workflowRunBlock(name, r.Status)
		}
	}

	ordered := orderRunsForJobLookup(runs)
	var sawRun bool
	for _, r := range ordered {
		if len(r.Steps) == 0 {
			continue
		}
		sawRun = true
		step := findJobStep(r.Steps, name)
		if step == nil {
			if !runStatusTerminal(r.Status) {
				return fmt.Sprintf("Required check %q pending — merge is blocked", name)
			}
			continue
		}
		if !runStatusTerminal(r.Status) {
			if JobStepSatisfied(step.Status) {
				continue
			}
			return fmt.Sprintf("Required check %q pending — merge is blocked", name)
		}
		if JobStepSatisfied(step.Status) {
			return ""
		}
		switch strings.ToLower(step.Status) {
		case "failed", "canceled", "cancelled":
			return fmt.Sprintf("Required check %q failed — merge is blocked", name)
		default:
			return fmt.Sprintf("Required check %q not successful — merge is blocked", name)
		}
	}
	if !sawRun {
		return fmt.Sprintf("Required check %q missing — merge is blocked", name)
	}
	return fmt.Sprintf("Required check %q missing — merge is blocked", name)
}

func workflowRunBlock(name, status string) string {
	st := strings.ToLower(strings.TrimSpace(status))
	switch st {
	case "failed", "canceled", "cancelled":
		return fmt.Sprintf("Required check %q failed — merge is blocked", name)
	case "success":
		return ""
	}
	if runStatusTerminal(status) {
		return fmt.Sprintf("Required check %q not successful — merge is blocked", name)
	}
	return fmt.Sprintf("Required check %q pending — merge is blocked", name)
}
