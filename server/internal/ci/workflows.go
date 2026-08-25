// Package ci descobre e casa workflows estilo GitHub Actions (Fase 69).
// Execução no peer = nektos/act sobre o YAML — sem .sh paralelo.
package ci

import (
	"path"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
)

const (
	TriggerPush     = "push"
	TriggerMR       = "mr"
	TriggerTag      = "tag"
	TriggerDispatch = "dispatch"

	LegacyScript = ".xvpn-ci.sh"
	GitHubDir    = ".github/workflows"
)

// Workflow é um pipeline descoberto no tree do SHA.
type Workflow struct {
	Name       string
	Path       string // .github/workflows/ci.yml
	OnPush     bool
	OnPR       bool
	OnTag      bool
	OnDispatch bool
	Branches   []string
	Tags       []string
	Paths      []string
}

// Discover lista `.github/workflows/*.{yml,yaml}` no SHA.
// Sem YAML → legado `.xvpn-ci.sh` (só repos antigos).
func Discover(root, repo, sha string) ([]Workflow, error) {
	sha = strings.TrimSpace(sha)
	if root == "" || repo == "" || sha == "" || forge.IsZeroOID(sha) {
		return nil, nil
	}
	byName := map[string]Workflow{}
	files, err := forge.ListTreeFiles(root, repo, sha, GitHubDir)
	if err == nil {
		for _, rel := range files {
			full := path.Join(GitHubDir, rel)
			if !isWorkflowFile(full) {
				continue
			}
			body, _, err := forge.ReadBlob(root, repo, sha, full)
			if err != nil {
				continue
			}
			wf, ok := ParseWorkflow(full, body)
			if !ok {
				continue
			}
			byName[wf.Name] = wf
		}
	}
	out := make([]Workflow, 0, len(byName))
	for _, wf := range byName {
		out = append(out, wf)
	}
	if len(out) == 0 {
		// Legacy só quando não há nenhum YAML Actions.
		if _, _, err := forge.ReadBlob(root, repo, sha, LegacyScript); err == nil {
			out = append(out, Workflow{
				Name:   "ci",
				Path:   LegacyScript,
				OnPush: true,
				OnPR:   true,
			})
		}
	}
	return out, nil
}

// Matching filtra workflows cujo on: casa com o evento.
func Matching(all []Workflow, trigger, ref string) []Workflow {
	var out []Workflow
	for _, wf := range all {
		if Matches(wf, trigger, ref) {
			out = append(out, wf)
		}
	}
	return out
}

// Matches indica se o workflow deve enfileirar neste evento.
func Matches(wf Workflow, trigger, ref string) bool {
	ref = strings.TrimSpace(ref)
	branch := strings.TrimPrefix(ref, "refs/heads/")
	tag := strings.TrimPrefix(ref, "refs/tags/")
	switch trigger {
	case TriggerPush:
		if strings.HasPrefix(ref, "refs/tags/") {
			return wf.OnTag && matchGlobList(wf.Tags, tag)
		}
		if !wf.OnPush || !strings.HasPrefix(ref, "refs/heads/") {
			return false
		}
		return matchGlobList(wf.Branches, branch)
	case TriggerMR:
		return wf.OnPR
	case TriggerTag:
		return wf.OnTag && matchGlobList(wf.Tags, tag)
	case TriggerDispatch:
		return wf.OnDispatch
	default:
		return false
	}
}

// ResolveWorkflowPath devolve o YAML (ou legado .sh) do workflow no SHA.
func ResolveWorkflowPath(root, repo, sha, workflowName string) string {
	name := strings.TrimSpace(workflowName)
	if name == "" {
		name = "ci"
	}
	all, err := Discover(root, repo, sha)
	if err == nil {
		for _, wf := range all {
			if wf.Name == name && !strings.HasSuffix(wf.Path, ".sh") {
				return wf.Path
			}
		}
		for _, wf := range all {
			if wf.Name == name {
				return wf.Path
			}
		}
	}
	for _, ext := range []string{".yml", ".yaml"} {
		p := path.Join(GitHubDir, name+ext)
		if _, _, err := forge.ReadBlob(root, repo, sha, p); err == nil {
			return p
		}
	}
	// Só cai no legado se não houver YAML Actions no tree.
	if name == "ci" {
		if _, _, err := forge.ReadBlob(root, repo, sha, LegacyScript); err == nil {
			return LegacyScript
		}
	}
	return ""
}

