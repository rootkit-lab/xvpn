package ci

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// GraphJob é um nó do workflow graph (Summary Actions).
type GraphJob struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Needs      []string `json:"needs"`
	Status     string   `json:"status"` // pending|running|success|failed|canceled|skipped
	DurationMs *int64   `json:"duration_ms,omitempty"`
	Matrix     bool     `json:"matrix,omitempty"`
}

// GraphConcurrency espelha concurrency: no YAML.
type GraphConcurrency struct {
	Group            string `json:"group,omitempty"`
	CancelInProgress bool   `json:"cancel_in_progress,omitempty"`
}

// WorkflowGraph é o payload do Summary.
type WorkflowGraph struct {
	Jobs        []GraphJob        `json:"jobs"`
	Concurrency *GraphConcurrency `json:"concurrency,omitempty"`
}

type workflowGraphDoc struct {
	Concurrency any                    `yaml:"concurrency"`
	Jobs        map[string]graphJobDoc `yaml:"jobs"`
}

type graphJobDoc struct {
	Name     string `yaml:"name"`
	Needs    any    `yaml:"needs"`
	Strategy *struct {
		Matrix map[string]any `yaml:"matrix"`
	} `yaml:"strategy"`
	If string `yaml:"if"`
}

// ParseWorkflowGraph extrai jobs, needs, matrix e concurrency do YAML Actions.
func ParseWorkflowGraph(body string) WorkflowGraph {
	var doc workflowGraphDoc
	if err := yaml.Unmarshal([]byte(body), &doc); err != nil || len(doc.Jobs) == 0 {
		return WorkflowGraph{}
	}
	g := WorkflowGraph{Concurrency: parseConcurrency(doc.Concurrency)}
	ids := make([]string, 0, len(doc.Jobs))
	for id := range doc.Jobs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		jd := doc.Jobs[id]
		name := strings.TrimSpace(jd.Name)
		if name == "" {
			name = id
		}
		needs := stringList(jd.Needs)
		matrixKeys := matrixCombinations(jd.Strategy)
		if len(matrixKeys) == 0 {
			g.Jobs = append(g.Jobs, GraphJob{
				ID: id, Name: name, Needs: needs, Status: "pending",
			})
			continue
		}
		for _, mk := range matrixKeys {
			nid := id + " (" + mk + ")"
			g.Jobs = append(g.Jobs, GraphJob{
				ID: nid, Name: name + " (" + mk + ")", Needs: needs, Status: "pending", Matrix: true,
			})
		}
	}
	return g
}

func parseConcurrency(raw any) *GraphConcurrency {
	switch v := raw.(type) {
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil
		}
		return &GraphConcurrency{Group: s}
	case map[string]any:
		out := &GraphConcurrency{}
		if g, ok := v["group"].(string); ok {
			out.Group = strings.TrimSpace(g)
		}
		switch c := v["cancel-in-progress"].(type) {
		case bool:
			out.CancelInProgress = c
		case string:
			out.CancelInProgress = strings.EqualFold(c, "true")
		}
		if out.Group == "" && !out.CancelInProgress {
			return nil
		}
		return out
	default:
		return nil
	}
}

// matrixCombinations devolve labels simples "os: ubuntu, go: 1.22" (produto cartesiano limitado).
func matrixCombinations(st *struct {
	Matrix map[string]any `yaml:"matrix"`
}) []string {
	if st == nil || len(st.Matrix) == 0 {
		return nil
	}
	keys := make([]string, 0, len(st.Matrix))
	for k := range st.Matrix {
		if k == "include" || k == "exclude" {
			continue
		}
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return nil
	}
	sort.Strings(keys)
	values := make([][]string, 0, len(keys))
	for _, k := range keys {
		values = append(values, anyToStrings(st.Matrix[k]))
	}
	combos := [][]string{{}}
	for _, vals := range values {
		if len(vals) == 0 {
			continue
		}
		next := make([][]string, 0, len(combos)*len(vals))
		for _, c := range combos {
			for _, v := range vals {
				cp := append(append([]string{}, c...), v)
				next = append(next, cp)
			}
		}
		combos = next
		if len(combos) > 32 {
			combos = combos[:32]
			break
		}
	}
	out := make([]string, 0, len(combos))
	for _, c := range combos {
		parts := make([]string, 0, len(c))
		for i, v := range c {
			if i < len(keys) {
				parts = append(parts, keys[i]+": "+v)
			}
		}
		if len(parts) > 0 {
			out = append(out, strings.Join(parts, ", "))
		}
	}
	return out
}

