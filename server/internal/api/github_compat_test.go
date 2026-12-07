package api

import (
	"encoding/json"
	"net/http"
	"os/exec"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestGitHubCompat_GetRepoAndPulls(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git não está no PATH")
	}
	app, router, adminTok := setupGitApp(t)

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "lab", Name: "Lab"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	seedProjectBranches(t, app.Config.GitDir, "xcorp/lab")

	rec = doJSON(t, router, http.MethodGet, "/api/v3/user", nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get user: %d %s", rec.Code, rec.Body.String())
	}
	var me map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	if me["login"] == nil || me["login"] == "" {
		t.Fatalf("login: %v", me["login"])
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v3/repos/xcorp/lab/git/trees/main?recursive=1", nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get tree: %d %s", rec.Code, rec.Body.String())
	}
	var treeResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &treeResp); err != nil {
		t.Fatal(err)
	}
	tree, _ := treeResp["tree"].([]any)
	if len(tree) == 0 {
		t.Fatal("expected tree entries")
	}

	var firstBlobSHA string
	for _, item := range tree {
		m, _ := item.(map[string]any)
		if m["type"] == "blob" {
			firstBlobSHA, _ = m["sha"].(string)
			break
		}
	}
	if firstBlobSHA == "" {
		t.Fatal("expected a blob in tree")
	}
	rec = doJSON(t, router, http.MethodGet, "/api/v3/repos/xcorp/lab/git/blobs/"+firstBlobSHA, nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get blob: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v3/repos/xcorp/lab", nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get repo: %d %s", rec.Code, rec.Body.String())
	}
	var repo map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &repo); err != nil {
		t.Fatal(err)
	}
	if repo["full_name"] != "xcorp/lab" {
		t.Fatalf("full_name: %v", repo["full_name"])
	}
	if repo["default_branch"] != "main" {
		t.Fatalf("default_branch: %v", repo["default_branch"])
	}

	rec = doJSON(t, router, http.MethodPatch, "/api/v3/repos/xcorp/lab", map[string]string{"default_branch": "feat"}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch default_branch: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &repo); err != nil {
		t.Fatal(err)
	}
	if repo["default_branch"] != "feat" {
		t.Fatalf("after patch: %v", repo["default_branch"])
	}
	var proj store.Project
	if err := app.Store.DB.Where("slug = ?", "lab").First(&proj).Error; err != nil {
		t.Fatal(err)
	}
	if proj.DefaultBranch != "feat" {
		t.Fatalf("persisted: %q", proj.DefaultBranch)
	}

	rec = doJSON(t, router, http.MethodGet, "/repos/xcorp/lab", nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get repo alias: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v3/repos/xcorp/lab/pulls", map[string]any{
		"title": "release: bump",
		"head":  "feat",
		"base":  "main",
		"body":  "changelog",
	}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create pull: %d %s", rec.Code, rec.Body.String())
	}
	var pr map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &pr); err != nil {
		t.Fatal(err)
	}
	if pr["number"] != float64(1) || pr["state"] != "open" {
		t.Fatalf("pr: %+v", pr)
	}
	head, _ := pr["head"].(map[string]any)
	base, _ := pr["base"].(map[string]any)
	if head["ref"] != "feat" || base["ref"] != "main" {
		t.Fatalf("head/base: head=%v base=%v", head, base)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v3/repos/xcorp/lab/pulls?state=open", nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list pulls: %d %s", rec.Code, rec.Body.String())
	}
	var listed []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || listed[0]["title"] != "release: bump" {
		t.Fatalf("listed: %+v", listed)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/v3/repos/xcorp/lab/issues/1/labels", map[string]any{
		"labels": []string{"autorelease: pending"},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("labels: %d %s", rec.Code, rec.Body.String())
	}
	var labelResp []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &labelResp); err != nil {
		t.Fatal(err)
	}
	if len(labelResp) != 1 || labelResp[0]["name"] != "autorelease: pending" {
		t.Fatalf("labels resp: %+v", labelResp)
	}

	proj, found := app.findProject("xcorp", "lab")
	if !found {
		t.Fatal("project not found")
	}
	var mr store.MergeRequest
	if err := app.Store.DB.Where("project_id = ? AND number = ?", proj.ID, 1).First(&mr).Error; err != nil {
		t.Fatal(err)
	}
	foundLabel := false
	for _, l := range mr.Labels {
		if l == "autorelease: pending" {
			foundLabel = true
			break
		}
	}
	if !foundLabel {
		t.Fatalf("mr labels: %+v", mr.Labels)
	}
	_ = store.MROpen // keep store import if Labels empty type-check
}
