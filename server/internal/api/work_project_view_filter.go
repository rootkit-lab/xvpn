package api

import (
	"strings"
)

// workItemMatchesFilter applies a v1 GH-style label filter to item label names.
// Syntax: label:name (exact or prefix), optional "-label:name" negation, " OR " disjunction.
func workItemMatchesFilter(labelNames []string, filter string) bool {
	filter = strings.TrimSpace(filter)
	if filter == "" {
		return true
	}
	for _, part := range strings.Split(filter, " OR ") {
		if workFilterClauseMatches(labelNames, part) {
			return true
		}
	}
	return false
}

func workFilterClauseMatches(labelNames []string, clause string) bool {
	clause = strings.TrimSpace(clause)
	if clause == "" {
		return false
	}
	neg := false
	if strings.HasPrefix(clause, "-") {
		neg = true
		clause = strings.TrimSpace(clause[1:])
	}
	if !strings.HasPrefix(strings.ToLower(clause), "label:") {
		return false
	}
	want := strings.TrimSpace(clause[6:])
	matched := workLabelMatches(want, labelNames)
	if neg {
		return !matched
	}
	return matched
}

func workLabelMatches(want string, labels []string) bool {
	want = strings.ToLower(strings.TrimSpace(want))
	if want == "" {
		return false
	}
	for _, lb := range labels {
		lbLower := strings.ToLower(strings.TrimSpace(lb))
		if lbLower == want {
			return true
		}
		if !strings.Contains(want, "/") && strings.HasPrefix(lbLower, want+"/") {
			return true
		}
	}
	return false
}
