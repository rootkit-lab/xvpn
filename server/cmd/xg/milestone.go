package main

import (
	"flag"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func milestoneCommand(args []string) error {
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
		fs := flag.NewFlagSet("xg milestone list", flag.ContinueOnError)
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
		path := "/projects/" + org + "/" + slug + "/milestones"
		if s := strings.TrimSpace(*state); s != "" {
			path += "?status=" + url.QueryEscape(s)
		}
		var out any
		if err := c.request(http.MethodGet, path, nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "create":
		fs := flag.NewFlagSet("xg milestone create", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		title := fs.String("title", "", "título")
		description := fs.String("description", "", "descrição")
		dueOn := fs.String("due-on", "", "YYYY-MM-DD")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "title", "description", "due-on", "repo")) != nil {
			return errUsage
		}
		if strings.TrimSpace(*title) == "" {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		payload := map[string]string{"title": strings.TrimSpace(*title)}
		if d := strings.TrimSpace(*description); d != "" {
			payload["description"] = d
		}
		if d := strings.TrimSpace(*dueOn); d != "" {
			payload["due_on"] = d
		}
		var out any
		if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/milestones", payload, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "close":
		fs := flag.NewFlagSet("xg milestone close", flag.ContinueOnError)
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
		if err := c.request(http.MethodPatch, "/projects/"+org+"/"+slug+"/milestones/"+pos[0], map[string]string{
			"status": "closed",
		}, &out); err != nil {
			return err
		}
		return printJSON(out)
	default:
		return errUsage
	}
}
