package ci

import (
	"testing"
)

func TestParseWorkflowPushMainAndPR(t *testing.T) {
	body := `
name: ci
on:
  push:
    branches:
      - main
  pull_request:
`
	wf, ok := ParseWorkflow(".github/workflows/ci.yml", body)
	if !ok {
		t.Fatal("parse")
	}
	if wf.Name != "ci" || !wf.OnPush || !wf.OnPR {
		t.Fatalf("%+v", wf)
	}
	if !Matches(wf, TriggerPush, "refs/heads/main") {
		t.Fatal("main should match")
	}
	if Matches(wf, TriggerPush, "refs/heads/feat") {
		t.Fatal("feat should not match")
	}
	if !Matches(wf, TriggerMR, "refs/heads/feat") {
		t.Fatal("PR should match")
	}
}

func TestParseWorkflowMarketplacePaths(t *testing.T) {
	body := `
name: marketplace-sync
on:
  push:
    branches: [main]
    paths:
      - "apps/**/marketplace.yaml"
  workflow_dispatch:
`
	wf, ok := ParseWorkflow(".github/workflows/marketplace-sync.yml", body)
	if !ok || wf.Name != "marketplace-sync" || !wf.OnDispatch {
		t.Fatalf("%+v ok=%v", wf, ok)
	}
	if len(wf.Paths) != 1 {
		t.Fatalf("paths: %v", wf.Paths)
	}
	if !Matches(wf, TriggerPush, "refs/heads/main") {
		t.Fatal("push main")
	}
}

func TestParseWorkflowReleaseTags(t *testing.T) {
	body := `
name: release-client
on:
  push:
    tags:
      - "xvpn-client-v*"
`
	wf, ok := ParseWorkflow(".github/workflows/release-client.yml", body)
	if !ok {
		t.Fatal("parse")
	}
	// tags under push → OnTag
	if !wf.OnTag {
		t.Fatalf("expected OnTag: %+v", wf)
	}
	if !Matches(wf, TriggerPush, "refs/tags/xvpn-client-v0.1.8") {
		t.Fatal("tag should match via push+tags")
	}
	if Matches(wf, TriggerPush, "refs/heads/main") {
		t.Fatal("branch push should not match tag-only filter")
	}
}

func TestParseOnListForm(t *testing.T) {
	wf, ok := ParseWorkflow("w.yml", "name: x\non: [push, pull_request]\n")
	if !ok || !wf.OnPush || !wf.OnPR {
		t.Fatalf("%+v", wf)
	}
}

func TestMatchingFilters(t *testing.T) {
	all := []Workflow{
		{Name: "ci", OnPush: true, OnPR: true},
		{Name: "sync", OnPush: true, Branches: []string{"main"}},
		{Name: "notify", OnDispatch: true},
	}
	got := Matching(all, TriggerPush, "refs/heads/main")
	if len(got) != 2 {
		t.Fatalf("got %d: %+v", len(got), got)
	}
	got = Matching(all, TriggerMR, "refs/heads/x")
	if len(got) != 1 || got[0].Name != "ci" {
		t.Fatalf("%+v", got)
	}
}
