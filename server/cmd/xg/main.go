package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

var (
	errUsage     = errors.New("uso inválido")
	errAuth      = errors.New("não autenticado")
	errNotFound  = errors.New("não encontrado")
	errBlocked   = errors.New("operação bloqueada")
	errCIFailed  = errors.New("checks falharam")
	errCITimeout = errors.New("timeout aguardando checks")
)

type exitError struct {
	code int
	err  error
}

func (e *exitError) Error() string { return e.err.Error() }
func (e *exitError) Unwrap() error { return e.err }

func exitWrap(code int, err error) error {
	if err == nil {
		return nil
	}
	return &exitError{code: code, err: err}
}

// reorderFlagsFirst move flags (--x / -x) antes dos posicionais para o
// flag.Parse do Go (que para no primeiro arg sem hífen).
func reorderFlagsFirst(args []string) []string {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") {
			flags = append(flags, a)
			// --input KEY=VALUE (valor separado) ou --input=KEY=VALUE
			if !strings.Contains(a, "=") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				// flags booleanas conhecidas não existem neste set; valor segue
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return append(flags, pos...)
}

// inputFlags coleta --input KEY=VALUE repetível para workflow_dispatch.
type inputFlags map[string]string

func (f *inputFlags) String() string {
	if f == nil || len(*f) == 0 {
		return ""
	}
	parts := make([]string, 0, len(*f))
	for k, v := range *f {
		parts = append(parts, k+"="+v)
	}
	return strings.Join(parts, ",")
}

func (f *inputFlags) Set(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return errors.New("input vazio")
	}
	k, v, ok := strings.Cut(value, "=")
	k = strings.TrimSpace(k)
	if !ok || k == "" {
		return fmt.Errorf("input inválido %q (use KEY=VALUE)", value)
	}
	if *f == nil {
		*f = inputFlags{}
	}
	(*f)[k] = v
	return nil
}

type client struct {
	base  string
	token string
	http  *http.Client
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		var ee *exitError
		if errors.As(err, &ee) {
			if !errors.Is(ee.err, errUsage) {
				fmt.Fprintln(os.Stderr, "xg:", ee.err)
			} else {
				usage()
			}
			os.Exit(ee.code)
		}
		if errors.Is(err, errUsage) {
			usage()
			os.Exit(2)
		}
		fmt.Fprintln(os.Stderr, "xg:", err)
		code := 1
		switch {
		case errors.Is(err, errAuth):
			code = 3
		case errors.Is(err, errNotFound):
			code = 4
		case errors.Is(err, errBlocked):
			code = 5
		case errors.Is(err, errCIFailed):
			code = 6
		case errors.Is(err, errCITimeout):
			code = 7
		}
		os.Exit(code)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "auth":
		return authCommand(args[1:])
	case "org":
		return orgCommand(args[1:])
	case "repo":
		return repoCommand(args[1:])
	case "issue":
		return issueCommand(args[1:])
	case "discussion":
		return discussionCommand(args[1:])
	case "label":
		return labelCommand(args[1:])
	case "milestone":
		return milestoneCommand(args[1:])
	case "wiki":
		return wikiCommand(args[1:])
	case "project":
		return projectCommand(args[1:])
	case "push", "pull":
		return gitCommand(args[0], args[1:])
	case "pr":
		return prCommand(args[1:])
	case "tag":
		return tagCommand(args[1:])
	case "release":
		return releaseCommand(args[1:])
	case "actions":
		return actionsCommand(args[1:])
	case "help", "-h", "--help":
		usage()
		return nil
	default:
		return errUsage
	}
}

func newClient() (*client, error) {
	token := strings.TrimSpace(os.Getenv("XGIT_TOKEN"))
	if token == "" {
		data, err := os.ReadFile(tokenPath())
		if err == nil {
			token = strings.TrimSpace(string(data))
		}
	}
	if token == "" {
		return nil, fmt.Errorf("%w: rode xg auth login ou defina XGIT_TOKEN", errAuth)
	}
	return &client{
		base:  strings.TrimRight(env("XGIT_URL", "https://xgit.corp.ihuull.com"), "/"),
		token: token,
		http:  &http.Client{Timeout: 60 * time.Second},
	}, nil
}

type httpError struct {
	status int
	body   string
}

func (e *httpError) Error() string {
	return fmt.Sprintf("HTTP %d: %s", e.status, e.body)
}

