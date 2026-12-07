package forge

import "testing"

func TestLinkedIssueNumbers(t *testing.T) {
	got := LinkedIssueNumbers("Fixes #12 and closes #3\nAlso resolves #12")
	if len(got) != 2 || got[0] != 12 || got[1] != 3 {
		t.Fatalf("unexpected: %v", got)
	}
	if len(LinkedIssueNumbers("")) != 0 {
		t.Fatal("expected empty")
	}
}