func anyToStrings(raw any) []string {
	switch t := raw.(type) {
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return nil
		}
		return []string{s}
	case []any:
		var out []string
		for _, x := range t {
			out = append(out, fmt.Sprint(x))
		}
		return out
	case int, int64, float64, bool:
		return []string{fmt.Sprint(t)}
	default:
		return nil
	}
}

// ApplyRunStatus propaga o status terminal do run pelos nós do grafo.
// Sem report por-job do act: job âncora = primeiro sem needs; needs de failed → skipped.
func ApplyRunStatus(g WorkflowGraph, runStatus string) WorkflowGraph {
	runStatus = strings.TrimSpace(runStatus)
	if runStatus == "" {
		return g
	}
	jobs := make([]GraphJob, len(g.Jobs))
	copy(jobs, g.Jobs)
	byID := map[string]int{}
	for i := range jobs {
		byID[jobs[i].ID] = i
		jobs[i].Status = "pending"
	}
	// Heurística: todos herdam success; se failed, o último job “folha” failed e dependentes skipped.
	switch runStatus {
	case "success":
		for i := range jobs {
			jobs[i].Status = "success"
		}
	case "canceled":
		for i := range jobs {
			jobs[i].Status = "canceled"
		}
	case "running", "pending", "awaiting_approval":
		for i := range jobs {
			if len(jobs[i].Needs) == 0 {
				jobs[i].Status = runStatus
			} else {
				jobs[i].Status = "pending"
			}
		}
	case "failed":
		// Mark root jobs success, last independent as failed — better: all attempted as failed if no needs chain.
		for i := range jobs {
			jobs[i].Status = "success"
		}
		// Find a job with no dependents to mark failed
		depended := map[string]bool{}
		for _, j := range jobs {
			for _, n := range j.Needs {
				depended[n] = true
			}
		}
		failedSet := false
		for i := len(jobs) - 1; i >= 0; i-- {
			if !depended[jobs[i].ID] {
				jobs[i].Status = "failed"
				failedSet = true
				// skip jobs that need this id
				for k := range jobs {
					for _, n := range jobs[k].Needs {
						if n == jobs[i].ID || strings.HasPrefix(jobs[i].ID, n+" ") {
							jobs[k].Status = "skipped"
						}
					}
				}
				break
			}
		}
		if !failedSet && len(jobs) > 0 {
			jobs[len(jobs)-1].Status = "failed"
		}
	}
	_ = byID
	g.Jobs = jobs
	return g
}

// InferJobStatusesFromLog tenta mapear [job] success/failure na saída do act.
func InferJobStatusesFromLog(g WorkflowGraph, log string) WorkflowGraph {
	if strings.TrimSpace(log) == "" {
		return g
	}
	statusBy := map[string]string{}
	reJobLine := regexp.MustCompile(`^\[([^\]]+)\]\s*(.*)$`)
	for _, line := range strings.Split(log, "\n") {
		m := reJobLine.FindStringSubmatch(line)
		jobKey := ""
		rest := line
		if len(m) == 3 {
			jobKey = strings.TrimSpace(m[1])
			rest = m[2]
		}
		low := strings.ToLower(rest)
		st := ""
		switch {
		case strings.Contains(low, "job succeeded") || (strings.Contains(low, "✅") && strings.Contains(low, "success")):
			st = "success"
		case strings.Contains(low, "job failed") || strings.Contains(low, "failure") || strings.Contains(low, "❌"):
			st = "failed"
		case strings.Contains(low, "skipped"):
			st = "skipped"
		case strings.Contains(low, "⭐") || strings.Contains(low, "##[group]"):
			if jobKey != "" {
				if _, ok := statusBy[jobKey]; !ok {
					statusBy[jobKey] = "running"
				}
			}
			continue
		}
		if st == "" {
			continue
		}
		if jobKey != "" {
			statusBy[jobKey] = st
			continue
		}
		for i := range g.Jobs {
			id := g.Jobs[i].ID
			name := g.Jobs[i].Name
			if strings.Contains(line, id) || strings.Contains(line, name) {
				statusBy[id] = st
			}
		}
	}
	if len(statusBy) == 0 {
		return g
	}
	jobs := append([]GraphJob{}, g.Jobs...)
	for i := range jobs {
		if st, ok := statusBy[jobs[i].ID]; ok {
			jobs[i].Status = st
		} else if st, ok := statusBy[jobs[i].Name]; ok {
			jobs[i].Status = st
		}
	}
	g.Jobs = jobs
	return g
}
