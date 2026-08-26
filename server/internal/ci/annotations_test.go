package ci

import (
	"strings"
	"testing"
)

func TestParseLogAnnotations_WorkflowCommands(t *testing.T) {
	log := `
[server] ⭐ Run go test
::error file=server/foo.go,line=12,col=3::cannot use x
::warning file=a.ts,line=1::deprecated
Process completed with exit code 1
`
	got := ParseLogAnnotations(log)
	if len(got) < 2 {
		t.Fatalf("annotations: %+v", got)
	}
	var errN, warnN int
	for _, a := range got {
		switch a.Level {
		case AnnotationError:
			errN++
		case AnnotationWarning:
			warnN++
		}
	}
	if errN < 1 || warnN < 1 {
		t.Fatalf("expected error+warning: %+v", got)
	}
}

func TestParseLogAnnotations_HashAndPrefixed(t *testing.T) {
	log := `
[changes] ##[warning]Node.js 20 actions are deprecated. Please update.
[web] ::error file=a.ts,line=2::boom
[web] ##[error]Something failed
`
	got := ParseLogAnnotations(log)
	var warnN, errN int
	var hasNode, hasPrefixed bool
	for _, a := range got {
		if a.Level == AnnotationWarning {
			warnN++
			if strings.Contains(a.Message, "Node.js") {
				hasNode = true
			}
		}
		if a.Level == AnnotationError {
			errN++
			if a.Path == "a.ts" && a.JobName == "web" {
				hasPrefixed = true
			}
		}
	}
	if !hasNode || warnN < 1 {
		t.Fatalf("expected ##[warning]: %+v", got)
	}
	if !hasPrefixed || errN < 1 {
		t.Fatalf("expected prefixed ::error: %+v", got)
	}
}

func TestParseWorkflowGraph_NeedsAndConcurrency(t *testing.T) {
	body := `
name: ci
concurrency:
  group: xvpn-${{ github.ref }}
  cancel-in-progress: true
jobs:
  changes:
    runs-on: ubuntu-latest
    steps: [{run: echo}]
  server:
    needs: changes
    runs-on: ubuntu-latest
    steps: [{run: echo}]
  client:
    needs: [changes]
    strategy:
      matrix:
        os: [ubuntu, windows]
    runs-on: ${{ matrix.os }}
    steps: [{run: echo}]
`
	g := ParseWorkflowGraph(body)
	if g.Concurrency == nil || g.Concurrency.Group == "" || !g.Concurrency.CancelInProgress {
		t.Fatalf("concurrency: %+v", g.Concurrency)
	}
	if len(g.Jobs) < 3 {
		t.Fatalf("jobs: %+v", g.Jobs)
	}
	var server *GraphJob
	matrix := 0
	for i := range g.Jobs {
		j := &g.Jobs[i]
		if j.ID == "server" {
			server = j
		}
		if j.Matrix {
			matrix++
		}
	}
	if server == nil || len(server.Needs) != 1 || server.Needs[0] != "changes" {
		t.Fatalf("server needs: %+v", server)
	}
	if matrix < 2 {
		t.Fatalf("expected matrix expansion: %+v", g.Jobs)
	}
}
