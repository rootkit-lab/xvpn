package ci

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// LogStep é um step inferido do log act / GitHub Actions.
type LogStep struct {
	Name     string `json:"name"`
	Status   string `json:"status"` // pending|running|success|failed|skipped|canceled
	JobName  string `json:"job_name,omitempty"`
	Duration *int64 `json:"duration_ms,omitempty"`
	LogStart int    `json:"log_start"` // 0-based line index (inclusive)
	LogEnd   int    `json:"log_end"`   // exclusive
}

var (
	reGroupStart = regexp.MustCompile(`(?i)^(?:\[[^\]]+\]\s*)?(?:##\[group\]|⭐\s*Run\s+|##\[command\])\s*(.*)$`)
	reGroupEnd   = regexp.MustCompile(`(?i)^(?:\[[^\]]+\]\s*)?##\[endgroup\]\s*$`)
	reActJobPref = regexp.MustCompile(`^\[([^\]]+)\]\s*`)
	reStepOK     = regexp.MustCompile(`(?i)(?:✔|✅|✓).*success|Process completed with exit code 0|##\[endgroup\]`)
	reStepFail   = regexp.MustCompile(`(?i)(?:✖|❌|failure|failed)|Process completed with exit code [1-9]|##\[error\]`)
	reDuration   = regexp.MustCompile(`(?i)(?:took|duration)[:\s]+(\d+(?:\.\d+)?)\s*(ms|s|sec|seconds)?`)
)

// ParseLogSteps extrai steps de um log act (`##[group]`, `⭐ Run`, group end).
// Linhas sem grupo viram um step sintético "Setup" se houver conteúdo antes do primeiro group.
func ParseLogSteps(log string) []LogStep {
	if strings.TrimSpace(log) == "" {
		return nil
	}
	lines := strings.Split(strings.ReplaceAll(log, "\r\n", "\n"), "\n")
	// Drop trailing empty line from final newline.
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return nil
	}

	var steps []LogStep
	var cur *LogStep
	currentJob := ""
	sawGroup := false
	closeCur := func(end int, statusHint string) {
		if cur == nil {
			return
		}
		if end < cur.LogStart {
			end = cur.LogStart
		}
		if end > len(lines) {
			end = len(lines)
		}
		cur.LogEnd = end
		if cur.Status == "" || cur.Status == "running" {
			cur.Status = inferStepStatus(lines[cur.LogStart:end], statusHint)
		}
		steps = append(steps, *cur)
		cur = nil
	}

	for i, raw := range lines {
		line := strings.TrimRight(raw, "\r")
		if m := reActJobPref.FindStringSubmatch(line); len(m) == 2 {
			currentJob = strings.TrimSpace(m[1])
		}
		if reGroupEnd.MatchString(line) {
			if cur != nil {
				closeCur(i+1, "")
			}
			continue
		}
		if m := reGroupStart.FindStringSubmatch(line); len(m) == 2 {
			sawGroup = true
			name := strings.TrimSpace(m[1])
			name = strings.TrimPrefix(name, "Run ")
			name = strings.TrimSpace(name)
			if name == "" {
				name = "Step"
			}
			if cur != nil {
				closeCur(i, "")
			}
			st := LogStep{
				Name:     name,
				Status:   "running",
				JobName:  currentJob,
				LogStart: i,
				LogEnd:   i + 1,
			}
			if d := parseDurationHint(line); d != nil {
				st.Duration = d
			}
			cur = &st
			continue
		}
		if cur == nil && strings.TrimSpace(line) != "" {
			// Prefácio antes do primeiro group.
			cur = &LogStep{
				Name:     "Setup",
				Status:   "running",
				JobName:  currentJob,
				LogStart: i,
				LogEnd:   i + 1,
			}
		}
	}
	if cur != nil {
		closeCur(len(lines), "")
	}
	if len(steps) == 0 {
		return []LogStep{{
			Name:     "Log",
			Status:   inferStepStatus(lines, ""),
			LogStart: 0,
			LogEnd:   len(lines),
		}}
	}
	if !sawGroup && len(steps) == 1 && steps[0].Name == "Setup" {
		steps[0].Name = "Log"
	}
	return steps
}

// StepsForJob filtra steps pelo nome do job act (`[job]`).
func StepsForJob(steps []LogStep, jobName string) []LogStep {
	jobName = strings.TrimSpace(jobName)
	if jobName == "" {
		return steps
	}
	out := make([]LogStep, 0, len(steps))
	for _, s := range steps {
		if s.JobName == "" || strings.EqualFold(s.JobName, jobName) {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		return steps
	}
	return out
}

// LastFailedStep devolve o último step com status failed (para fail-fast panel).
func LastFailedStep(steps []LogStep) *LogStep {
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].Status == "failed" {
			s := steps[i]
			return &s
		}
	}
	return nil
}

func inferStepStatus(lines []string, hint string) string {
	if hint != "" {
		return hint
	}
	joined := strings.Join(lines, "\n")
	if reStepFail.MatchString(joined) {
		return "failed"
	}
	if reStepOK.MatchString(joined) {
		return "success"
	}
	// Sem marcador claro: se o bloco acabou, assume success (act omite OK em groups).
	return "success"
}

func parseDurationHint(line string) *int64 {
	m := reDuration.FindStringSubmatch(line)
	if len(m) < 2 {
		return nil
	}
	sec, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return nil
	}
	unit := strings.ToLower(strings.TrimSpace(m[2]))
	var d time.Duration
	switch unit {
	case "ms":
		d = time.Duration(sec * float64(time.Millisecond))
	default:
		d = time.Duration(sec * float64(time.Second))
	}
	ms := d.Milliseconds()
	return &ms
}
