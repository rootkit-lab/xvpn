package main

import (
	"flag"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func wikiCommand(args []string) error {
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
		fs := flag.NewFlagSet("xg wiki list", flag.ContinueOnError)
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
		if err := c.request(http.MethodGet, "/projects/"+org+"/"+slug+"/wiki", nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "view":
		fs := flag.NewFlagSet("xg wiki view", flag.ContinueOnError)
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
		page := url.PathEscape(pos[0])
		var out any
		if err := c.request(http.MethodGet, "/projects/"+org+"/"+slug+"/wiki/"+page, nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "create", "edit":
		fs := flag.NewFlagSet("xg wiki "+action, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		body := fs.String("body", "", "markdown")
		bodyFile := fs.String("body-file", "", "arquivo markdown")
		message := fs.String("message", "", "mensagem de commit")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "body", "body-file", "message", "repo")) != nil {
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
		if !bodySet {
			return errUsage
		}
		payload := map[string]string{"content": text}
		if m := strings.TrimSpace(*message); m != "" {
			payload["message"] = m
		}
		page := url.PathEscape(pos[0])
		var out any
		if err := c.request(http.MethodPut, "/projects/"+org+"/"+slug+"/wiki/"+page, payload, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "search":
		return wikiSearchCommand(c, org, slug, args[1:])
	case "delete":
		fs := flag.NewFlagSet("xg wiki delete", flag.ContinueOnError)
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
		page := url.PathEscape(pos[0])
		var out any
		if err := c.request(http.MethodDelete, "/projects/"+org+"/"+slug+"/wiki/"+page, nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	default:
		return errUsage
	}
}
