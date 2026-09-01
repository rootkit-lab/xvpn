package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func projectItemCommand(args []string) error {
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
	case "add":
		fs := flag.NewFlagSet("xg project item add", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		title := fs.String("title", "", "título (draft)")
		issue := fs.Uint("issue", 0, "número da issue")
		mr := fs.Uint("mr", 0, "número do PR")
		column := fs.String("column", "", "coluna do board")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "title", "issue", "mr", "column", "repo")) != nil {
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
		if *issue > 0 {
			n := uint(*issue)
			payload["issue"] = n
		}
		if *mr > 0 {
			n := uint(*mr)
			payload["mr"] = n
		}
		if c := strings.TrimSpace(*column); c != "" {
			payload["column"] = c
		}
		if len(payload) == 0 {
			return errUsage
		}
		var out any
		path := "/projects/" + org + "/" + slug + "/work-projects/" + pos[0] + "/items"
		if err := c.requestWithRetry(http.MethodPost, path, payload, &out); err != nil {
			// Idempotent add: first attempt may have succeeded (502 lost the 201) → 409.
			if *issue > 0 && errors.Is(err, errBlocked) {
				if existing, findErr := c.findWorkItemByIssue(org, slug, pos[0], uint(*issue)); findErr == nil {
					return printJSON(existing)
				}
			}
			return err
		}
		return printJSON(out)
	case "move":
		fs := flag.NewFlagSet("xg project item move", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		column := fs.String("column", "", "coluna do board")
		position := fs.Int("position", -1, "posição na coluna")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "column", "position", "repo")) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 2 {
			return errUsage
		}
		if strings.TrimSpace(*column) == "" && *position < 0 {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		payload := map[string]any{}
		if c := strings.TrimSpace(*column); c != "" {
			payload["column"] = c
		}
		if *position >= 0 {
			payload["position"] = *position
		}
		var out any
		path := "/projects/" + org + "/" + slug + "/work-projects/" + pos[0] + "/items/" + pos[1]
		if err := c.requestWithRetry(http.MethodPatch, path, payload, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "remove":
		fs := flag.NewFlagSet("xg project item remove", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "repo")) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 2 {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		path := "/projects/" + org + "/" + slug + "/work-projects/" + pos[0] + "/items/" + pos[1]
		return c.requestWithRetry(http.MethodDelete, path, nil, nil)
	default:
		return errUsage
	}
}

// findWorkItemByIssue loads the board and returns the card for issue N (idempotent add).
func (c *client) findWorkItemByIssue(org, slug, projectN string, issue uint) (any, error) {
	var wp struct {
		Items []map[string]any `json:"items"`
	}
	path := "/projects/" + org + "/" + slug + "/work-projects/" + projectN
	if err := c.requestWithRetry(http.MethodGet, path, nil, &wp); err != nil {
		return nil, err
	}
	for _, it := range wp.Items {
		raw, ok := it["issue"]
		if !ok || raw == nil {
			continue
		}
		n, ok := asUint(raw)
		if ok && n == issue {
			return it, nil
		}
	}
	return nil, fmt.Errorf("%w: issue #%d não está no project %s", errNotFound, issue, projectN)
}

func asUint(v any) (uint, bool) {
	switch n := v.(type) {
	case float64:
		if n < 0 {
			return 0, false
		}
		return uint(n), true
	case int:
		if n < 0 {
			return 0, false
		}
		return uint(n), true
	case uint:
		return n, true
	default:
		return 0, false
	}
}
