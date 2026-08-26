package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/auth"
	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestGitHubCompat_ReleaseAssetUploadAndDownload(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git não está no PATH")
	}
	app, router, adminTok := setupGitApp(t)

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "lab", Name: "Lab"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	seedProjectBranches(t, app.Config.GitDir, "xcorp/lab")

	rec = doJSON(t, router, http.MethodPost, "/api/v3/repos/xcorp/lab/releases", map[string]any{
		"tag_name":         "xvpn-client-v0.1.7",
		"target_commitish": "main",
		"name":             "xvpn-client-v0.1.7",
		"body":             "notes only",
	}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create release: %d %s", rec.Code, rec.Body.String())
	}
	var rel map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &rel); err != nil {
		t.Fatal(err)
	}
	idF, _ := rel["id"].(float64)
	if idF == 0 {
		t.Fatalf("release id: %+v", rel)
	}
	assets, _ := rel["assets"].([]any)
	if len(assets) != 0 {
		t.Fatalf("expected empty assets, got %+v", assets)
	}

	payload := []byte("deb-binary-contents-v017")
	req := httptest.NewRequest(http.MethodPost,
		"/api/v3/repos/xcorp/lab/releases/"+itoa(uint(idF))+"/assets?name=xvpn-client_0.1.7_amd64.deb",
		bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Authorization", "Bearer "+adminTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	var uploaded map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}
	if uploaded["name"] != "xvpn-client_0.1.7_amd64.deb" {
		t.Fatalf("name: %+v", uploaded)
	}
	browserURL, _ := uploaded["browser_download_url"].(string)
	if !strings.Contains(browserURL, "xgit.corp.ihuull.com/api/v3/repos/xcorp/lab/releases/download/") {
		t.Fatalf("browser_download_url: %s", browserURL)
	}
	if !strings.Contains(browserURL, "xvpn-client-v0.1.7") {
		t.Fatalf("browser_download_url missing tag: %s", browserURL)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/v3/repos/xcorp/lab/releases/tags/xvpn-client-v0.1.7", nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get by tag: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rel); err != nil {
		t.Fatal(err)
	}
	assets, _ = rel["assets"].([]any)
	if len(assets) != 1 {
		t.Fatalf("assets after upload: %+v", assets)
	}

	rec = doJSON(t, router, http.MethodGet,
		"/api/v3/repos/xcorp/lab/releases/download/xvpn-client-v0.1.7/xvpn-client_0.1.7_amd64.deb",
		nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("download: %d %s", rec.Code, rec.Body.String())
	}
	if !bytes.Equal(rec.Body.Bytes(), payload) {
		t.Fatalf("download body mismatch: %q", rec.Body.Bytes())
	}

	rec = doJSON(t, router, http.MethodGet,
		"/api/projects/xcorp/lab/releases/xvpn-client-v0.1.7/assets/xvpn-client_0.1.7_amd64.deb/download",
		nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("native download: %d %s", rec.Code, rec.Body.String())
	}
	if !bytes.Equal(rec.Body.Bytes(), payload) {
		t.Fatalf("native download mismatch")
	}
}

func TestDispatchWorkflow_InputsInClaim(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git não está no PATH")
	}
	app, router, adminTok := setupGitApp(t)
	app.Config.WireGuardAllowedSubnet = "10.66.66.0/24"

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "lab", Name: "Lab"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	seedProjectBranches(t, app.Config.GitDir, "xcorp/lab")
	seedDispatchWorkflow(t, app, "xcorp/lab", "release-client")

	token := "runner-token-dispatch-inputs"
	hash, err := auth.HashPassword(token)
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Store.DB.Create(&store.MeshServer{
		BitLaunchID: "ci-dispatch-1", Name: "runner-d", Hostname: "runner-d",
		Role: store.ServerRoleRunner, WgIP: "10.66.66.11", Labels: []string{"runner"},
		RunnerTokenHash: hash, Status: "active",
	}).Error; err != nil {
		t.Fatal(err)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/actions/release-client/dispatch", map[string]any{
		"ref": "main",
		"inputs": map[string]string{
			"tag": "xvpn-client-v0.1.7",
		},
	}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("dispatch: %d %s", rec.Code, rec.Body.String())
	}

	rec = doRunner(t, router, http.MethodGet, "/api/ci/jobs/next", nil, token, "10.66.66.11:9")
	if rec.Code != http.StatusOK {
		t.Fatalf("claim: %d %s", rec.Code, rec.Body.String())
	}
	var claim ciClaimJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &claim); err != nil {
		t.Fatal(err)
	}
	if claim.Inputs["tag"] != "xvpn-client-v0.1.7" {
		t.Fatalf("inputs no claim: %+v", claim.Inputs)
	}
	if claim.Workflow != "release-client" {
		t.Fatalf("workflow: %q", claim.Workflow)
	}
}

func TestMarketplaceYAML_PointsAtXGIT(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	for _, rel := range []string{
		"apps/xvpn-client/marketplace.yaml",
		"apps/xvpn-chat/marketplace.yaml",
	} {
		path := filepath.Join(root, rel)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		body := string(data)
		if strings.Contains(body, "github.com/") {
			t.Fatalf("%s still references github.com", rel)
		}
		if !strings.Contains(body, "xgit.corp.ihuull.com/api/v3/repos/") {
			t.Fatalf("%s missing xgit.corp download URL", rel)
		}
	}
}

func seedDispatchWorkflow(t *testing.T, app *App, slug, name string) {
	t.Helper()
	yaml := "name: " + name + "\non:\n  workflow_dispatch:\n    inputs:\n      tag:\n        type: string\n"
	_, err := forge.CommitFile(app.gitDir(), slug, forge.CommitFileOpts{
		Path:        ".github/workflows/" + name + ".yml",
		Ref:         "main",
		Content:     yaml,
		Message:     "add " + name + " workflow",
		AuthorName:  "t",
		AuthorEmail: "t@t",
	})
	if err != nil {
		t.Fatal(err)
	}
}