// ActEvent mapeia o trigger do forge para o evento do act.
func ActEvent(trigger string) string {
	if trigger == TriggerMR {
		return "pull_request"
	}
	if trigger == TriggerDispatch {
		return "workflow_dispatch"
	}
	return "push"
}

func isWorkflowFile(p string) bool {
	base := path.Base(p)
	if strings.HasPrefix(base, ".") {
		return false
	}
	return strings.HasSuffix(base, ".yml") || strings.HasSuffix(base, ".yaml")
}

type workflowDoc struct {
	Name string `yaml:"name"`
	On   any    `yaml:"on"`
}

// ParseWorkflow interpreta o subset de YAML usado no monorepo.
func ParseWorkflow(filePath, body string) (Workflow, bool) {
	var doc workflowDoc
	if err := yaml.Unmarshal([]byte(body), &doc); err != nil {
		return Workflow{}, false
	}
	name := strings.TrimSpace(doc.Name)
	if name == "" {
		base := path.Base(filePath)
		name = strings.TrimSuffix(strings.TrimSuffix(base, ".yml"), ".yaml")
	}
	wf := Workflow{Name: name, Path: filePath}
	parseOn(&wf, doc.On)
	if !wf.OnPush && !wf.OnPR && !wf.OnTag && !wf.OnDispatch {
		wf.OnPush = true
		wf.OnPR = true
	}
	return wf, true
}

func parseOn(wf *Workflow, on any) {
	switch v := on.(type) {
	case string:
		markEvent(wf, v)
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				markEvent(wf, s)
			}
		}
	case map[string]any:
		for key, raw := range v {
			switch strings.ToLower(strings.TrimSpace(key)) {
			case "push":
				branches, paths, tags := parseFilter(raw)
				wf.Paths = paths
				hasBranches := len(branches) > 0
				hasTags := len(tags) > 0
				if hasTags {
					wf.OnTag = true
					wf.Tags = tags
				}
				if hasBranches || !hasTags {
					wf.OnPush = true
					wf.Branches = branches
				}
			case "pull_request", "pull_request_target":
				wf.OnPR = true
			case "workflow_dispatch":
				wf.OnDispatch = true
			case "release":
				wf.OnTag = true
			}
		}
	}
}

func markEvent(wf *Workflow, ev string) {
	switch strings.ToLower(strings.TrimSpace(ev)) {
	case "push":
		wf.OnPush = true
	case "pull_request", "pull_request_target":
		wf.OnPR = true
	case "workflow_dispatch":
		wf.OnDispatch = true
	case "release":
		wf.OnTag = true
	}
}

func parseFilter(raw any) (branches, paths, tags []string) {
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, nil, nil
	}
	return stringList(m["branches"]), stringList(m["paths"]), stringList(m["tags"])
}

func stringList(v any) []string {
	switch t := v.(type) {
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return nil
		}
		return []string{s}
	case []any:
		var out []string
		for _, item := range t {
			if s, ok := item.(string); ok {
				s = strings.TrimSpace(s)
				if s != "" {
					out = append(out, s)
				}
			}
		}
		return out
	default:
		return nil
	}
}

func matchGlobList(patterns []string, value string) bool {
	if len(patterns) == 0 {
		return true
	}
	value = strings.TrimSpace(value)
	for _, p := range patterns {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if ok, _ := path.Match(p, value); ok {
			return true
		}
		if p == value {
			return true
		}
	}
	return false
}
