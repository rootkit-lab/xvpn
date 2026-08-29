// xvpn-runner executa jobs CI num peer da malha (Fase 42 + 69).
// Não roda no PID do xvpn-server. Só fala com 10.66.66.1:8080 (VPN).
// Workflows GitHub Actions (.github/workflows/*.yml) correm via nektos/act.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

func main() {
	base := strings.TrimRight(env("XVPN_CI_URL", "http://10.66.66.1:8080"), "/")
	token := os.Getenv("XVPN_RUNNER_TOKEN")
	if token == "" {
		log.Fatal("XVPN_RUNNER_TOKEN é obrigatório")
	}
	gitHost := strings.TrimRight(env("XVPN_GIT_HOST", "https://xgit.corp.ihuull.com"), "/")
	workers := runnerWorkers()
	client := &http.Client{Timeout: 2 * time.Minute}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := reconcileStartup(client, base, token); err != nil {
		log.Printf("startup reconcile: %v", err)
	}

	state := newRunnerState()
	log.Printf("xvpn-runner polling %s workers=%d", base, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			workerLoop(ctx, workerID, client, base, token, gitHost, state)
		}(i + 1)
	}

	<-ctx.Done()
	log.Printf("shutdown: a aguardar workers activos…")
	state.shutdownAll()
	wg.Wait()
	log.Printf("xvpn-runner encerrado")
}

type runnerState struct {
	mu       sync.Mutex
	shutdown bool
	active   map[uint]*jobHandle
}

type jobHandle struct {
	cancel context.CancelFunc
	cmd    *exec.Cmd
}

func newRunnerState() *runnerState {
	return &runnerState{active: make(map[uint]*jobHandle)}
}

func (s *runnerState) register(id uint, h *jobHandle) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active[id] = h
}

func (s *runnerState) unregister(id uint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.active, id)
}

func (s *runnerState) shuttingDown() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.shutdown
}

func (s *runnerState) shutdownAll() {
	s.mu.Lock()
	s.shutdown = true
	handles := make([]*jobHandle, 0, len(s.active))
	for _, h := range s.active {
		handles = append(handles, h)
	}
	s.mu.Unlock()
	for _, h := range handles {
		if h.cancel != nil {
			h.cancel()
		}
		if h.cmd != nil && h.cmd.Process != nil {
			_ = h.cmd.Process.Kill()
		}
	}
}

