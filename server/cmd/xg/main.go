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

var errUsage = errors.New("uso inválido")

type client struct {
	base  string
	token string
	http  *http.Client
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		if errors.Is(err, errUsage) {
			usage()
			os.Exit(2)
		}
		fmt.Fprintln(os.Stderr, "xg:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "auth":
		return authCommand(args[1:])
	case "repo":
		return repoCommand(args[1:])
	case "push", "pull":
		return gitCommand(args[0], args[1:])
	case "pr":
		return prCommand(args[1:])
	case "tag":
		return tagCommand(args[1:])
	case "actions":
		return actionsCommand(args[1:])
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
		return nil, errors.New("XGIT_TOKEN é obrigatório; não é salvo pelo xg")
	}
	return &client{
		base:  strings.TrimRight(env("XGIT_URL", "https://xgit.corp.ihuull.com"), "/"),
		token: token,
		http:  &http.Client{},
	}, nil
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
		return err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d: %s", res.StatusCode, strings.TrimSpace(string(data)))
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

func (c *client) requestText(method, path string, out *string) error {
	req, err := http.NewRequest(method, c.base+"/api"+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if res.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d: %s", res.StatusCode, strings.TrimSpace(string(data)))
	}
	*out = string(data)
	return nil
}

func authCommand(args []string) error {
	if len(args) == 1 && args[0] == "logout" {
		if err := os.Remove(tokenPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		fmt.Println("XGIT desconectado")
		return nil
	}
	if len(args) == 1 && args[0] == "login" {
		return authLogin()
	}
	if len(args) != 1 || args[0] != "status" {
		return errUsage
	}
	c, err := newClient()
	if err != nil {
		return err
	}
	var out map[string]any
	if err := c.request(http.MethodGet, "/status", nil, &out); err != nil {
		return err
	}
	fmt.Println("XGIT conectado")
	return nil
}

func authLogin() error {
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
	if len(args) == 1 && args[0] == "list" {
		c, err := newClient()
		if err != nil {
			return err
		}
		var out any
		if err := c.request(http.MethodGet, "/projects?scope=mine", nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	}
	if len(args) >= 2 && args[0] == "clone" {
		cloneArgs := []string{"clone", "https://" + args[1]}
		if len(args) > 2 {
			cloneArgs = append(cloneArgs, args[2])
		}
		return gitCommandArgs(cloneArgs...)
	}
	if len(args) != 1 || args[0] != "view" {
		return errUsage
	}
	org, slug, err := currentRepo()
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
	return printJSON(out)
}

func prCommand(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	action := args[0]
	org, slug, err := currentRepo()
	if err != nil {
		return err
	}
	c, err := newClient()
	if err != nil {
		return err
	}
	switch action {
	case "list":
		fs := flag.NewFlagSet("xg pr list", flag.ContinueOnError)
		state := fs.String("state", "open", "open|closed|merged|all")
		if fs.Parse(args[1:]) != nil {
			return errUsage
		}
		path := "/projects/" + org + "/" + slug + "/merge-requests"
		if *state != "" && *state != "all" {
			path += "?status=" + url.QueryEscape(*state)
		}
		var out any
		err = c.request(http.MethodGet, path, nil, &out)
		if err == nil {
			err = printJSON(out)
		}
	case "view":
		if len(args) != 2 {
			return errUsage
		}
		var out any
		err = c.request(http.MethodGet, "/projects/"+org+"/"+slug+"/merge-requests/"+args[1], nil, &out)
		if err == nil {
			err = printJSON(out)
		}
	case "create":
		fs := flag.NewFlagSet("xg pr create", flag.ContinueOnError)
		title := fs.String("title", "", "título")
		desc := fs.String("body", "", "descrição")
		bodyFile := fs.String("body-file", "", "arquivo markdown da descrição")
		source := fs.String("head", "", "branch de origem")
		target := fs.String("base", "main", "branch destino")
		if fs.Parse(args[1:]) != nil || *title == "" || *source == "" {
			return errUsage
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
		err = c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/merge-requests", map[string]string{
			"title": *title, "description": body, "source_branch": *source, "target_branch": *target,
		}, &out)
		if err == nil {
			err = printJSON(out)
		}
	case "merge":
		if len(args) != 2 {
			return errUsage
		}
		var out any
		err = c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/merge-requests/"+args[1]+"/merge", nil, &out)
		if err == nil {
			err = printJSON(out)
		}
	case "close":
		if len(args) != 2 {
			return errUsage
		}
		var out any
		err = c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/merge-requests/"+args[1]+"/close", nil, &out)
		if err == nil {
			err = printJSON(out)
		}
	default:
		return errUsage
	}
	return err
}

func tagCommand(args []string) error {
	if len(args) != 1 || args[0] != "create" {
		return errUsage
	}
	fs := flag.NewFlagSet("xg tag create", flag.ContinueOnError)
	name, ref := fs.String("name", "", "nome da tag"), fs.String("ref", "main", "ref")
	if fs.Parse(args[1:]) != nil || *name == "" {
		return errUsage
	}
	org, slug, err := currentRepo()
	if err != nil {
		return err
	}
	c, err := newClient()
	if err != nil {
		return err
	}
	var out any
	if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/tags", map[string]string{"name": *name, "ref": *ref}, &out); err != nil {
		return err
	}
	return printJSON(out)
}

func actionsCommand(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	org, slug, err := currentRepo()
	if err != nil {
		return err
	}
	c, err := newClient()
	if err != nil {
		return err
	}
	path := "/projects/" + org + "/" + slug
	var out any
	switch args[0] {
	case "list":
		err = c.request(http.MethodGet, path+"/jobs", nil, &out)
	case "view":
		if len(args) != 2 {
			return errUsage
		}
		err = c.request(http.MethodGet, path+"/jobs/"+args[1], nil, &out)
	case "run":
		if len(args) != 2 {
			return errUsage
		}
		err = c.request(http.MethodPost, path+"/actions/"+url.PathEscape(args[1])+"/dispatch", map[string]string{"ref": "main"}, &out)
	case "cancel", "approve", "rerun":
		if len(args) != 2 {
			return errUsage
		}
		action := map[string]string{"cancel": "cancel", "approve": "approve", "rerun": "rerun"}[args[0]]
		err = c.request(http.MethodPost, path+"/jobs/"+args[1]+"/"+action, nil, &out)
	case "log":
		if len(args) != 2 {
			return errUsage
		}
		var text string
		err = c.requestText(http.MethodGet, path+"/jobs/"+args[1]+"/log", &text)
		if err == nil {
			fmt.Print(text)
			return nil
		}
	default:
		return errUsage
	}
	if err != nil {
		return err
	}
	return printJSON(out)
}

func gitCommand(name string, args []string) error {
	cmd := exec.Command("git", append([]string{name}, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Dir, _ = os.Getwd()
	return cmd.Run()
}

func gitCommandArgs(args ...string) error {
	cmd := exec.Command("git", args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Dir, _ = os.Getwd()
	return cmd.Run()
}

func currentRepo() (string, string, error) {
	cmd := exec.Command("git", "config", "--get", "remote.origin.url")
	data, err := cmd.Output()
	if err != nil {
		return "", "", errors.New("não foi possível ler remote.origin.url")
	}
	remote := strings.TrimSpace(string(data))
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

func printJSON(v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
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
	fmt.Fprintln(os.Stderr, "uso: xg auth login|logout|status | repo list|view|clone | push [args] | pull [args] | pr list|view|create|merge|close | tag create | actions list|view|run|log|cancel|approve|rerun")
}
func env(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
