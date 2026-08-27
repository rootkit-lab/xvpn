package main

import (
	"flag"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func issueCommand(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	action := args[0]
	org, slug, _, err := currentRepo()
	if err != nil && action != "help" {
		org, slug = "", ""
	}
	c, errClient := newClient()
	if errClient != nil && action != "help" {
		return errClient
	}
	switch action {
	case "list":
		fs := flag.NewFlagSet("xg issue list", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		state := fs.String("state", "", "open|closed")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "state", "repo")) != nil {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		path := "/projects/" + org + "/" + slug + "/issues"
		if s := strings.TrimSpace(*state); s != "" {
			path += "?status=" + url.QueryEscape(s)
		}
		var out any
		if err := c.request(http.MethodGet, path, nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "view":
		fs := flag.NewFlagSet("xg issue view", flag.ContinueOnError)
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
		if err := c.request(http.MethodGet, "/projects/"+org+"/"+slug+"/issues/"+pos[0], nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "create":
		fs := flag.NewFlagSet("xg issue create", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		title := fs.String("title", "", "título")
		body := fs.String("body", "", "corpo")
		bodyFile := fs.String("body-file", "", "arquivo markdown")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "title", "body", "body-file", "repo")) != nil {
			return errUsage
		}
		if strings.TrimSpace(*title) == "" {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		text, bodySet, bodyErr := readBodyFlag(*body, *bodyFile)
		if bodyErr != nil {
			return bodyErr
		}
		payload := map[string]any{"title": strings.TrimSpace(*title)}
		if bodySet {
			payload["body"] = text
		}
		var out any
		if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/issues", payload, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "close":
		fs := flag.NewFlagSet("xg issue close", flag.ContinueOnError)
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
		if err := c.request(http.MethodPatch, "/projects/"+org+"/"+slug+"/issues/"+pos[0], map[string]string{
			"status": "closed",
		}, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "comment":
		fs := flag.NewFlagSet("xg issue comment", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		body := fs.String("body", "", "texto")
		bodyFile := fs.String("body-file", "", "arquivo markdown")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "body", "body-file", "repo")) != nil {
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
		text, bodySet, bodyErr := readBodyFlag(*body, *bodyFile)
		if bodyErr != nil {
			return bodyErr
		}
		if !bodySet || strings.TrimSpace(text) == "" {
			return errUsage
		}
		var out any
		if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/issues/"+pos[0]+"/comments", map[string]string{
			"body": text,
		}, &out); err != nil {
			return err
		}
		return printJSON(out)
	default:
		return errUsage
	}
}
