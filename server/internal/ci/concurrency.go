package ci

import "strings"

// ResolveConcurrencyGroup substitui expressões GitHub Actions usadas em
// concurrency.group (subset suportado pelo XGIT).
func ResolveConcurrencyGroup(expr, ref, workflow string) string {
	s := strings.TrimSpace(expr)
	if s == "" {
		return ""
	}
	ref = strings.TrimSpace(ref)
	workflow = strings.TrimSpace(workflow)
	branch := strings.TrimPrefix(ref, "refs/heads/")
	repl := map[string]string{
		"${{ github.ref }}":      ref,
		"${{github.ref}}":        ref,
		"${{ github.ref_name }}": branch,
		"${{github.ref_name}}":   branch,
		"${{ github.workflow }}": workflow,
		"${{github.workflow}}":   workflow,
	}
	for k, v := range repl {
		s = strings.ReplaceAll(s, k, v)
	}
	return strings.TrimSpace(s)
}

// ConcurrencyPolicy lê cancel-in-progress e group resolvido do YAML.
func ConcurrencyPolicy(body, ref, workflow string) (group string, cancelInProgress bool) {
	g := ParseWorkflowGraph(body)
	if g.Concurrency == nil {
		return "", false
	}
	cancelInProgress = g.Concurrency.CancelInProgress
	group = ResolveConcurrencyGroup(g.Concurrency.Group, ref, workflow)
	if group == "" && cancelInProgress {
		// Fallback: um run activo por workflow+ref.
		group = workflow + "@" + ref
	}
	return group, cancelInProgress
}
