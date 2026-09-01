package main

import (
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func projectCommand(args []string) error {
	if len(args) == 0 {
		return errUsage
	}
	if args[0] == "item" {
		return projectItemCommand(args[1:])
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
		fs := flag.NewFlagSet("xg project list", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "repo")) != nil {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		var out any
		if err := c.request(http.MethodGet, "/projects/"+org+"/"+slug+"/work-projects", nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "view":
		fs := flag.NewFlagSet("xg project view", flag.ContinueOnError)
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
		if err := c.requestWithRetry(http.MethodGet, "/projects/"+org+"/"+slug+"/work-projects/"+pos[0], nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "create":
		fs := flag.NewFlagSet("xg project create", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		title := fs.String("title", "", "título do board")
		template := fs.String("template", "", "kanban|board|table|bug|roadmap")
		description := fs.String("description", "", "descrição")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "title", "template", "description", "repo")) != nil {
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
		if t := strings.TrimSpace(*template); t != "" {
			payload["template"] = t
		}
		if d := strings.TrimSpace(*description); d != "" {
			payload["description"] = d
		}
		var out any
		if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/work-projects", payload, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "delete":
		fs := flag.NewFlagSet("xg project delete", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		yes := fs.Bool("yes", false, "confirma sem prompt")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "yes", "repo")) != nil {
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
		if !*yes {
			return fmt.Errorf("confirme com --yes (apaga project %s/%s/%s)", org, slug, pos[0])
		}
		return c.request(http.MethodDelete, "/projects/"+org+"/"+slug+"/work-projects/"+pos[0], nil, nil)
	default:
		return errUsage
	}
}
