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
		label := fs.String("label", "", "filtrar por label")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "state", "label", "repo")) != nil {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		path := "/projects/" + org + "/" + slug + "/issues"
		q := url.Values{}
		if s := strings.TrimSpace(*state); s != "" {
			q.Set("status", s)
		}
		if lb := strings.TrimSpace(*label); lb != "" {
			q.Set("label", lb)
		}
		if enc := q.Encode(); enc != "" {
			path += "?" + enc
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
		jqExpr := fs.String("jq", "", "filtro jq (ex.: .status)")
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
		if err := c.request(http.MethodGet, "/projects/"+org+"/"+slug+"/issues/"+pos[0], nil, &out); err != nil {
			return err
		}
		return printJSONJQ(out, *jqExpr)
	case "create":
		fs := flag.NewFlagSet("xg issue create", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		title := fs.String("title", "", "título")
		body := fs.String("body", "", "corpo")
		bodyFile := fs.String("body-file", "", "arquivo markdown")
		labels := fs.String("labels", "", "labels separadas por vírgula")
		assignees := fs.String("assignee", "", "assignees separados por vírgula")
		parent := fs.Uint("parent", 0, "issue pai (sub-issue)")
		milestone := fs.Uint("milestone", 0, "número do milestone")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "title", "body", "body-file", "labels", "assignee", "parent", "milestone", "repo")) != nil {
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
		if lbs := splitCSV(*labels); len(lbs) > 0 {
			payload["labels"] = lbs
		}
		if asg := splitCSV(*assignees); len(asg) > 0 {
			payload["assignees"] = asg
		}
		if *parent > 0 {
			n := uint(*parent)
			payload["parent_id"] = n
		}
		if *milestone > 0 {
			n := uint(*milestone)
			payload["milestone"] = n
		}
		var out any
		if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/issues", payload, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "edit":
		fs := flag.NewFlagSet("xg issue edit", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		title := fs.String("title", "", "título")
		body := fs.String("body", "", "corpo")
		bodyFile := fs.String("body-file", "", "arquivo markdown")
		labels := fs.String("labels", "", "labels separadas por vírgula")
		assignees := fs.String("assignee", "", "assignees separados por vírgula")
		milestone := fs.String("milestone", "", "número do milestone (0 limpa)")
		state := fs.String("state", "", "open|closed")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "title", "body", "body-file", "labels", "assignee", "milestone", "state", "repo")) != nil {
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
		text, bodySet, bodyErr := readBodyFlag(*body, *bodyFile)
		if bodyErr != nil {
			return bodyErr
		}
		if bodySet {
			payload["body"] = text
		}
		if *labels != "" {
			payload["labels"] = splitCSV(*labels)
		}
		if *assignees != "" {
			payload["assignees"] = splitCSV(*assignees)
		}
		if ms := strings.TrimSpace(*milestone); ms != "" {
			n, parseErr := parseUintArg(ms)
			if parseErr != nil {
				return parseErr
			}
			payload["milestone"] = n
		}
		if s := strings.TrimSpace(*state); s != "" {
			payload["status"] = s
		}
		if len(payload) == 0 {
			return errUsage
		}
		var out any
		if err := c.request(http.MethodPatch, "/projects/"+org+"/"+slug+"/issues/"+pos[0], payload, &out); err != nil {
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
	case "search":
		return issueSearchCommand(c, org, slug, args[1:])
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
