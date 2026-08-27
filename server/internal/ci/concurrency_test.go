package ci

import "testing"

func TestResolveConcurrencyGroup(t *testing.T) {
	got := ResolveConcurrencyGroup("ci-${{ github.ref }}", "refs/heads/main", "ci")
	if got != "ci-refs/heads/main" {
		t.Fatalf("got %q", got)
	}
	got = ResolveConcurrencyGroup("${{ github.workflow }}-${{ github.ref_name }}", "refs/heads/feat/x", "release-please")
	if got != "release-please-feat/x" {
		t.Fatalf("got %q", got)
	}
}

func TestConcurrencyPolicy(t *testing.T) {
	body := `name: ci
concurrency:
  group: ci-${{ github.ref }}
  cancel-in-progress: true
jobs:
  test:
    runs-on: ubuntu-latest
`
	group, cancel := ConcurrencyPolicy(body, "refs/heads/main", "ci")
	if !cancel || group != "ci-refs/heads/main" {
		t.Fatalf("group=%q cancel=%v", group, cancel)
	}
}
