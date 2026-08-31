package main

import (
	"flag"
	"io"
	"net/http"
	"net/url"
	"strings"
)

func wikiSearchCommand(c *client, org, slug string, args []string) error {
	fs := flag.NewFlagSet("xg wiki search", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	query := fs.String("query", "", "texto em title/content")
	repo := fs.String("repo", "", "org/slug")
	limit := fs.Int("limit", 10, "máximo de resultados")
	if fs.Parse(reorderFlagArgs(args, "query", "repo", "limit")) != nil {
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
	var listOut any
	if err := c.request(http.MethodGet, "/projects/"+org+"/"+slug+"/wiki", nil, &listOut); err != nil {
		return err
	}
	pages := wikiPageNames(listOut)
	qLower := strings.ToLower(q)
	var matches []map[string]any
	for _, page := range pages {
		titleLower := strings.ToLower(page)
		if strings.Contains(titleLower, qLower) {
			matches = append(matches, map[string]any{
				"page":    page,
				"match":   "title",
				"snippet": page,
			})
			if *limit > 0 && len(matches) >= *limit {
				break
			}
			continue
		}
		pageEsc := url.PathEscape(page)
		var viewOut any
		if err := c.request(http.MethodGet, "/projects/"+org+"/"+slug+"/wiki/"+pageEsc, nil, &viewOut); err != nil {
			continue
		}
		content := strings.ToLower(wikiContent(viewOut))
		if !strings.Contains(content, qLower) {
			continue
		}
		snippet := wikiSnippet(wikiContent(viewOut), q, 240)
		matches = append(matches, map[string]any{
			"page":    page,
			"match":   "content",
			"snippet": snippet,
		})
		if *limit > 0 && len(matches) >= *limit {
			break
		}
	}
	out := map[string]any{
		"query": q,
		"repo":  org + "/" + slug,
		"count": len(matches),
		"items": matches,
	}
	return printJSON(out)
}

func wikiPageNames(listOut any) []string {
	root, ok := listOut.(map[string]any)
	if !ok {
		return nil
	}
	raw, ok := root["items"].([]any)
	if !ok {
		return nil
	}
	var names []string
	for _, v := range raw {
		switch t := v.(type) {
		case string:
			names = append(names, t)
		case map[string]any:
			if page := stringField(t, "page"); page != "" {
				names = append(names, page)
			} else if title := stringField(t, "title"); title != "" {
				names = append(names, title)
			} else if name := stringField(t, "name"); name != "" {
				names = append(names, name)
			} else if page := stringField(t, "page"); page != "" {
				names = append(names, page)
			}
		}
	}
	return names
}

func wikiContent(viewOut any) string {
	if m, ok := viewOut.(map[string]any); ok {
		if c := stringField(m, "content"); c != "" {
			return c
		}
	}
	return ""
}

func wikiSnippet(content, query string, max int) string {
	content = strings.TrimSpace(content)
	if content == "" {
		return ""
	}
	lower := strings.ToLower(content)
	idx := strings.Index(lower, strings.ToLower(query))
	if idx < 0 {
		if len(content) > max {
			return content[:max] + "…"
		}
		return content
	}
	start := idx - max/4
	if start < 0 {
		start = 0
	}
	end := idx + len(query) + max/2
	if end > len(content) {
		end = len(content)
	}
	s := content[start:end]
	if start > 0 {
		s = "…" + s
	}
	if end < len(content) {
		s += "…"
	}
	return s
}
