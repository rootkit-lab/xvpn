// xvpn-runner executa jobs CI num peer da malha (Fase 42 + 69).
// Não roda no PID do xvpn-server. Só fala com 10.66.66.1:8080 (VPN).
// Workflows GitHub Actions (.github/workflows/*.yml) correm via nektos/act.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func main() {
	base := strings.TrimRight(env("XVPN_CI_URL", "http://10.66.66.1:8080"), "/")
	token := os.Getenv("XVPN_RUNNER_TOKEN")
	if token == "" {
		log.Fatal("XVPN_RUNNER_TOKEN é obrigatório")
	}
	gitHost := strings.TrimRight(env("XVPN_GIT_HOST", "https://xgit.corp.ihuull.com"), "/")
	client := &http.Client{Timeout: 2 * time.Minute}
	log.Printf("xvpn-runner polling %s", base)
	for {
		job, err := claim(client, base, token)
		if err != nil {
			log.Printf("claim: %v", err)
			time.Sleep(5 * time.Second)
			continue
		}
		if job == nil {
			time.Sleep(3 * time.Second)
			continue
		}
		log.Printf("job #%d %s %s workflow=%s", job.Number, job.Slug, job.SHA, job.Workflow)
		status, out, art := runJob(job, token, gitHost)
		_ = putLog(client, base, token, job.ID, out)
		if art != "" {
			_ = putArtifact(client, base, token, job.ID, art)
		}
		if err := finish(client, base, token, job.ID, status, out); err != nil {
			log.Printf("finish: %v", err)
		}
	}
}

type claimJob struct {
	ID            uint              `json:"id"`
	Number        uint              `json:"number"`
	Slug          string            `json:"slug"`
	SHA           string            `json:"sha"`
	Ref           string            `json:"ref"`
	Workflow      string            `json:"workflow"`
	CloneURL      string            `json:"clone_url"`
	WorkflowPath  string            `json:"workflow_path"`
	ActEvent      string            `json:"act_event"`
	PackagesToken string            `json:"packages_token"`
	Secrets       map[string]string `json:"secrets"`
	Variables     map[string]string `json:"variables"`
}

func claim(c *http.Client, base, token string) (*claimJob, error) {
	req, err := http.NewRequest(http.MethodGet, base+"/api/ci/jobs/next", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := c.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNoContent {
		return nil, nil
	}
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return nil, fmt.Errorf("HTTP %d %s", res.StatusCode, bytes.TrimSpace(b))
	}
	var job claimJob
	if err := json.NewDecoder(res.Body).Decode(&job); err != nil {
		return nil, err
	}
	if job.ID == 0 {
		return nil, nil
	}
	return &job, nil
}

