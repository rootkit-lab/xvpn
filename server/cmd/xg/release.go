package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

func releaseCommand(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	switch args[0] {
	case "view":
		return releaseView(args[1:])
	case "create":
		return releaseCreate(args[1:])
	case "upload":
		return releaseUpload(args[1:])
	default:
		return errUsage
	}
}

func releaseView(args []string) error {
	fs := flag.NewFlagSet("xg release view", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	repo := fs.String("repo", "", "org/slug")
	if fs.Parse(args) != nil || fs.NArg() != 1 {
		return errUsage
	}
	tag := strings.TrimSpace(fs.Arg(0))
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
	var out any
	path := "/projects/" + org + "/" + slug + "/releases/" + url.PathEscape(tag)
	if err := c.request(http.MethodGet, path, nil, &out); err != nil {
		return err
	}
	return printJSON(out)
}

func releaseCreate(args []string) error {
	fs := flag.NewFlagSet("xg release create", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	tag := fs.String("tag", "", "nome da tag (obrigatório)")
	title := fs.String("title", "", "título da release")
	notes := fs.String("notes", "", "notas (markdown)")
	notesFile := fs.String("notes-file", "", "arquivo com notas")
	target := fs.String("target", "", "ref alvo (default: tag existente no bare)")
	repo := fs.String("repo", "", "org/slug")
	if fs.Parse(args) != nil || *tag == "" {
		return errUsage
	}
	body := strings.TrimSpace(*notes)
	if *notesFile != "" {
		data, err := os.ReadFile(*notesFile)
		if err != nil {
			return err
		}
		body = string(data)
	}
	name := strings.TrimSpace(*title)
	if name == "" {
		name = *tag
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
	payload := map[string]any{
		"tag_name": *tag,
		"name":     name,
		"body":     body,
	}
	if t := strings.TrimSpace(*target); t != "" {
		payload["target"] = t
	}
	var out any
	path := "/projects/" + org + "/" + slug + "/releases"
	if err := c.request(http.MethodPost, path, payload, &out); err != nil {
		return err
	}
	return printJSON(out)
}

func releaseUpload(args []string) error {
	fs := flag.NewFlagSet("xg release upload", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	repo := fs.String("repo", "", "org/slug")
	clobber := fs.Bool("clobber", false, "substituir asset com o mesmo nome")
	if err := fs.Parse(args); err != nil {
		return errUsage
	}
	rest := fs.Args()
	if len(rest) < 2 {
		return errUsage
	}
	tag := strings.TrimSpace(rest[0])
	files := rest[1:]
	if tag == "" || len(files) == 0 {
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
	releaseID, err := c.releaseIDByTag(org, slug, tag)
	if err != nil {
		return err
	}
	_ = clobber // API do forge sempre upsert por nome quando o asset já existe.
	for _, file := range files {
		if err := c.uploadReleaseAsset(org, slug, releaseID, file); err != nil {
			return fmt.Errorf("%s: %w", filepath.Base(file), err)
		}
		fmt.Println("uploaded", filepath.Base(file), "→", tag)
	}
	return nil
}

func (c *client) releaseIDByTag(org, slug, tag string) (uint, error) {
	var rel struct {
		ID uint `json:"id"`
	}
	path := "/projects/" + org + "/" + slug + "/releases/" + url.PathEscape(tag)
	if err := c.request(http.MethodGet, path, nil, &rel); err != nil {
		return 0, err
	}
	if rel.ID == 0 {
		return 0, fmt.Errorf("%w: release sem id", errNotFound)
	}
	return rel.ID, nil
}

func (c *client) uploadReleaseAsset(org, slug string, releaseID uint, filePath string) error {
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()
	name := filepath.Base(filePath)
	apiPath := fmt.Sprintf("/v3/repos/%s/%s/releases/%d/assets?name=%s",
		org, slug, releaseID, url.QueryEscape(name))
	req, err := http.NewRequest(http.MethodPost, c.base+"/api"+apiPath, f)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/octet-stream")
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
		default:
			return he
		}
	}
	return nil
}
