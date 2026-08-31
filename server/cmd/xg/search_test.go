package main

import (
	"testing"
)

func TestCompactIssue(t *testing.T) {
	it := map[string]any{
		"number": float64(12),
		"title":  "feat: MCP",
		"body":   string(make([]byte, 500)),
		"status": "open",
	}
	out := compactIssue(it)
	if out["body_preview"] == nil {
		t.Fatal("expected body_preview")
	}
	prev, ok := out["body_preview"].(string)
	if !ok || len(prev) < 400 {
		t.Fatalf("preview too short: %q", prev)
	}
}

func TestWikiSnippet(t *testing.T) {
	content := "alpha beta gamma MCP tools delta"
	s := wikiSnippet(content, "MCP", 40)
	if s == "" || !contains(s, "MCP") {
		t.Fatalf("snippet %q", s)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