func runJob(job *claimJob, token, gitHost string) (status, logText, artifact string) {
	work, err := os.MkdirTemp("", "xvpn-job-")
	if err != nil {
		return "failed", err.Error(), ""
	}
	defer os.RemoveAll(work)
	src := filepath.Join(work, "src")
	clone := job.CloneURL
	if clone == "" {
		clone = gitHost + "/" + job.Slug
	}
	if u, ok := strings.CutPrefix(clone, "https://"); ok {
		clone = "https://runner:" + token + "@" + u
	}
	var buf bytes.Buffer
	cloneArgs := []string{"clone", "--depth", "50"}
	if branch := branchFromRef(job.Ref); branch != "" && strings.HasPrefix(clone, "https://") {
		cloneArgs = append(cloneArgs, "--branch", branch)
	}
	cloneArgs = append(cloneArgs, clone, src)
	if err := runCmd(&buf, work, nil, "git", cloneArgs...); err != nil {
		return "failed", buf.String() + "\n" + err.Error(), ""
	}
	if job.SHA != "" {
		if err := runCmd(&buf, src, nil, "git", "checkout", job.SHA); err != nil {
			// Fallback: shallow fetch do objeto (só funciona se o ref do job estiver correto).
			_ = runCmd(&buf, src, nil, "git", "fetch", "--depth", "50", "origin", job.SHA)
			if err := runCmd(&buf, src, nil, "git", "checkout", job.SHA); err != nil {
				return "failed", buf.String() + "\n" + err.Error(), ""
			}
		}
	}

	wfPath := strings.TrimSpace(job.WorkflowPath)
	extra := map[string]string{
		"XVPN_SHA":      job.SHA,
		"XVPN_WORKFLOW": job.Workflow,
		"GITHUB_SHA":    job.SHA,
		"GITHUB_REF":    job.Ref,
	}
	if job.PackagesToken != "" {
		extra["XVPN_PACKAGES_TOKEN"] = job.PackagesToken
	}
	for key, value := range job.Variables {
		extra[key] = value
	}

	// Legado: repo sem YAML Actions.
	if wfPath == "" || strings.HasSuffix(wfPath, ".sh") || wfPath == ".xvpn-ci.sh" {
		script := filepath.Join(src, ".xvpn-ci.sh")
		if wfPath != "" && strings.HasSuffix(wfPath, ".sh") {
			script = filepath.Join(src, wfPath)
		}
		if _, err := os.Stat(script); err != nil {
			_ = os.WriteFile(script, []byte("#!/bin/sh\necho ok\n"), 0o755)
		}
		fmt.Fprintf(&buf, "+ legacy script=%s\n", script)
		if err := runCmd(&buf, src, extra, "sh", script); err != nil {
			return "failed", buf.String(), packArtifacts(src)
		}
		return "success", buf.String(), packArtifacts(src)
	}

	event := strings.TrimSpace(job.ActEvent)
	if event == "" {
		event = "push"
	}
	actBin := env("XVPN_ACT_BIN", "act")
	if _, err := exec.LookPath(actBin); err != nil {
		return "failed", buf.String() + "\nact não encontrado no PATH do peer (instale nektos/act)\n", ""
	}

	args := []string{
		event,
		"-W", wfPath,
		"--directory", src,
		"-C", src,
		"--actor", "xvpn-runner",
	}
	// act deriva GITHUB_REPOSITORY do remote HTTPS com split ingênuo
	// ("https://host/org/repo" → owner=https:). Sempre forçar org/slug.
	// Não passar --github-instance: isso faz o act clonar actions no forge
	// (ex. googleapis/release-please-action) em vez de github.com.
	if slug := strings.TrimSpace(job.Slug); slug != "" && strings.Contains(slug, "/") {
		args = append(args, "--env", "GITHUB_REPOSITORY="+slug)
		if owner, _, ok := strings.Cut(slug, "/"); ok && owner != "" {
			args = append(args, "--env", "GITHUB_REPOSITORY_OWNER="+owner)
		}
	}
	if job.PackagesToken != "" {
		args = append(args, "--secret", "XVPN_PACKAGES_TOKEN="+job.PackagesToken)
	}
	for _, key := range sortedEnvKeys(job.Secrets) {
		value := job.Secrets[key]
		// JWE do forge como GITHUB_TOKEN faz o act autenticar o clone de
		// actions em github.com e falhar. Preferir XGIT_TOKEN (secret) +
		// GITHUB_TOKEN só como env no container.
		if key == "GITHUB_TOKEN" && looksLikeForgeJWE(value) {
			args = append(args, "--env", "GITHUB_TOKEN="+value)
			args = append(args, "--secret", "XGIT_TOKEN="+value)
			continue
		}
		args = append(args, "--secret", key+"="+value)
	}
	for _, key := range sortedEnvKeys(job.Variables) {
		value := job.Variables[key]
		args = append(args, "--env", key+"="+value)
	}
	fmt.Fprintf(&buf, "+ act %s -W %s\n", event, wfPath)
	if err := runCmd(&buf, src, extra, actBin, args...); err != nil {
		return "failed", buf.String(), packArtifacts(src)
	}
	return "success", buf.String(), packArtifacts(src)
}

func looksLikeForgeJWE(token string) bool {
	// JWE compacto: 5 segmentos. Tokens GitHub (ghp_/github_pat_) não.
	token = strings.TrimSpace(token)
	if token == "" {
		return false
	}
	if strings.HasPrefix(token, "ghp_") || strings.HasPrefix(token, "github_pat_") {
		return false
	}
	return strings.Count(token, ".") == 4
}

func branchFromRef(ref string) string {
	ref = strings.TrimSpace(ref)
	const heads = "refs/heads/"
	if strings.HasPrefix(ref, heads) {
		return strings.TrimSpace(ref[len(heads):])
	}
	return ""
}

func sortedEnvKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func packArtifacts(src string) string {
	dir := filepath.Join(src, "ci-artifacts")
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return ""
	}
	out := filepath.Join(os.TempDir(), fmt.Sprintf("xvpn-art-%d.tar", time.Now().UnixNano()))
	if err := runCmd(io.Discard, src, nil, "tar", "-cf", out, "ci-artifacts"); err != nil {
		return ""
	}
	return out
}

func putLog(c *http.Client, base, token string, id uint, body string) error {
	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/api/ci/jobs/%d/log", base, id), strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	return nil
}

func finish(c *http.Client, base, token string, id uint, status, logText string) error {
	payload, _ := json.Marshal(map[string]string{"status": status, "log": logText})
	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/api/ci/jobs/%d/finish", base, id), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	return nil
}

func putArtifact(c *http.Client, base, token string, id uint, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	defer os.Remove(path)
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	fw, err := w.CreateFormFile("file", filepath.Base(path))
	if err != nil {
		return err
	}
	if _, err := io.Copy(fw, f); err != nil {
		return err
	}
	_ = w.Close()
	req, err := http.NewRequest(http.MethodPost, fmt.Sprintf("%s/api/ci/jobs/%d/artifact", base, id), &body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", w.FormDataContentType())
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	return nil
}

func runCmd(w io.Writer, dir string, extra map[string]string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Stdout = w
	cmd.Stderr = w
	env := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1")
	for k, v := range extra {
		if strings.TrimSpace(k) == "" {
			continue
		}
		env = append(env, k+"="+v)
	}
	cmd.Env = env
	return cmd.Run()
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}