func workerLoop(ctx context.Context, workerID int, client *http.Client, base, token, gitHost string, state *runnerState) {
	for {
		if ctx.Err() != nil || state.shuttingDown() {
			return
		}
		job, err := claim(client, base, token)
		if err != nil {
			log.Printf("worker %d claim: %v", workerID, err)
			if !sleepCtx(ctx, 5*time.Second) {
				return
			}
			continue
		}
		if job == nil {
			if !sleepCtx(ctx, 3*time.Second) {
				return
			}
			continue
		}
		if ctx.Err() != nil || state.shuttingDown() {
			_ = finish(client, base, token, job.ID, "failed", "runner shutdown before job start")
			return
		}
		log.Printf("worker %d job #%d %s %s workflow=%s", workerID, job.Number, job.Slug, job.SHA, job.Workflow)
		jobCtx, jobCancel := context.WithCancel(ctx)
		handle := &jobHandle{cancel: jobCancel}
		state.register(job.ID, handle)
		live := newLiveLog(client, base, token, job.ID)
		status, art := runJob(jobCtx, job, token, gitHost, live, handle)
		state.unregister(job.ID)
		out := live.Close()
		_ = putLog(client, base, token, job.ID, out, false)
		if art != "" {
			_ = putArtifact(client, base, token, job.ID, art)
		}
		if ctx.Err() != nil && status == "success" {
			status = "failed"
			out += "\nrunner shutdown during job\n"
		}
		if err := finish(client, base, token, job.ID, status, out); err != nil {
			log.Printf("worker %d finish: %v", workerID, err)
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

func reconcileStartup(c *http.Client, base, token string) error {
	req, err := http.NewRequest(http.MethodPost, base+"/api/ci/runners/reconcile", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("HTTP %d %s", res.StatusCode, bytes.TrimSpace(b))
	}
	var out struct {
		Reconciled int `json:"reconciled"`
	}
	if err := json.NewDecoder(res.Body).Decode(&out); err == nil && out.Reconciled > 0 {
		log.Printf("startup reconcile: %d job(s) órfão(s) marcados failed", out.Reconciled)
	}
	return nil
}

func runnerWorkers() int {
	raw := strings.TrimSpace(os.Getenv("XVPN_RUNNER_WORKERS"))
	if raw == "" {
		return 1
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		log.Printf("XVPN_RUNNER_WORKERS=%q inválido; usando 1", raw)
		return 1
	}
	if n > 8 {
		log.Printf("XVPN_RUNNER_WORKERS=%d acima do teto 8; usando 8", n)
		return 8
	}
	return n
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
	Inputs        map[string]string `json:"inputs"`
	ActPlatforms  []string          `json:"act_platforms"`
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

func runJob(ctx context.Context, job *claimJob, token, gitHost string, out io.Writer, handle *jobHandle) (status, artifact string) {
	work, err := os.MkdirTemp("", "xvpn-job-")
	if err != nil {
		fmt.Fprintln(out, err.Error())
		return "failed", ""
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
	cloneArgs := []string{"clone", "--depth", "50"}
	if branch := branchFromRef(job.Ref); branch != "" {
		cloneArgs = append(cloneArgs, "--branch", branch)
	}
	cloneArgs = append(cloneArgs, clone, src)
	if err := runCmd(ctx, out, work, nil, handle, "git", cloneArgs...); err != nil {
		fmt.Fprintln(out, err.Error())
		return "failed", ""
	}
	ref := job.Ref
	sha := job.SHA
	if job.SHA != "" {
		if err := runCmd(ctx, out, src, nil, handle, "git", "checkout", job.SHA); err != nil {
			_ = runCmd(ctx, out, src, nil, handle, "git", "fetch", "--depth", "50", "origin", job.SHA)
			if err := runCmd(ctx, out, src, nil, handle, "git", "checkout", job.SHA); err != nil {
				fmt.Fprintln(out, err.Error())
				return "failed", ""
			}
		}
	}
	tag := dispatchTag(job.Inputs)
	if tag != "" {
		fmt.Fprintf(out, "+ overlay app from dispatch tag %s\n", tag)
		if err := overlayAppFromTag(work, src, clone, tag, out); err != nil {
			fmt.Fprintln(out, err.Error())
			return "failed", ""
		}
		ref = "refs/tags/" + tag
	}

	wfPath := strings.TrimSpace(job.WorkflowPath)
	extra := map[string]string{
		"XVPN_SHA":      sha,
		"XVPN_WORKFLOW": job.Workflow,
		"GITHUB_SHA":    sha,
		"GITHUB_REF":    ref,
	}
	if job.PackagesToken != "" {
		extra["XVPN_PACKAGES_TOKEN"] = job.PackagesToken
	}
	for key, value := range job.Variables {
		extra[key] = value
	}

	if wfPath == "" || strings.HasSuffix(wfPath, ".sh") || wfPath == ".xvpn-ci.sh" {
		script := filepath.Join(src, ".xvpn-ci.sh")
		if wfPath != "" && strings.HasSuffix(wfPath, ".sh") {
			script = filepath.Join(src, wfPath)
		}
		if _, err := os.Stat(script); err != nil {
			_ = os.WriteFile(script, []byte("#!/bin/sh\necho ok\n"), 0o755)
		}
		fmt.Fprintf(out, "+ legacy script=%s\n", script)
		if err := runCmd(ctx, out, src, extra, handle, "sh", script); err != nil {
			return "failed", packArtifacts(src)
		}
		return "success", packArtifacts(src)
	}

	event := strings.TrimSpace(job.ActEvent)
	if event == "" {
		event = "push"
	}
	actBin := env("XVPN_ACT_BIN", "act")
	if _, err := exec.LookPath(actBin); err != nil {
		fmt.Fprintln(out, "act não encontrado no PATH do peer (instale nektos/act)")
		return "failed", ""
	}

	args := []string{
		event,
		"-W", wfPath,
		"--directory", src,
		"-C", src,
		"--actor", "xvpn-runner",
	}
	args = append(args, actPlatformArgs(job.ActPlatforms)...)
	if opts := actContainerCacheOptions(); opts != "" {
		args = append(args, "--container-options", opts)
	}
	if slug := strings.TrimSpace(job.Slug); slug != "" && strings.Contains(slug, "/") {
		args = append(args, "--env", "GITHUB_REPOSITORY="+slug)
		if owner, _, ok := strings.Cut(slug, "/"); ok && owner != "" {
			args = append(args, "--env", "GITHUB_REPOSITORY_OWNER="+owner)
		}
	}
	artifactPath := filepath.Join(work, "act-artifacts")
	if err := os.MkdirAll(artifactPath, 0o755); err == nil {
		args = append(args, "--artifact-server-path", artifactPath)
		port := 34600 + int(job.ID%10000)
		if port == 34567 {
			port = 35567
		}
		args = append(args, "--artifact-server-addr", "127.0.0.1")
		args = append(args, "--artifact-server-port", fmt.Sprintf("%d", port))
		args = append(args, "--cache-server-addr", "127.0.0.1", "--cache-server-port", "0")
	}
	if job.PackagesToken != "" {
		args = append(args, "--secret", "XVPN_PACKAGES_TOKEN="+job.PackagesToken)
	}
	for _, key := range sortedEnvKeys(job.Secrets) {
		value := job.Secrets[key]
		if key == "GITHUB_TOKEN" && looksLikeForgeJWE(value) {
			args = append(args, "--env", "GITHUB_TOKEN="+value)
			args = append(args, "--secret", "XGIT_TOKEN="+value)
			continue
		}
		if key == "XVPN_PUBLISH_TOKEN" {
			args = append(args, "--secret", key+"="+value)
			args = append(args, "--env", key+"="+value)
			continue
		}
		args = append(args, "--secret", key+"="+value)
	}
	for _, key := range sortedEnvKeys(job.Variables) {
		value := job.Variables[key]
		args = append(args, "--env", key+"="+value)
	}
	for _, key := range sortedEnvKeys(job.Inputs) {
		args = append(args, "--input", key+"="+job.Inputs[key])
	}
	fmt.Fprintf(out, "+ act %s -W %s\n", event, wfPath)
	if err := runCmd(ctx, out, src, extra, handle, actBin, args...); err != nil {
		return "failed", packArtifacts(src)
	}
	return "success", packArtifacts(src)
}

func actPlatformArgs(jobPlatforms []string) []string {
	raw := strings.Join(jobPlatforms, ",")
	if strings.TrimSpace(raw) == "" {
		raw = strings.TrimSpace(os.Getenv("XVPN_ACT_PLATFORMS"))
	}
	if raw == "" {
		return nil
	}
	var args []string
	for _, pair := range strings.Split(raw, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		label, image, ok := strings.Cut(pair, "=")
		label = strings.TrimSpace(label)
		image = strings.TrimSpace(image)
		if !ok || label == "" || image == "" {
			continue
		}
		args = append(args, "-P", label+"="+image)
	}
	return args
}

func actContainerCacheOptions() string {
	modCache := strings.TrimSpace(env("XVPN_GO_MOD_CACHE", "/var/cache/xvpn/gomod"))
	npmCache := strings.TrimSpace(env("XVPN_NPM_CACHE", "/var/cache/xvpn/npm"))
	if modCache == "" && npmCache == "" {
		return ""
	}
	var mounts []string
	if modCache != "" {
		_ = os.MkdirAll(modCache, 0o755)
		mounts = append(mounts, modCache+":/root/go/pkg/mod")
	}
	if npmCache != "" {
		_ = os.MkdirAll(npmCache, 0o755)
		mounts = append(mounts, npmCache+":/root/.npm")
	}
	return "-v " + strings.Join(mounts, " -v ")
}

func looksLikeForgeJWE(token string) bool {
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

func dispatchTag(inputs map[string]string) string {
	if len(inputs) == 0 {
		return ""
	}
	tag := strings.TrimSpace(inputs["tag"])
	if tag == "" {
		return ""
	}
	if strings.Contains(tag, "..") || strings.ContainsAny(tag, " \t\n\r") {
		return ""
	}
	return tag
}

func tagOverlayPaths(tag string) []string {
	switch {
	case strings.HasPrefix(tag, "xvpn-client-v"):
		return []string{"apps/xvpn-client"}
	case strings.HasPrefix(tag, "xvpn-chat-v"):
		return []string{"apps/xvpn-chat"}
	default:
		return nil
	}
}

func overlayAppFromTag(work, src, cloneURL, tag string, out io.Writer) error {
	paths := tagOverlayPaths(tag)
	if len(paths) == 0 {
		return fmt.Errorf("tag %q sem path de overlay conhecido", tag)
	}
	tagSrc := filepath.Join(work, "tag-src")
	args := []string{"clone", "--depth", "50", "--branch", tag, cloneURL, tagSrc}
	if err := runCmd(context.Background(), out, work, nil, nil, "git", args...); err != nil {
		return err
	}
	for _, rel := range paths {
		dst := filepath.Join(src, rel)
		from := filepath.Join(tagSrc, rel)
		if st, err := os.Stat(from); err != nil || !st.IsDir() {
			return fmt.Errorf("path %s ausente na tag %s", rel, tag)
		}
		manifest := filepath.Join(dst, "marketplace.yaml")
		var keep []byte
		if b, err := os.ReadFile(manifest); err == nil {
			keep = b
		}
		if err := os.RemoveAll(dst); err != nil {
			return err
		}
		if err := runCmd(context.Background(), out, work, nil, nil, "cp", "-a", from, dst); err != nil {
			return err
		}
		if keep != nil {
			if err := os.WriteFile(manifest, keep, 0o644); err != nil {
				return err
			}
			fmt.Fprintf(out, "+ keep %s/marketplace.yaml from main\n", rel)
		}
	}
	return nil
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
	if err := runCmd(context.Background(), io.Discard, src, nil, nil, "tar", "-cf", out, "ci-artifacts"); err != nil {
		return ""
	}
	return out
}

type liveLog struct {
	mu     sync.Mutex
	buf    bytes.Buffer
	sent   int
	client *http.Client
	base   string
	token  string
	id     uint
	stop   chan struct{}
	wg     sync.WaitGroup
}

func newLiveLog(c *http.Client, base, token string, id uint) *liveLog {
	l := &liveLog{
		client: c,
		base:   base,
		token:  token,
		id:     id,
		stop:   make(chan struct{}),
	}
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-l.stop:
				l.flush(true)
				return
			case <-t.C:
				l.flush(true)
			}
		}
	}()
	return l
}

func (l *liveLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *liveLog) flush(appendMode bool) {
	l.mu.Lock()
	if l.buf.Len() <= l.sent {
		l.mu.Unlock()
		return
	}
	chunk := append([]byte(nil), l.buf.Bytes()[l.sent:]...)
	first := l.sent == 0
	l.sent = l.buf.Len()
	l.mu.Unlock()
	_ = putLog(l.client, l.base, l.token, l.id, string(chunk), appendMode && !first)
}

func (l *liveLog) Close() string {
	close(l.stop)
	l.wg.Wait()
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

func putLog(c *http.Client, base, token string, id uint, body string, appendMode bool) error {
	url := fmt.Sprintf("%s/api/ci/jobs/%d/log", base, id)
	if appendMode {
		url += "?append=1"
	}
	req, err := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if appendMode {
		req.Header.Set("X-CI-Log-Append", "1")
	}
	res, err := c.Do(req)
	if err != nil {
		return err
	}
	res.Body.Close()
	return nil
}

func finish(c *http.Client, base, token string, id uint, status, logText string) error {
	var last error
	for attempt := 1; attempt <= 12; attempt++ {
		last = finishOnce(c, base, token, id, status, logText)
		if last == nil {
			return nil
		}
		log.Printf("finish job %d attempt %d: %v", id, attempt, last)
		time.Sleep(time.Duration(attempt) * 2 * time.Second)
	}
	return last
}

func finishOnce(c *http.Client, base, token string, id uint, status, logText string) error {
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

func runCmd(ctx context.Context, w io.Writer, dir string, extra map[string]string, handle *jobHandle, name string, args ...string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdout = w
	cmd.Stderr = w
	if handle != nil {
		handle.cmd = cmd
	}
	env := append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1")
	for k, v := range extra {
		if strings.TrimSpace(k) == "" {
			continue
		}
		env = append(env, k+"="+v)
	}
	cmd.Env = env
	err := cmd.Run()
	if handle != nil {
		handle.cmd = nil
	}
	return err
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}
