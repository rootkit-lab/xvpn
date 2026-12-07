package ci

import (
	"regexp"
	"strconv"
	"strings"
)

// AnnotationLevel espelha GitHub Actions annotations.
type AnnotationLevel string

const (
	AnnotationError   AnnotationLevel = "error"
	AnnotationWarning AnnotationLevel = "warning"
	AnnotationNotice  AnnotationLevel = "notice"
)

// Annotation é um finding estruturado de um run.
type Annotation struct {
	Level       AnnotationLevel `json:"level"`
	Message     string          `json:"message"`
	Title       string          `json:"title,omitempty"`
	Path        string          `json:"path,omitempty"`
	StartLine   *int            `json:"start_line,omitempty"`
	EndLine     *int            `json:"end_line,omitempty"`
	StartColumn *int            `json:"start_column,omitempty"`
	EndColumn   *int            `json:"end_column,omitempty"`
	JobName     string          `json:"job_name,omitempty"`
	StepName    string          `json:"step_name,omitempty"`
	Raw         string          `json:"raw,omitempty"`
}

const MaxAnnotations = 200

var (
	// ::error file=…::msg — com ou sem prefixo [job] do act.
	reWorkflowCmd = regexp.MustCompile(`::(error|warning|notice)(?:\s+([^:]*))?::(.*)$`)
	// ##[warning]Node.js 20… (formato runner / act)
	reHashCmd  = regexp.MustCompile(`##\[(error|warning|notice)\](.*)$`)
	reGoError  = regexp.MustCompile(`^([^:\s][^:\n]*\.(?:go|ts|tsx|js|jsx|py|rs)):(\d+)(?::(\d+))?:\s*(?:error:\s*)?(.+)$`)
	reExitCode = regexp.MustCompile(`(?i)Process completed with exit code ([1-9]\d*)`)
	reActJob   = regexp.MustCompile(`^\[([^\]]+)\]\s*`)
	reStepName = regexp.MustCompile(`(?i)(?:⭐\s*Run|##\[group\]|Run )\s*(.+)$`)
)

// ParseLogAnnotations extrai annotations reais do log do act / GitHub Actions.
func ParseLogAnnotations(log string) []Annotation {
	if strings.TrimSpace(log) == "" {
		return nil
	}
	seen := map[string]struct{}{}
	out := make([]Annotation, 0, 16)
	add := func(a Annotation) {
		if a.Message == "" {
			return
		}
		key := string(a.Level) + "|" + a.Path + "|" + strconv.Itoa(ptrInt(a.StartLine)) + "|" + a.Message
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		if a.Raw == "" {
			a.Raw = a.Message
		}
		out = append(out, a)
	}

	currentJob := ""
	currentStep := ""
	for _, rawLine := range strings.Split(strings.ReplaceAll(log, "\r\n", "\n"), "\n") {
		line := rawLine
		if m := reActJob.FindStringSubmatch(line); len(m) == 2 {
			currentJob = strings.TrimSpace(m[1])
			line = reActJob.ReplaceAllString(line, "")
		}
		if m := reStepName.FindStringSubmatch(line); len(m) == 2 {
			currentStep = strings.TrimSpace(m[1])
		}
		if m := reWorkflowCmd.FindStringSubmatch(line); len(m) == 4 {
			level := AnnotationLevel(m[1])
			props := parseWorkflowProps(m[2])
			msg := strings.TrimSpace(m[3])
			a := Annotation{
				Level: level, Message: msg, JobName: currentJob, StepName: currentStep, Raw: rawLine,
				Path: props["file"], Title: props["title"],
			}
			applyLineProps(&a, props)
			add(a)
			continue
		}
		if m := reHashCmd.FindStringSubmatch(line); len(m) == 3 {
			level := AnnotationLevel(m[1])
			msg := strings.TrimSpace(m[2])
			add(Annotation{
				Level: level, Message: msg, JobName: currentJob, StepName: currentStep, Raw: rawLine,
				Title: currentStep,
			})
			continue
		}
		if m := reExitCode.FindStringSubmatch(line); len(m) == 2 {
			add(Annotation{
				Level:    AnnotationError,
				Message:  "Process completed with exit code " + m[1],
				Title:    currentStep,
				JobName:  currentJob,
				StepName: currentStep,
				Raw:      rawLine,
			})
			continue
		}
		if m := reGoError.FindStringSubmatch(line); len(m) >= 5 {
			msg := strings.TrimSpace(m[4])
			low := strings.ToLower(msg)
			if !strings.Contains(low, "error") && !strings.Contains(low, "cannot") &&
				!strings.Contains(low, "undefined") && !strings.Contains(low, "expected") {
				if !strings.HasPrefix(low, "fatal") {
					continue
				}
			}
			lineN, _ := strconv.Atoi(m[2])
			a := Annotation{
				Level: AnnotationError, Message: msg, Path: m[1],
				JobName: currentJob, StepName: currentStep, Raw: rawLine,
			}
			if lineN > 0 {
				a.StartLine = &lineN
				a.EndLine = &lineN
			}
			if m[3] != "" {
				if col, err := strconv.Atoi(m[3]); err == nil {
					a.StartColumn = &col
				}
			}
			add(a)
		}
		if len(out) >= MaxAnnotations {
			break
		}
	}
	return out
}

func applyLineProps(a *Annotation, props map[string]string) {
	if v := props["line"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			a.StartLine = &n
			a.EndLine = &n
		}
	}
	if v := props["endLine"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			a.EndLine = &n
		}
	}
	if v := props["col"]; v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			a.StartColumn = &n
		}
	}
}

func parseWorkflowProps(s string) map[string]string {
	out := map[string]string{}
	s = strings.TrimSpace(s)
	if s == "" {
		return out
	}
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		out[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return out
}

func ptrInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}
