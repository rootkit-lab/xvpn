package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func discussionCommand(args []string) error {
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
		fs := flag.NewFlagSet("xg discussion list", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		state := fs.String("state", "", "open|closed")
		category := fs.String("category", "", "general|ideas|q-and-a|show-and-tell|poll")
		answered := fs.String("answered", "", "true|false")
		sort := fs.String("sort", "", "newest|oldest|top|updated")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "state", "category", "answered", "sort", "repo")) != nil {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		path := "/projects/" + org + "/" + slug + "/discussions"
		q := url.Values{}
		if s := strings.TrimSpace(*state); s != "" {
			q.Set("status", s)
		}
		if c := strings.TrimSpace(*category); c != "" {
			q.Set("category", c)
		}
		if a := strings.TrimSpace(*answered); a != "" {
			q.Set("answered", a)
		}
		if s := strings.TrimSpace(*sort); s != "" {
			q.Set("sort", s)
		}
		if enc := q.Encode(); enc != "" {
			path += "?" + enc
		}
		var out any
		if err := c.request(http.MethodGet, path, nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "categories":
		fs := flag.NewFlagSet("xg discussion categories", flag.ContinueOnError)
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
		if err := c.request(http.MethodGet, "/projects/"+org+"/"+slug+"/discussions/categories", nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "view":
		fs := flag.NewFlagSet("xg discussion view", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		repo := fs.String("repo", "", "org/slug")
		jqExpr := fs.String("jq", "", "filtro jq")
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
		if err := c.request(http.MethodGet, "/projects/"+org+"/"+slug+"/discussions/"+pos[0], nil, &out); err != nil {
			return err
		}
		return printJSONJQ(out, *jqExpr)
	case "create":
		fs := flag.NewFlagSet("xg discussion create", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		title := fs.String("title", "", "título")
		body := fs.String("body", "", "corpo")
		bodyFile := fs.String("body-file", "", "arquivo markdown")
		category := fs.String("category", "general", "categoria")
		relatedIssue := fs.Uint("related-issue", 0, "issue relacionada")
		pollOpts := fs.String("poll-options", "", "opções separadas por |")
		repo := fs.String("repo", "", "org/slug")
		var images stringSlice
		fs.Var(&images, "image", "caminho de imagem (repetível)")
		if fs.Parse(reorderFlagArgs(args[1:], "title", "body", "body-file", "category", "related-issue", "poll-options", "repo", "image")) != nil {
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
		payload := map[string]any{
			"title":    strings.TrimSpace(*title),
			"category": strings.TrimSpace(*category),
		}
		if bodySet {
			payload["body"] = text
		}
		if *relatedIssue > 0 {
			n := uint(*relatedIssue)
			payload["related_issue_number"] = n
		}
		if po := strings.TrimSpace(*pollOpts); po != "" {
			opts := strings.Split(po, "|")
			clean := make([]string, 0, len(opts))
			for _, o := range opts {
				o = strings.TrimSpace(o)
				if o != "" {
					clean = append(clean, o)
				}
			}
			if len(clean) > 0 {
				payload["poll_options"] = clean
			}
		}
		var out map[string]any
		if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/discussions", payload, &out); err != nil {
			return err
		}
		if len(images) > 0 {
			num, err := discussionNumberFrom(out)
			if err != nil {
				return err
			}
			md, err := c.uploadDiscussionImages(org, slug, num, images)
			if err != nil {
				_ = printJSON(out)
				return err
			}
			newBody := appendMarkdownImages(text, md)
			if err := c.request(http.MethodPatch, "/projects/"+org+"/"+slug+"/discussions/"+strconv.FormatUint(uint64(num), 10), map[string]any{
				"body": newBody,
			}, &out); err != nil {
				return err
			}
		}
		return printJSON(out)
	case "edit":
		fs := flag.NewFlagSet("xg discussion edit", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		title := fs.String("title", "", "título")
		body := fs.String("body", "", "corpo")
		bodyFile := fs.String("body-file", "", "arquivo markdown")
		category := fs.String("category", "", "categoria")
		state := fs.String("state", "", "open|closed")
		relatedIssue := fs.String("related-issue", "", "número ou 0 limpa")
		pinned := fs.String("pinned", "", "true|false")
		locked := fs.String("locked", "", "true|false")
		repo := fs.String("repo", "", "org/slug")
		var images stringSlice
		fs.Var(&images, "image", "caminho de imagem (repetível)")
		if fs.Parse(reorderFlagArgs(args[1:], "title", "body", "body-file", "category", "state", "related-issue", "pinned", "locked", "repo", "image")) != nil {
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
		if c := strings.TrimSpace(*category); c != "" {
			payload["category"] = c
		}
		if s := strings.TrimSpace(*state); s != "" {
			payload["status"] = s
		}
		if ri := strings.TrimSpace(*relatedIssue); ri != "" {
			n, parseErr := parseUintArg(ri)
			if parseErr != nil {
				return parseErr
			}
			if n == 0 {
				payload["clear_related_issue"] = true
			} else {
				payload["related_issue_number"] = n
			}
		}
		if p := strings.TrimSpace(*pinned); p != "" {
			payload["pinned"] = p == "true"
		}
		if l := strings.TrimSpace(*locked); l != "" {
			payload["locked"] = l == "true"
		}
		discNum := pos[0]
		n, nErr := parseUintArg(discNum)
		if nErr != nil {
			return nErr
		}
		if len(images) > 0 {
			md, upErr := c.uploadDiscussionImages(org, slug, n, images)
			if upErr != nil {
				return upErr
			}
			baseBody := text
			if !bodySet {
				var cur map[string]any
				if err := c.request(http.MethodGet, "/projects/"+org+"/"+slug+"/discussions/"+discNum, nil, &cur); err != nil {
					return err
				}
				if b, ok := cur["body"].(string); ok {
					baseBody = b
				}
			}
			payload["body"] = appendMarkdownImages(baseBody, md)
		}
		if len(payload) == 0 {
			return errUsage
		}
		var out any
		if err := c.request(http.MethodPatch, "/projects/"+org+"/"+slug+"/discussions/"+discNum, payload, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "close", "pin", "lock":
		fs := flag.NewFlagSet("xg discussion "+action, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		repo := fs.String("repo", "", "org/slug")
		unpin := fs.Bool("unpin", false, "desafixar (só pin)")
		unlock := fs.Bool("unlock", false, "desbloquear (só lock)")
		if fs.Parse(reorderFlagArgs(args[1:], "repo", "unpin", "unlock")) != nil {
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
		switch action {
		case "close":
			payload["status"] = "closed"
		case "pin":
			payload["pinned"] = !*unpin
		case "lock":
			payload["locked"] = !*unlock
		}
		var out any
		if err := c.request(http.MethodPatch, "/projects/"+org+"/"+slug+"/discussions/"+pos[0], payload, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "vote":
		fs := flag.NewFlagSet("xg discussion vote", flag.ContinueOnError)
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
		if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/discussions/"+pos[0]+"/vote", nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "answer":
		fs := flag.NewFlagSet("xg discussion answer", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		messageID := fs.Uint("message-id", 0, "id do comentário")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "message-id", "repo")) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 1 || *messageID == 0 {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		var out any
		if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/discussions/"+pos[0]+"/answer", map[string]any{
			"message_id": uint(*messageID),
		}, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "poll-vote":
		fs := flag.NewFlagSet("xg discussion poll-vote", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		optionID := fs.Uint("option-id", 0, "id da opção")
		repo := fs.String("repo", "", "org/slug")
		if fs.Parse(reorderFlagArgs(args[1:], "option-id", "repo")) != nil {
			return errUsage
		}
		pos := fs.Args()
		if len(pos) != 1 || *optionID == 0 {
			return errUsage
		}
		org, slug, err = resolveRepo(*repo, org, slug)
		if err != nil {
			return err
		}
		var out any
		if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/discussions/"+pos[0]+"/poll/vote", map[string]any{
			"option_id": uint(*optionID),
		}, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "comment":
		fs := flag.NewFlagSet("xg discussion comment", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		body := fs.String("body", "", "texto")
		bodyFile := fs.String("body-file", "", "arquivo markdown")
		asCursor := fs.Bool("cursor", false, "atribuir opinião a Cursor (<modelo>)")
		model := fs.String("model", "", "nome do modelo (default: CURSOR_MODEL)")
		repo := fs.String("repo", "", "org/slug")
		var images stringSlice
		fs.Var(&images, "image", "caminho de imagem (repetível)")
		if fs.Parse(reorderFlagArgs(args[1:], "body", "body-file", "cursor", "model", "repo", "image")) != nil {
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
		if (!bodySet || strings.TrimSpace(text) == "") && len(images) == 0 {
			return errUsage
		}
		if len(images) > 0 {
			n, nErr := parseUintArg(pos[0])
			if nErr != nil {
				return nErr
			}
			md, upErr := c.uploadDiscussionImages(org, slug, n, images)
			if upErr != nil {
				return upErr
			}
			text = appendMarkdownImages(text, md)
		}
		var out any
		payload := map[string]string{"body": text}
		if *asCursor {
			payload["agent_label"] = cursorAgentLabel(*model)
		}
		if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/discussions/"+pos[0]+"/comments", payload, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "search":
		return discussionSearchCommand(c, org, slug, args[1:])
	default:
		return errUsage
	}
}

func discussionNumberFrom(out map[string]any) (uint, error) {
	switch v := out["number"].(type) {
	case float64:
		if v <= 0 {
			return 0, fmt.Errorf("discussion sem number")
		}
		return uint(v), nil
	case json.Number:
		n, err := v.Int64()
		if err != nil || n <= 0 {
			return 0, fmt.Errorf("discussion sem number")
		}
		return uint(n), nil
	default:
		return 0, fmt.Errorf("discussion sem number")
	}
}

func (c *client) uploadDiscussionImages(org, slug string, discussionNumber uint, paths []string) ([]string, error) {
	if discussionNumber == 0 {
		return nil, fmt.Errorf("discussion inválida")
	}
	base := fmt.Sprintf("/projects/%s/%s/discussions/%d/attachments", org, slug, discussionNumber)
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		att, err := c.uploadDiscussionAttachment(base, p)
		if err != nil {
			return out, err
		}
		name := att.Name
		if name == "" {
			name = filepath.Base(p)
		}
		out = append(out, fmt.Sprintf("![%s](%s)", name, att.URL))
	}
	return out, nil
}

func (c *client) uploadDiscussionAttachment(apiPath, filePath string) (issueAttUpload, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return issueAttUpload{}, err
	}
	defer f.Close()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", filepath.Base(filePath))
	if err != nil {
		return issueAttUpload{}, err
	}
	if _, err := io.Copy(part, f); err != nil {
		return issueAttUpload{}, err
	}
	if err := w.Close(); err != nil {
		return issueAttUpload{}, err
	}

	req, err := http.NewRequest(http.MethodPost, c.base+"/api"+apiPath, &buf)
	if err != nil {
		return issueAttUpload{}, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return issueAttUpload{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return issueAttUpload{}, fmt.Errorf("upload %d: %s", resp.StatusCode, strings.TrimSpace(string(b)))
	}
	var att issueAttUpload
	if err := json.NewDecoder(resp.Body).Decode(&att); err != nil {
		return issueAttUpload{}, err
	}
	return att, nil
}

func discussionSearchCommand(c *client, org, slug string, args []string) error {
	fs := flag.NewFlagSet("xg discussion search", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	query := fs.String("query", "", "texto")
	limit := fs.Int("limit", 20, "máximo")
	repo := fs.String("repo", "", "org/slug")
	if fs.Parse(reorderFlagArgs(args, "query", "limit", "repo")) != nil {
		return errUsage
	}
	if strings.TrimSpace(*query) == "" {
		return errUsage
	}
	var err error
	org, slug, err = resolveRepo(*repo, org, slug)
	if err != nil {
		return err
	}
	path := "/projects/" + org + "/" + slug + "/discussions?q=" + url.QueryEscape(strings.TrimSpace(*query))
	var out struct {
		Items []map[string]any `json:"items"`
	}
	if err := c.request(http.MethodGet, path, nil, &out); err != nil {
		return err
	}
	items := out.Items
	if *limit > 0 && len(items) > *limit {
		items = items[:*limit]
	}
	return printJSON(map[string]any{"items": items})
}

func cursorAgentLabel(model string) string {
	model = strings.TrimSpace(model)
	if model == "" {
		model = strings.TrimSpace(os.Getenv("CURSOR_MODEL"))
	}
	if model == "" {
		model = strings.TrimSpace(os.Getenv("CURSOR_AGENT_MODEL"))
	}
	if model == "" {
		model = "Agent"
	}
	return "Cursor (" + model + ")"
}
