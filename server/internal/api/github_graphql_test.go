package api

import (
	"encoding/json"
	"net/http"
	"os/exec"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

const gqlPullRequestsSince = `query pullRequestsSince($owner: String!, $repo: String!, $num: Int!, $maxFilesChanged: Int, $targetBranch: String!, $cursor: String) {
  repository(owner: $owner, name: $repo) {
    ref(qualifiedName: $targetBranch) {
      target {
        ... on Commit {
          history(first: $num, after: $cursor) {
            nodes {
              associatedPullRequests(first: 10) {
                nodes {
                  number
                  title
                  baseRefName
                  headRefName
                  labels(first: 10) { nodes { name } }
                  body
                  state
                  merged
                  mergeCommit { oid }
                  files(first: $maxFilesChanged) {
                    nodes { path }
                    pageInfo { endCursor hasNextPage }
                  }
                }
              }
              sha: oid
              message
              author { name email user { login } }
            }
            pageInfo { hasNextPage endCursor }
          }
        }
      }
    }
  }
}`

const gqlMergedPullRequests = `query mergedPullRequests($owner: String!, $repo: String!, $num: Int!, $maxFilesChanged: Int, $targetBranch: String!, $states: [PullRequestState!], $cursor: String) {
  repository(owner: $owner, name: $repo) {
    pullRequests(first: $num, after: $cursor, baseRefName: $targetBranch, states: $states, orderBy: {field: CREATED_AT, direction: DESC}) {
      nodes {
        number
        title
        baseRefName
        headRefName
        labels(first: 10) { nodes { name } }
        body
        state
        merged
        mergeCommit { oid }
        files(first: $maxFilesChanged) {
          nodes { path }
          pageInfo { endCursor hasNextPage }
        }
      }
      pageInfo { endCursor hasNextPage }
    }
  }
}`

const gqlReleases = `query releases($owner: String!, $repo: String!, $num: Int!, $cursor: String) {
  repository(owner: $owner, name: $repo) {
    releases(first: $num, after: $cursor, orderBy: {field: CREATED_AT, direction: DESC}) {
      nodes {
        name
        tag { name }
        tagCommit { oid }
        url
        description
        isDraft
      }
      pageInfo { endCursor hasNextPage }
    }
  }
}`

func TestGitHubGraphQL_ReleasePleaseSubset(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git não está no PATH")
	}
	app, router, adminTok := setupGitApp(t)

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "lab", Name: "Lab"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	seedProjectBranches(t, app.Config.GitDir, "xcorp/lab")

	// defaultBranchRef
	rec = doJSON(t, router, http.MethodPost, "/api/graphql", map[string]any{
		"query": `query { repository(owner: "xcorp", name: "lab") { defaultBranchRef { name } } }`,
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("defaultBranch: %d %s", rec.Code, rec.Body.String())
	}
	var shell map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &shell); err != nil {
		t.Fatal(err)
	}
	repo := digMap(shell, "data", "repository")
	def := digMap(repo, "defaultBranchRef")
	if def["name"] != "main" {
		t.Fatalf("defaultBranchRef: %+v", def)
	}

	// alias /graphql
	rec = doJSON(t, router, http.MethodPost, "/graphql", map[string]any{
		"query": `query { repository(owner: "xcorp", name: "lab") { defaultBranchRef { name } } }`,
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("alias graphql: %d %s", rec.Code, rec.Body.String())
	}

	// open PR then merge
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/merge-requests", createMRRequest{
		Title: "feat: bump", Description: "body", SourceBranch: "feat", TargetBranch: "main",
	}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create mr: %d %s", rec.Code, rec.Body.String())
	}
	proj, _ := app.findProject("xcorp", "lab")
	var mr store.MergeRequest
	if err := app.Store.DB.Where("project_id = ? AND number = ?", proj.ID, 1).First(&mr).Error; err != nil {
		t.Fatal(err)
	}
	mr.Labels = []string{"autorelease: pending"}
	_ = app.Store.DB.Model(&mr).Select("Labels").Updates(&mr)

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/merge-requests/1/merge", nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("merge: %d %s", rec.Code, rec.Body.String())
	}

	// history + associatedPullRequests
	rec = doJSON(t, router, http.MethodPost, "/api/graphql", map[string]any{
		"query": gqlPullRequestsSince,
		"variables": map[string]any{
			"owner": "xcorp", "repo": "lab", "num": 10,
			"maxFilesChanged": 64, "targetBranch": "main", "cursor": nil,
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("history: %d %s", rec.Code, rec.Body.String())
	}
	var hist map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &hist); err != nil {
		t.Fatal(err)
	}
	nodes := digSlice(digMap(digMap(digMap(digMap(hist, "data", "repository"), "ref"), "target"), "history"), "nodes")
	if len(nodes) == 0 {
		t.Fatalf("expected commits: %s", rec.Body.String())
	}
	foundAssoc := false
	for _, n := range nodes {
		msg, _ := n["message"].(string)
		prs := digSlice(digMap(n, "associatedPullRequests"), "nodes")
		if len(prs) > 0 {
			foundAssoc = true
			pr := prs[0]
			if pr["number"] != float64(1) {
				t.Fatalf("assoc pr number: %+v", pr)
			}
			if pr["title"] != "feat: bump" {
				t.Fatalf("assoc title: %+v", pr)
			}
			mc := digMap(pr, "mergeCommit")
			if mc["oid"] == nil || mc["oid"] == "" {
				t.Fatalf("mergeCommit missing: %+v msg=%q", pr, msg)
			}
			if pr["merged"] != true {
				t.Fatalf("expected merged=true on assoc PR: %+v", pr)
			}
			if pr["state"] != "MERGED" {
				t.Fatalf("expected state=MERGED on assoc PR: %+v", pr)
			}
			break
		}
	}
	if !foundAssoc {
		t.Fatalf("no associatedPullRequests in history: %s", rec.Body.String())
	}

	// mergedPullRequests
	rec = doJSON(t, router, http.MethodPost, "/api/graphql", map[string]any{
		"query": gqlMergedPullRequests,
		"variables": map[string]any{
			"owner": "xcorp", "repo": "lab", "num": 25,
			"maxFilesChanged": 64, "targetBranch": "main", "states": "MERGED", "cursor": nil,
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("pullRequests: %d %s", rec.Code, rec.Body.String())
	}
	var prsResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &prsResp); err != nil {
		t.Fatal(err)
	}
	prNodes := digSlice(digMap(digMap(prsResp, "data", "repository"), "pullRequests"), "nodes")
	if len(prNodes) != 1 {
		t.Fatalf("merged prs: %+v body=%s", prNodes, rec.Body.String())
	}
	if prNodes[0]["number"] != float64(1) {
		t.Fatalf("pr node: %+v", prNodes[0])
	}
	if prNodes[0]["merged"] != true {
		t.Fatalf("expected merged=true: %+v", prNodes[0])
	}
	if prNodes[0]["state"] != "MERGED" {
		t.Fatalf("expected state=MERGED: %+v", prNodes[0])
	}
	files := digSlice(digMap(prNodes[0], "files"), "nodes")
	if len(files) == 0 {
		t.Fatalf("expected files on merged PR: %+v", prNodes[0])
	}

	// tag → releases
	repoDir, err := forge.RepoPath(app.Config.GitDir, "xcorp/lab")
	if err != nil {
		t.Fatal(err)
	}
	sha, err := exec.Command("git", "--git-dir="+repoDir, "rev-parse", "main").Output()
	if err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/v3/repos/xcorp/lab/git/tags", map[string]any{
		"tag": "v0.0.1", "message": "first", "object": stringsTrim(sha), "type": "commit",
	}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create tag: %d %s", rec.Code, rec.Body.String())
	}
	rec = doJSON(t, router, http.MethodPost, "/api/graphql", map[string]any{
		"query": gqlReleases,
		"variables": map[string]any{
			"owner": "xcorp", "repo": "lab", "num": 25, "cursor": nil,
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("releases: %d %s", rec.Code, rec.Body.String())
	}
	var rel map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rel); err != nil {
		t.Fatal(err)
	}
	relNodes := digSlice(digMap(digMap(rel, "data", "repository"), "releases"), "nodes")
	if len(relNodes) < 1 {
		t.Fatalf("releases empty: %s", rec.Body.String())
	}
	tag := digMap(relNodes[0], "tag")
	if tag["name"] != "v0.0.1" {
		t.Fatalf("tag: %+v", relNodes[0])
	}
	tc := digMap(relNodes[0], "tagCommit")
	if tc["oid"] == nil || tc["oid"] == "" {
		t.Fatalf("tagCommit: %+v", relNodes[0])
	}
}

func digMap(m map[string]any, keys ...string) map[string]any {
	cur := m
	for _, k := range keys {
		if cur == nil {
			return nil
		}
		next, _ := cur[k].(map[string]any)
		cur = next
	}
	return cur
}

func digSlice(m map[string]any, key string) []map[string]any {
	if m == nil {
		return nil
	}
	raw, ok := m[key].([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(raw))
	for _, x := range raw {
		if mm, ok := x.(map[string]any); ok {
			out = append(out, mm)
		}
	}
	return out
}

func stringsTrim(b []byte) string {
	s := string(b)
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}
