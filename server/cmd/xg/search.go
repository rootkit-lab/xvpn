package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func issueSearchCommand(c *client, org, slug string, args []string) error {
	fs := flag.NewFlagSet("xg issue search", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	query := fs.String("query", "", "texto em title/body")
	state := fs.String("state", "all", "open|closed|all")
	repo := fs.String("repo", "", "org/slug")
	limit := fs.Int("limit", 20, "máximo de resultados")
	if fs.Parse(reorderFlagArgs(args, "query", "state", "repo", "limit")) != nil {
		return errUsage
	}
	q := strings.TrimSpace(*query)
	if q == "" {
		return errUsage
	}
	var err error
	org, slug, err = resolveRepo(*repo, org, slug)
	if err != nil {
		return err
	}
	items, err := fetchIssuesForSearch(c, org, slug, strings.TrimSpace(*state))
	if err != nil {
		return err
	}
	qLower := strings.ToLower(q)
	var matches []any
	for _, it := range items {
		title := strings.ToLower(stringField(it, "title"))
		body := strings.ToLower(stringField(it, "body"))
		if !strings.Contains(title, qLower) && !strings.Contains(body, qLower) {
			continue
		}
		matches = append(matches, compactIssue(it))
		if *limit > 0 && len(matches) >= *limit {
			break
		}
	}
	out := map[string]any{
		"query":     q,
		"repo":      org + "/" + slug,
		"count":     len(matches),
		"items":     matches,
		"truncated": *limit > 0 && len(matches) >= *limit,
	}
	return printJSON(out)
}

func fetchIssuesForSearch(c *client, org, slug, state string) ([]map[string]any, error) {
	switch state {
	case "", "all":
		open, err := fetchIssueList(c, org, slug, "open")
		if err != nil {
			return nil, err
		}
		closed, err := fetchIssueList(c, org, slug, "closed")
		if err != nil {
			return nil, err
		}
		return append(open, closed...), nil
	default:
		return fetchIssueList(c, org, slug, state)
	}
}

func fetchIssueList(c *client, org, slug, state string) ([]map[string]any, error) {
	path := "/projects/" + org + "/" + slug + "/issues"
	if s := strings.TrimSpace(state); s != "" && s != "all" {
		path += "?status=" + url.QueryEscape(s)
	}
	var out any
	if err := c.request(http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return issueItemsFromList(out)
}

func issueItemsFromList(out any) ([]map[string]any, error) {
	root, ok := out.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("resposta issue list inválida")
	}
	raw, ok := root["items"].([]any)
	if !ok {
		return nil, nil
	}
	items := make([]map[string]any, 0, len(raw))
	for _, v := range raw {
		m, ok := v.(map[string]any)
		if ok {
			items = append(items, m)
		}
	}
	return items, nil
}

func compactIssue(it map[string]any) map[string]any {
	out := map[string]any{}
	for _, k := range []string{"number", "title", "status", "labels", "milestone", "milestone_title", "html_url", "created_at"} {
		if v, ok := it[k]; ok {
			out[k] = v
		}
	}
	body := stringField(it, "body")
	if len(body) > 400 {
		out["body_preview"] = body[:400] + "…"
	} else if body != "" {
		out["body_preview"] = body
	}
	return out
}

func stringField(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case json.Number:
		return t.String()
	default:
		return fmt.Sprint(t)
	}
}

func intField(m map[string]any, key string) int {
	s := stringField(m, key)
	if s == "" {
		return 0
	}
	n, _ := strconv.Atoi(s)
	return n
}
