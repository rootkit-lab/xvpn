package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type releaseOpts struct {
	repo        string
	clobber     bool
	tag         string
	title       string
	notes       string
	notesFile   string
	target      string
	positionals []string
}

func parseReleaseOpts(args []string) releaseOpts {
	var o releaseOpts
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--clobber":
			o.clobber = true
		case strings.HasPrefix(a, "--repo="):
			o.repo = strings.TrimPrefix(a, "--repo=")
		case a == "--repo" && i+1 < len(args):
			i++
			o.repo = args[i]
		case strings.HasPrefix(a, "--tag="):
			o.tag = strings.TrimPrefix(a, "--tag=")
		case a == "--tag" && i+1 < len(args):
			i++
			o.tag = args[i]
		case strings.HasPrefix(a, "--title="):
			o.title = strings.TrimPrefix(a, "--title=")
		case a == "--title" && i+1 < len(args):
			i++
			o.title = args[i]
		case strings.HasPrefix(a, "--notes="):
			o.notes = strings.TrimPrefix(a, "--notes=")
		case a == "--notes" && i+1 < len(args):
			i++
			o.notes = args[i]
		case strings.HasPrefix(a, "--notes-file="):
			o.notesFile = strings.TrimPrefix(a, "--notes-file=")
		case a == "--notes-file" && i+1 < len(args):
			i++
			o.notesFile = args[i]
		case strings.HasPrefix(a, "--target="):
			o.target = strings.TrimPrefix(a, "--target=")
		case a == "--target" && i+1 < len(args):
			i++
			o.target = args[i]
		case strings.HasPrefix(a, "-"):
			// flag desconhecido — ignorar par a seguir se parecer valor
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				i++
			}
		default:
			o.positionals = append(o.positionals, a)
		}
	}
	return o
}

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
	o := parseReleaseOpts(args)
	tag := strings.TrimSpace(o.tag)
	if tag == "" && len(o.positionals) > 0 {
		tag = strings.TrimSpace(o.positionals[0])
	}
	if tag == "" {
		return errUsage
	}
	org, slug, _, err := currentRepo()
	if err != nil {
		org, slug = "", ""
	}
	org, slug, err = resolveRepo(o.repo, org, slug)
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
	o := parseReleaseOpts(args)
	tag := strings.TrimSpace(o.tag)
	if tag == "" && len(o.positionals) > 0 {
		tag = strings.TrimSpace(o.positionals[0])
	}
	if tag == "" {
		return errUsage
	}
	body := strings.TrimSpace(o.notes)
	if o.notesFile != "" {
		data, err := os.ReadFile(o.notesFile)
		if err != nil {
			return err
		}
		body = string(data)
	}
	name := strings.TrimSpace(o.title)
	if name == "" {
		name = tag
	}
	org, slug, _, err := currentRepo()
	if err != nil {
		org, slug = "", ""
	}
	org, slug, err = resolveRepo(o.repo, org, slug)
	if err != nil {
		return err
	}
	c, err := newClient()
	if err != nil {
		return err
	}
	payload := map[string]any{
		"tag_name": tag,
		"name":     name,
		"body":     body,
	}
	if t := strings.TrimSpace(o.target); t != "" {
		payload["target"] = t
	}
	var out any
	path := "/projects/" + org + "/" + slug + "/releases"
	if err := c.request(http.MethodPost, path, payload, &out); err != nil {
		if errors.Is(err, errBlocked) {
			return releaseView([]string{tag, "--repo", org + "/" + slug})
		}
		return err
	}
	return printJSON(out)
}

func releaseUpload(args []string) error {
	o := parseReleaseOpts(args)
	tag := strings.TrimSpace(o.tag)
	files := o.positionals
	if tag == "" && len(files) > 0 {
		tag = strings.TrimSpace(files[0])
		files = files[1:]
	}
	if tag == "" || len(files) == 0 {
		return errUsage
	}
	org, slug, _, err := currentRepo()
	if err != nil {
		org, slug = "", ""
	}
	org, slug, err = resolveRepo(o.repo, org, slug)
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
	_ = o.clobber // API do forge sempre upsert por nome quando o asset já existe.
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