func (c *client) request(method, path string, payload any, out any) error {
	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, c.base+"/api"+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: provider indisponível: %v", errAuth, err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode >= 300 {
		he := &httpError{status: res.StatusCode, body: strings.TrimSpace(string(data))}
		switch {
		case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
			return fmt.Errorf("%w: %v", errAuth, he)
		case res.StatusCode == http.StatusNotFound:
			return fmt.Errorf("%w: %v", errNotFound, he)
		case res.StatusCode == http.StatusConflict:
			return fmt.Errorf("%w: %v", errBlocked, he)
		default:
			return he
		}
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

// retrySleep is overridden in tests (default time.Sleep).
var retrySleep = time.Sleep

const maxTransientRetries = 3

func isTransientHTTP(status int) bool {
	return status == http.StatusBadGateway ||
		status == http.StatusServiceUnavailable ||
		status == http.StatusGatewayTimeout
}

func isTransientErr(err error) bool {
	if err == nil {
		return false
	}
	var he *httpError
	if errors.As(err, &he) && isTransientHTTP(he.status) {
		return true
	}
	// Dial / timeout from request(): wrapped as errAuth + "provider indisponível".
	if errors.Is(err, errAuth) && strings.Contains(err.Error(), "provider indisponível") {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	return false
}

// requestWithRetry retries 502/503/504 and network blips (max 3, backoff 1s/2s).
// Use for idempotent board mutations and project view (agent scripts).
func (c *client) requestWithRetry(method, path string, payload any, out any) error {
	var last error
	for attempt := 1; attempt <= maxTransientRetries; attempt++ {
		if attempt > 1 {
			backoff := time.Duration(1<<(attempt-2)) * time.Second
			fmt.Fprintf(os.Stderr, "xg: retry %d/%d %s %s (backoff %s)\n",
				attempt, maxTransientRetries, method, path, backoff)
			retrySleep(backoff)
		}
		err := c.request(method, path, payload, out)
		if err == nil {
			return nil
		}
		last = err
		if !isTransientErr(err) {
			return err
		}
	}
	return fmt.Errorf("%w (após %d tentativas)", last, maxTransientRetries)
}

func (c *client) requestText(method, path string, out *string) error {
	req, err := http.NewRequest(method, c.base+"/api"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: provider indisponível: %v", errAuth, err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if res.StatusCode >= 300 {
		he := &httpError{status: res.StatusCode, body: strings.TrimSpace(string(data))}
		if res.StatusCode == http.StatusNotFound {
			return fmt.Errorf("%w: %v", errNotFound, he)
		}
		return he
	}
	*out = string(data)
	return nil
}

func authCommand(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "logout":
		if len(args) != 1 {
			return errUsage
		}
		if err := os.Remove(tokenPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		fmt.Println("XGIT desconectado")
		return nil
	case "login":
		return authLogin(args[1:])
	case "status":
		if len(args) != 1 {
			return errUsage
		}
		return authStatus()
	default:
		return errUsage
	}
}

func authStatus() error {
	c, err := newClient()
	if err != nil {
		return exitWrap(3, err)
	}
	if isPlatformAPIKey(c.token) {
		var me map[string]any
		if err := c.request(http.MethodGet, "/v1/me", nil, &me); err != nil {
			return exitWrap(3, err)
		}
		if sa, _ := me["service_account_id"].(string); strings.TrimSpace(sa) != "" {
			fmt.Printf("XGIT conectado (api key · %s)\n", sa)
		} else {
			fmt.Println("XGIT conectado (api key)")
		}
		return nil
	}
	var out map[string]any
	if err := c.request(http.MethodGet, "/status", nil, &out); err != nil {
		return exitWrap(3, err)
	}
	fmt.Println("XGIT conectado")
	return nil
}

func authLogin(args []string) error {
	fs := flag.NewFlagSet("auth login", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	tokenFlag := fs.String("token", "", "JWE ou ApiKey (xvpn_…) a gravar")
	tokenFile := fs.String("token-file", "", "ficheiro com token (`-` = stdin)")
	if err := fs.Parse(args); err != nil {
		return errUsage
	}
	if fs.NArg() != 0 {
		return errUsage
	}
	if *tokenFlag != "" && *tokenFile != "" {
		return errors.New("use --token ou --token-file, não ambos")
	}
	if *tokenFlag != "" {
		return installAuthToken(*tokenFlag)
	}
	if *tokenFile != "" {
		raw, err := readTokenFile(*tokenFile)
		if err != nil {
			return err
		}
		return installAuthToken(raw)
	}
	return authLoginBrowser()
}

func readTokenFile(path string) (string, error) {
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func installAuthToken(raw string) error {
	token := strings.TrimSpace(raw)
	if token == "" {
		return errors.New("token vazio")
	}
	if err := saveToken(token); err != nil {
		return err
	}
	if isPlatformAPIKey(token) {
		fmt.Println("XGIT autenticado (api key gravada)")
	} else {
		fmt.Println("XGIT autenticado (token gravado)")
	}
	return nil
}

// isPlatformAPIKey reports whether tok is a platform ServiceAccount secret.
func isPlatformAPIKey(tok string) bool {
	return strings.HasPrefix(strings.TrimSpace(tok), "xvpn_")
}

func authLoginBrowser() error {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	tickets := make(chan string, 1)
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			_ = r.ParseForm()
			if token := strings.TrimSpace(r.FormValue("token")); token != "" {
				_, _ = io.WriteString(w, "XGIT autenticado. Você pode fechar esta janela.")
				tickets <- "token:" + token
				return
			}
		}
		ticket := strings.TrimSpace(r.URL.Query().Get("ticket"))
		if ticket == "" {
			http.Error(w, "ticket ausente", http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(w, "XGIT autenticado. Você pode fechar esta janela.")
		tickets <- ticket
	})}
	go server.Serve(listener)
	defer server.Close()
	callback := fmt.Sprintf("http://127.0.0.1:%d/callback", port)
	loginURL := env("XAUTH_URL", "https://xauth.ihuull.com") + "/login?return=" + url.QueryEscape(callback)
	if err := openBrowser(loginURL); err != nil {
		fmt.Fprintln(os.Stderr, "Abra no navegador:", loginURL)
	}
	var ticket string
	select {
	case ticket = <-tickets:
	case <-time.After(2 * time.Minute):
		return errors.New("tempo esgotado aguardando autenticação XAUTH")
	}
	if strings.HasPrefix(ticket, "token:") {
		if err := saveToken(strings.TrimPrefix(ticket, "token:")); err != nil {
			return err
		}
		fmt.Println("XGIT autenticado via XAUTH")
		return nil
	}
	base := strings.TrimRight(env("XGIT_URL", "https://xgit.corp.ihuull.com"), "/")
	res, err := http.Get(base + "/api/auth/cli-redeem?ticket=" + url.QueryEscape(ticket))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("XAUTH redeem HTTP %d", res.StatusCode)
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil || strings.TrimSpace(body.Token) == "" {
		return errors.New("XAUTH não entregou token")
	}
	if err := saveToken(body.Token); err != nil {
		return err
	}
	fmt.Println("XGIT autenticado via XAUTH")
	return nil
}

func saveToken(token string) error {
	if err := os.MkdirAll(filepath.Dir(tokenPath()), 0o700); err != nil {
		return err
	}
	return os.WriteFile(tokenPath(), []byte(strings.TrimSpace(token)+"\n"), 0o600)
}

func openBrowser(target string) error {
	return exec.Command("xdg-open", target).Start()
}

func repoCommand(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "list":
		c, err := newClient()
		if err != nil {
			return err
		}
		var out any
		if err := c.request(http.MethodGet, "/projects?scope=mine", nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "view":
		if len(args) != 1 {
			return errUsage
		}
		org, slug, remote, err := currentRepo()
		if err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		var out map[string]any
		if err := c.request(http.MethodGet, "/projects/"+org+"/"+slug, nil, &out); err != nil {
			return err
		}
		if _, ok := out["git_remote"]; !ok && remote != "" {
			out["git_remote"] = remote
		}
		if _, ok := out["resolved_remote"]; !ok {
			out["resolved_remote"] = remote
		}
		return printJSON(out)
	case "clone":
		if len(args) < 2 {
			return errUsage
		}
		cloneArgs := []string{"clone", "git@xgit.corp.ihuull.com:" + strings.TrimPrefix(args[1], "git@xgit.corp.ihuull.com:")}
		if !strings.Contains(args[1], ":") && !strings.HasPrefix(args[1], "http") {
			cloneArgs = []string{"clone", "git@xgit.corp.ihuull.com:" + args[1] + ".git"}
		}
		if len(args) > 2 {
			cloneArgs = append(cloneArgs, args[2:]...)
		}
		return gitCommandArgs(cloneArgs...)
	case "create":
		fs := flag.NewFlagSet("xg repo create", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		name := fs.String("name", "", "nome de exibição")
		private := fs.Bool("private", false, "visibility restricted")
		if fs.Parse(reorderFlagArgs(args[1:], "name", "private")) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 1 {
			return errUsage
		}
		org, slug, err := parseRepoRef(pos[0])
		if err != nil {
			return err
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		payload := map[string]any{"org": org, "slug": slug}
		if n := strings.TrimSpace(*name); n != "" {
			payload["name"] = n
		} else {
			payload["name"] = slug
		}
		if *private {
			payload["visibility"] = "restricted"
		}
		var out any
		if err := c.request(http.MethodPost, "/xgit/repos", payload, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "delete":
		fs := flag.NewFlagSet("xg repo delete", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		yes := fs.Bool("yes", false, "confirma sem prompt")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "yes", "repo")) != nil {
			return errUsage
		}
		pos := fs.Args()
		ref := strings.TrimSpace(*repo)
		if ref == "" && len(pos) == 1 {
			ref = pos[0]
		}
		if ref == "" {
			orgCur, slugCur, _, errRepo := currentRepo()
			if errRepo != nil {
				return errRepo
			}
			ref = orgCur + "/" + slugCur
		}
		org, slug, err := parseRepoRef(ref)
		if err != nil {
			return err
		}
		if !*yes {
			return fmt.Errorf("confirme com --yes (apaga %s/%s)", org, slug)
		}
		c, err := newClient()
		if err != nil {
			return err
		}
		return c.request(http.MethodDelete, "/projects/"+org+"/"+slug, map[string]string{"confirm": slug}, nil)
	case "rename":
		if len(args) != 3 {
			return errUsage
		}
		org, oldSlug, err := parseRepoRef(args[1])
		if err != nil {
			return err
		}
		newSlug := strings.TrimSpace(args[2])
		c, err := newClient()
		if err != nil {
			return err
		}
		var out any
		if err := c.request(http.MethodPatch, "/projects/"+org+"/"+oldSlug, map[string]string{"slug": newSlug}, &out); err != nil {
			return err
		}
		return printJSON(out)
	default:
		return errUsage
	}
}

func prCommand(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	action := args[0]
	fsRepo := ""
	org, slug, _, err := currentRepo()
	if err != nil && action != "help" {
		// --repo pode salvar quando não há remote local
		org, slug = "", ""
	}
	c, errClient := newClient()
	if errClient != nil && action != "help" {
		return errClient
	}
	switch action {
	case "list":
		fs := flag.NewFlagSet("xg pr list", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		state := fs.String("state", "open", "open|closed|merged|all")
		repo := fs.String("repo", "", "org/slug (override do remote local)")
		if fs.Parse(args[1:]) != nil {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		path := "/projects/" + org + "/" + slug + "/merge-requests"
		if *state != "" && *state != "all" {
			path += "?status=" + url.QueryEscape(*state)
		}
		var out any
		if err := c.request(http.MethodGet, path, nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "view":
		fs := flag.NewFlagSet("xg pr view", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		repo := fs.String("repo", "", "org/slug")
		jqExpr := fs.String("jq", "", "filtro jq (ex.: .checks_status)")
		if fs.Parse(reorderFlagArgs(args[1:], "repo", "jq")) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 1 {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		var out any
		if err := c.request(http.MethodGet, "/projects/"+org+"/"+slug+"/merge-requests/"+pos[0], nil, &out); err != nil {
			return err
		}
		return printJSONJQ(out, *jqExpr)
	case "create":
		fs := flag.NewFlagSet("xg pr create", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		title := fs.String("title", "", "título")
		desc := fs.String("body", "", "descrição")
		bodyFile := fs.String("body-file", "", "arquivo markdown da descrição")
		source := fs.String("head", "", "branch de origem (default: branch atual)")
		target := fs.String("base", "", "branch destino (default: default_branch do repo)")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "title", "body", "body-file", "head", "base", "repo")) != nil {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		head := strings.TrimSpace(*source)
		if head == "" {
			head, err = currentBranch()
			if err != nil {
				return err
			}
		}
		if strings.TrimSpace(*title) == "" {
			return errUsage
		}
		base := strings.TrimSpace(*target)
		if base == "" {
			base, err = repoDefaultBranch(c, org, slug)
			if err != nil {
				return err
			}
		}
		body := strings.TrimSpace(*desc)
		if *bodyFile != "" {
			raw, readErr := os.ReadFile(*bodyFile)
			if readErr != nil {
				return readErr
			}
			body = strings.TrimSpace(string(raw))
		}
		var out any
		if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/merge-requests", map[string]string{
			"title": *title, "description": body, "source_branch": head, "target_branch": base,
		}, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "merge":
		fs := flag.NewFlagSet("xg pr merge", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		squash := fs.Bool("squash", false, "squash merge")
		deleteBranch := fs.Bool("delete-branch", false, "apaga branch de origem após merge")
		admin := fs.Bool("admin", false, "força merge mesmo com checks failed (auditável)")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "repo", "squash", "delete-branch", "admin")) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 1 {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		payload := map[string]bool{
			"squash":        *squash,
			"delete_branch": *deleteBranch,
			"admin":         *admin,
		}
		var out map[string]any
		if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/merge-requests/"+pos[0]+"/merge", payload, &out); err != nil {
			return err
		}
		if adminOverride, _ := out["admin_override"].(bool); adminOverride {
			fmt.Fprintln(os.Stderr, "xg: merge admin — checks ignorados (auditado)")
		}
		return printJSON(out)
	case "close":
		fs := flag.NewFlagSet("xg pr close", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "repo")) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 1 {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		var out any
		if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/merge-requests/"+pos[0]+"/close", nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "edit":
		fs := flag.NewFlagSet("xg pr edit", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		title := fs.String("title", "", "novo título")
		desc := fs.String("body", "", "nova descrição")
		bodyFile := fs.String("body-file", "", "arquivo markdown da descrição")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "title", "body", "body-file", "repo")) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 1 {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		payload := map[string]any{}
		if t := strings.TrimSpace(*title); t != "" {
			payload["title"] = t
		}
		body, bodySet, bodyErr := readBodyFlag(*desc, *bodyFile)
		if bodyErr != nil {
			return bodyErr
		}
		if bodySet {
			payload["description"] = body
		}
		if len(payload) == 0 {
			return errUsage
		}
		var out any
		if err := c.request(http.MethodPatch, "/projects/"+org+"/"+slug+"/merge-requests/"+pos[0], payload, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "comment", "reply", "review":
		fs := flag.NewFlagSet("xg pr "+action, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		desc := fs.String("body", "", "texto do comentário")
		bodyFile := fs.String("body-file", "", "arquivo markdown")
		to := fs.Uint("to", 0, "id do review ao responder (só reply)")
		state := fs.String("state", "comment", "estado do review: comment, approve, request_changes")
		repo := fs.String("repo", "", "org/slug")
		asCursor := fs.Bool("cursor", false, "publicar como Cursor (<modelo>)")
		model := fs.String("model", "", "slug do modelo (com --cursor)")
		if fs.Parse(reorderFlagArgs(args[1:], "body", "body-file", "to", "state", "repo", "cursor", "model")) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 1 {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		body, bodySet, bodyErr := readBodyFlag(*desc, *bodyFile)
		if bodyErr != nil {
			return bodyErr
		}
		if !bodySet || body == "" {
			return errUsage
		}
		st := strings.ToLower(strings.TrimSpace(*state))
		if st == "" {
			st = "comment"
		}
		if action == "reply" {
			st = "comment"
			if *to == 0 {
				return errUsage
			}
		}
		payload := map[string]any{"state": st, "body": body}
		if action == "reply" && *to > 0 {
			payload["parent_id"] = *to
		}
		if *asCursor {
			payload["agent_label"] = cursorAgentLabel(*model)
		}
		var out any
		if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/merge-requests/"+pos[0]+"/reviews", payload, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "resolve", "unresolve":
		fs := flag.NewFlagSet("xg pr "+action, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		reviewID := fs.Uint("review", 0, "id do review de topo")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "review", "repo")) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 1 || *reviewID == 0 {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		path := fmt.Sprintf("/projects/%s/%s/merge-requests/%s/reviews/%d/%s", org, slug, pos[0], *reviewID, action)
		var out any
		if err := c.request(http.MethodPost, path, nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "reviews":
		fs := flag.NewFlagSet("xg pr reviews", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "repo")) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 1 {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		var out any
		if err := c.request(http.MethodGet, "/projects/"+org+"/"+slug+"/merge-requests/"+pos[0]+"/reviews", nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	default:
		_ = fsRepo
		return errUsage
	}
}

func readBodyFlag(body, bodyFile string) (text string, set bool, err error) {
	body = strings.TrimSpace(body)
	bodyFile = strings.TrimSpace(bodyFile)
	if bodyFile != "" {
		raw, readErr := os.ReadFile(bodyFile)
		if readErr != nil {
			return "", false, readErr
		}
		return strings.TrimSpace(string(raw)), true, nil
	}
	if body != "" {
		return body, true, nil
	}
	return "", false, nil
}

func splitCSV(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func parseUintArg(raw string) (uint, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, errUsage
	}
	var n uint64
	for _, ch := range raw {
		if ch < '0' || ch > '9' {
			return 0, fmt.Errorf("número inválido: %q", raw)
		}
		n = n*10 + uint64(ch-'0')
	}
	return uint(n), nil
}

func tagCommand(args []string) error {
	if len(args) < 1 || args[0] != "create" {
		return errUsage
	}
	fs := flag.NewFlagSet("xg tag create", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	name, ref := fs.String("name", "", "nome da tag"), fs.String("ref", "", "ref (default: default_branch)")
	repo := fs.String("repo", "", "org/slug")
	if fs.Parse(args[1:]) != nil || *name == "" {
		return errUsage
	}
	org, slug, _, err := currentRepo()
	if err != nil {
		org, slug = "", ""
	}
	org, slug, err = resolveRepo(*repo, org, slug)
	if err != nil {
		return err
	}
	c, err := newClient()
	if err != nil {
		return err
	}
	tagRef := strings.TrimSpace(*ref)
	if tagRef == "" {
		tagRef, err = repoDefaultBranch(c, org, slug)
		if err != nil {
			return err
		}
	}
	var out any
	if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/tags", map[string]string{"name": *name, "ref": tagRef}, &out); err != nil {
		return err
	}
	return printJSON(out)
}

func actionsCommand(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	org, slug, _, err := currentRepo()
	if err != nil {
		org, slug = "", ""
	}
	c, err := newClient()
	if err != nil {
		return err
	}
	pathBase := func(repoFlag string) (string, error) {
		o, s, e := resolveRepo(repoFlag, org, slug)
		if e != nil {
			return "", e
		}
		return "/projects/" + o + "/" + s, nil
	}
	switch args[0] {
	case "list":
		fs := flag.NewFlagSet("xg actions list", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		mr := fs.String("mr", "", "filtrar por número do PR")
		watch := fs.Bool("watch", false, "aguardar checks terminarem")
		interval := fs.Duration("interval", 5*time.Second, "intervalo do --watch")
		timeout := fs.Duration("timeout", 30*time.Minute, "timeout do --watch")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(args[1:]) != nil {
			return errUsage
		}
		base, err := pathBase(*repo)
		if err != nil {
			return err
		}
		path := base + "/jobs"
		if *mr != "" {
			path += "?mr=" + url.QueryEscape(*mr)
		}
		if !*watch {
			var out any
			if err := c.request(http.MethodGet, path, nil, &out); err != nil {
				return err
			}
			return printJSON(out)
		}
		deadline := time.Now().Add(*timeout)
		for {
			var out map[string]any
			if err := c.request(http.MethodGet, path, nil, &out); err != nil {
				return err
			}
			items, _ := out["items"].([]any)
			pending, failed := summarizeJobs(items)
			fmt.Fprintf(os.Stderr, "xg: checks pending=%d failed=%d total=%d\n", pending, failed, len(items))
			if pending == 0 {
				_ = printJSON(out)
				if failed > 0 {
					return errCIFailed
				}
				return nil
			}
			if time.Now().After(deadline) {
				_ = printJSON(out)
				return errCITimeout
			}
			time.Sleep(*interval)
		}
	case "view":
		fs := flag.NewFlagSet("xg actions view", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(args[1:]) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 1 {
			return errUsage
		}
		base, err := pathBase(*repo)
		if err != nil {
			return err
		}
		var out map[string]any
		if err := c.request(http.MethodGet, base+"/jobs/"+pos[0], nil, &out); err != nil {
			return err
		}
		if _, ok := out["html_url"]; !ok {
			o, s, _ := resolveRepo(*repo, org, slug)
			out["html_url"] = c.base + "/" + o + "/" + s + "/actions/" + pos[0]
			out["log_url"] = c.base + "/api/projects/" + o + "/" + s + "/jobs/" + pos[0] + "/log"
		}
		return printJSON(out)
	case "run":
		fs := flag.NewFlagSet("xg actions run", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		repo := fs.String("repo", "", "org/slug")
		refFlag := fs.String("ref", "", "branch (default: default_branch do repo)")
		var inputs inputFlags
		fs.Var(&inputs, "input", "workflow_dispatch input KEY=VALUE (repetível)")
		// flag.Parse para no 1º posicional — aceitar `run WF --input k=v`.
		if fs.Parse(reorderFlagsFirst(args[1:])) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 1 {
			return errUsage
		}
		base, err := pathBase(*repo)
		if err != nil {
			return err
		}
		o, s, err := resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		ref := strings.TrimSpace(*refFlag)
		if ref == "" {
			ref, err = repoDefaultBranch(c, o, s)
			if err != nil {
				ref = "main"
			}
		}
		body := map[string]any{"ref": ref}
		if len(inputs) > 0 {
			body["inputs"] = map[string]string(inputs)
		}
		var out any
		if err := c.request(http.MethodPost, base+"/actions/"+url.PathEscape(pos[0])+"/dispatch", body, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "cancel", "approve", "rerun":
		if len(args) != 2 {
			return errUsage
		}
		base, err := pathBase("")
		if err != nil {
			return err
		}
		action := args[0]
		var out any
		if err := c.request(http.MethodPost, base+"/jobs/"+args[1]+"/"+action, nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "log":
		fs := flag.NewFlagSet("xg actions log", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(args[1:]) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 1 {
			return errUsage
		}
		base, err := pathBase(*repo)
		if err != nil {
			return err
		}
		var text string
		if err := c.requestText(http.MethodGet, base+"/jobs/"+pos[0]+"/log", &text); err != nil {
			return err
		}
		fmt.Print(text)
		return nil
	default:
		return errUsage
	}
}

func summarizeJobs(items []any) (pending, failed int) {
	for _, raw := range items {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		st, _ := m["status"].(string)
		switch st {
		case "pending", "running", "awaiting_approval":
			pending++
		case "failed":
			failed++
		}
	}
	return pending, failed
}

func gitCommand(name string, args []string) error {
	cmd := exec.Command("git", append([]string{name}, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Dir, _ = os.Getwd()
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return exitWrap(ee.ExitCode(), err)
		}
		return err
	}
	return nil
}

func gitCommandArgs(args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Dir, _ = os.Getwd()
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return exitWrap(ee.ExitCode(), err)
		}
		return err
	}
	return nil
}

func reorderFlagArgs(args []string, known ...string) []string {
	boolish := map[string]bool{
		"squash": true, "delete-branch": true, "admin": true, "watch": true,
		"h": true, "help": true,
	}
	for _, k := range known {
		_ = k
	}
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(a, "-") {
			pos = append(pos, a)
			continue
		}
		flags = append(flags, a)
		if strings.Contains(a, "=") {
			continue
		}
		name := strings.TrimPrefix(strings.TrimPrefix(a, "--"), "-")
		if boolish[name] {
			continue
		}
		if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			flags = append(flags, args[i+1])
			i++
		}
	}
	return append(flags, pos...)
}

func resolveRepo(flagRepo, org, slug string) (string, string, error) {
	flagRepo = strings.TrimSpace(flagRepo)
	if flagRepo != "" {
		return parseRepoRef(flagRepo)
	}
	if org != "" && slug != "" {
		return org, slug, nil
	}
	o, s, _, err := currentRepo()
	return o, s, err
}

func parseRepoRef(ref string) (org, slug string, err error) {
	ref = strings.TrimSpace(ref)
	ref = strings.TrimSuffix(ref, ".git")
	parts := strings.Split(ref, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", "", errors.New("repo deve ser org/slug")
	}
	return parts[0], parts[1], nil
}

func repoDefaultBranch(c *client, org, slug string) (string, error) {
	var out map[string]any
	if err := c.request(http.MethodGet, "/projects/"+org+"/"+slug, nil, &out); err != nil {
		return "", err
	}
	if def, _ := out["default_branch"].(string); strings.TrimSpace(def) != "" {
		return strings.TrimSpace(def), nil
	}
	return "main", nil
}

func currentBranch() (string, error) {
	cmd := exec.Command("git", "rev-parse", "--abbrev-ref", "HEAD")
	data, err := cmd.Output()
	if err != nil {
		return "", errors.New("não foi possível ler a branch atual")
	}
	b := strings.TrimSpace(string(data))
	if b == "" || b == "HEAD" {
		return "", errors.New("branch atual inválida; passe --head")
	}
	return b, nil
}

func currentRepo() (org, slug, remoteURL string, err error) {
	remotes, err := listRemotes()
	if err != nil {
		return "", "", "", err
	}
	// Prefer remotes pointing at xgit; origin if it is xgit; else any xgit remote.
	var originURL, xgitURL, xgitName string
	for name, u := range remotes {
		if name == "origin" {
			originURL = u
		}
		if isXGITRemote(u) {
			xgitURL = u
			xgitName = name
			if name == "origin" {
				break
			}
		}
	}
	chosen := originURL
	if isXGITRemote(originURL) {
		chosen = originURL
	} else if xgitURL != "" {
		chosen = xgitURL
		_ = xgitName
	}
	if chosen == "" {
		return "", "", "", errors.New("nenhum remote git encontrado")
	}
	if !isXGITRemote(chosen) && xgitURL == "" {
		return "", "", "", fmt.Errorf("remote %q não é XGIT; configure origin para git@xgit.corp.ihuull.com:<org>/<slug>.git ou remova o remote github", chosen)
	}
	if !isXGITRemote(chosen) {
		chosen = xgitURL
	}
	org, slug, err = parseOrgSlug(chosen)
	return org, slug, chosen, err
}

func listRemotes() (map[string]string, error) {
	cmd := exec.Command("git", "remote", "-v")
	data, err := cmd.Output()
	if err != nil {
		return nil, errors.New("não foi possível listar remotes (está num clone git?)")
	}
	out := map[string]string{}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		if strings.HasSuffix(fields[0]+" "+fields[1], "(push)") {
			continue
		}
		// name url (fetch)
		if len(fields) >= 3 && fields[2] == "(fetch)" {
			out[fields[0]] = fields[1]
		} else if len(fields) >= 2 && !strings.Contains(fields[1], "(") {
			out[fields[0]] = fields[1]
		}
	}
	return out, nil
}

func isXGITRemote(u string) bool {
	u = strings.ToLower(u)
	return strings.Contains(u, "xgit.corp.ihuull.com") || strings.Contains(u, "xgit.corp")
}

func parseOrgSlug(remote string) (string, string, error) {
	remote = strings.TrimSpace(remote)
	remote = strings.TrimSuffix(remote, ".git")
	remote = strings.TrimSuffix(remote, "/")
	parts := strings.Split(remote, "/")
	if len(parts) < 2 {
		return "", "", errors.New("remote não aponta para org/slug do XGIT")
	}
	slug, org := parts[len(parts)-1], parts[len(parts)-2]
	if strings.Contains(org, ":") {
		org = strings.SplitN(org, ":", 2)[1]
	}
	if org == "" || slug == "" {
		return "", "", errors.New("org/slug inválido")
	}
	return org, slug, nil
}

func tokenPath() string {
	root := os.Getenv("XDG_CONFIG_HOME")
	if strings.TrimSpace(root) == "" {
		home, _ := os.UserHomeDir()
		root = filepath.Join(home, ".config")
	}
	return filepath.Join(root, "xg", "token")
}

func usage() {
	fmt.Fprintln(os.Stderr, `uso: xg <comando>

auth:
  xg auth login [--token T | --token-file PATH|-]
  xg auth logout|status

org:
  xg org list
  xg org view <org>
  xg org create <slug> [--display-name NAME]
  xg org delete <org> --yes
  xg org member list <org>
  xg org member add <org> <user> [--role owner|admin|member]
  xg org member remove <org> <userID>

repo:
  xg repo list|view|clone <org/slug>
  xg repo create <org/slug> [--name T] [--private]
  xg repo delete [<org/slug>] [--repo org/slug] --yes
  xg repo rename <org/old-slug> <new-slug>

issue:
  xg issue list [--state open|closed] [--label L] [--repo org/slug]
  xg issue search --query Q [--state open|closed|all] [--limit N] [--repo org/slug]
  xg issue view <n> [--repo org/slug] [--jq EXPR]
  xg issue create --title T [--body B|--body-file F] [--labels a,b] [--assignee u,v] [--parent N] [--milestone N] [--image PATH]… [--repo org/slug]
  xg issue edit <n> [--title T] [--body B|--body-file F] [--labels a,b] [--assignee u,v] [--milestone N] [--state open|closed] [--image PATH]… [--repo org/slug]
  xg issue close <n> [--repo org/slug]
  xg issue comments <n> [--repo org/slug]
  xg issue comment <n> [--body B|--body-file F] [--cursor] [--model NAME] [--image PATH]… [--repo org/slug]

discussion:
  xg discussion list [--state open|closed] [--category C] [--answered true|false] [--sort newest|oldest|top] [--repo org/slug]
  xg discussion categories [--repo org/slug]
  xg discussion search --query Q [--limit N] [--repo org/slug]
  xg discussion view <n> [--repo org/slug] [--jq EXPR]
  xg discussion create --title T [--body B|--body-file F] [--category C] [--related-issue N] [--poll-options "A|B|C"] [--image PATH]… [--repo org/slug]
  xg discussion edit <n> [--title T] [--body B|--body-file F] [--category C] [--state open|closed] [--related-issue N|0] [--pinned true|false] [--locked true|false] [--image PATH]… [--repo org/slug]
  xg discussion close <n> [--repo org/slug]
  xg discussion pin <n> [--unpin] [--repo org/slug]
  xg discussion lock <n> [--unlock] [--repo org/slug]
  xg discussion vote <n> [--repo org/slug]
  xg discussion answer <n> --message-id ID [--repo org/slug]
  xg discussion poll-vote <n> --option-id ID [--repo org/slug]
  xg discussion comment <n> [--body B|--body-file F] [--cursor] [--model NAME] [--image PATH]… [--repo org/slug]

label:
  xg label list [--repo org/slug]

milestone:
  xg milestone list [--state open|closed] [--repo org/slug]
  xg milestone create --title T [--description D] [--due-on YYYY-MM-DD] [--repo org/slug]
  xg milestone close <n> [--repo org/slug]

wiki:
  xg wiki list [--repo org/slug]
  xg wiki search --query Q [--limit N] [--repo org/slug]
  xg wiki view <page> [--repo org/slug]
  xg wiki create|edit <page> [--body B|--body-file F] [--message M] [--repo org/slug]
  xg wiki delete <page> [--repo org/slug]

project:
  xg project list [--repo org/slug]
  xg project view <n> [--repo org/slug]
  xg project create --title T [--template kanban|board|table|bug|roadmap] [--description D] [--repo org/slug]
  xg project delete <n> [--repo org/slug] --yes
  xg project item add <n> (--title T | --issue N | --mr N) [--column C] [--repo org/slug]
  xg project item move <n> <item-id> [--column C] [--position N] [--repo org/slug]
  xg project item remove <n> <item-id> [--repo org/slug]

pr:
  xg pr list [--state open|closed|merged|all] [--repo org/slug]
  xg pr view <n> [--repo org/slug] [--jq EXPR]
  xg pr create --title T [--body B|--body-file F] [--head BRANCH] [--base BRANCH] [--repo org/slug]
  xg pr edit <n> [--title T] [--body B|--body-file F] [--repo org/slug]
  xg pr comment <n> --body B|--body-file F [--state S] [--cursor] [--model NAME] [--repo org/slug]
  xg pr reply <n> --body B|--body-file F [--to REVIEW_ID] [--cursor] [--model NAME] [--repo org/slug]
  xg pr review <n> --body B|--body-file F [--state approve|request_changes|comment] [--cursor] [--model NAME] [--repo org/slug]
  xg pr resolve <n> --review ID [--repo org/slug]
  xg pr unresolve <n> --review ID [--repo org/slug]
  xg pr reviews <n> [--repo org/slug]
  xg pr merge <n> [--squash] [--delete-branch] [--admin] [--repo org/slug]
  xg pr close <n> [--repo org/slug]

tag:
  xg tag create --name T [--ref REF] [--repo org/slug]

release:
  xg release view <tag> [--repo org/slug]
  xg release create --tag T [--title T] [--notes B|--notes-file F] [--target REF] [--repo org/slug]
  xg release upload [--repo org/slug] [--clobber] <tag> <arquivo…>

actions:
  xg actions list [--mr N] [--watch] [--interval 5s] [--timeout 30m] [--repo org/slug]
  xg actions view|log|cancel|approve|rerun <id>
  xg actions run <workflow> [--input k=v ...] [--ref branch] [--repo org/slug]

git:
  xg push|pull [args...]   # delega ao git; preserva exit code

Docs: docs/cli/xg.md
Exit codes: 0 ok | 2 uso | 3 auth | 4 not found | 5 bloqueado | 6 CI failed | 7 CI timeout`)
}

func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
