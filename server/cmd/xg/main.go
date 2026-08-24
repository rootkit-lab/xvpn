package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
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

func authCommand(args []string) error {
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

func repoCommand(args []string) error {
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
		var out any
		err = c.request(http.MethodGet, "/projects/"+org+"/"+slug+"/merge-requests?status=open", nil, &out)
		if err == nil { err = printJSON(out) }
	case "create":
		fs := flag.NewFlagSet("xg pr create", flag.ContinueOnError)
		title, desc, source, target := fs.String("title", "", "título"), fs.String("body", "", "descrição"), fs.String("head", "", "branch de origem"), fs.String("base", "main", "branch destino")
		if fs.Parse(args[1:]) != nil || *title == "" || *source == "" { return errUsage }
		var out any
		err = c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/merge-requests", map[string]string{"title": *title, "description": *desc, "source_branch": *source, "target_branch": *target}, &out)
		if err == nil { err = printJSON(out) }
	case "merge":
		if len(args) != 2 { return errUsage }
		var out any
		err = c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/merge-requests/"+args[1]+"/merge", nil, &out)
		if err == nil { err = printJSON(out) }
	default:
		return errUsage
	}
	return err
}

func tagCommand(args []string) error {
	if len(args) != 1 || args[0] != "create" { return errUsage }
	fs := flag.NewFlagSet("xg tag create", flag.ContinueOnError)
	name, ref := fs.String("name", "", "nome da tag"), fs.String("ref", "main", "ref")
	if fs.Parse(args[1:]) != nil || *name == "" { return errUsage }
	org, slug, err := currentRepo(); if err != nil { return err }
	c, err := newClient(); if err != nil { return err }
	var out any
	if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/tags", map[string]string{"name": *name, "ref": *ref}, &out); err != nil { return err }
	return printJSON(out)
}

func actionsCommand(args []string) error {
	if len(args) != 2 || args[0] != "run" { return errUsage }
	org, slug, err := currentRepo(); if err != nil { return err }
	c, err := newClient(); if err != nil { return err }
	var out any
	if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/actions/"+args[1]+"/dispatch", map[string]string{"ref": "main"}, &out); err != nil { return err }
	return printJSON(out)
}

func gitCommand(name string, args []string) error {
	cmd := exec.Command("git", append([]string{name}, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Dir, _ = os.Getwd()
	return cmd.Run()
}

func currentRepo() (string, string, error) {
	cmd := exec.Command("git", "config", "--get", "remote.origin.url")
	data, err := cmd.Output(); if err != nil { return "", "", errors.New("não foi possível ler remote.origin.url") }
	remote := strings.TrimSpace(string(data))
	remote = strings.TrimSuffix(remote, ".git")
	remote = strings.TrimSuffix(remote, "/")
	parts := strings.Split(remote, "/")
	if len(parts) < 2 { return "", "", errors.New("remote não aponta para org/slug do XGIT") }
	slug, org := parts[len(parts)-1], parts[len(parts)-2]
	if strings.Contains(org, ":") { org = strings.SplitN(org, ":", 2)[1] }
	if org == "" || slug == "" { return "", "", errors.New("org/slug inválido") }
	return org, slug, nil
}

func printJSON(v any) error {
	data, err := json.MarshalIndent(v, "", "  "); if err != nil { return err }
	fmt.Println(string(data)); return nil
}

func usage() { fmt.Fprintln(os.Stderr, "uso: xg auth status | repo view | push [args] | pull [args] | pr list|create|merge | tag create | actions run <workflow>") }
func env(key, fallback string) string { if value := strings.TrimSpace(os.Getenv(key)); value != "" { return value }; return fallback }
