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

// stringSlice collects repeatable --image PATH flags.
type stringSlice []string

func (s *stringSlice) String() string {
	if s == nil {
		return ""
	}
	return strings.Join(*s, ",")
}

func (s *stringSlice) Set(value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return fmt.Errorf("image path vazio")
	}
	*s = append(*s, value)
	return nil
}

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
		var images stringSlice
		fs.Var(&images, "image", "caminho de imagem (repetível)")
		if fs.Parse(reorderFlagArgs(args[1:], "title", "body", "body-file", "labels", "assignee", "parent", "milestone", "repo", "image")) != nil {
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
		var out map[string]any
		if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/issues", payload, &out); err != nil {
			return err
		}
		if len(images) > 0 {
			num, err := issueNumberFrom(out)
			if err != nil {
				return err
			}
			md, err := c.uploadIssueImages(org, slug, num, images)
			if err != nil {
				_ = printJSON(out)
				return err
			}
			newBody := appendMarkdownImages(text, md)
			if err := c.request(http.MethodPatch, "/projects/"+org+"/"+slug+"/issues/"+strconv.FormatUint(uint64(num), 10), map[string]any{
				"body": newBody,
			}, &out); err != nil {
				return err
			}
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
		var images stringSlice
		fs.Var(&images, "image", "caminho de imagem (repetível)")
		if fs.Parse(reorderFlagArgs(args[1:], "title", "body", "body-file", "labels", "assignee", "milestone", "state", "repo", "image")) != nil {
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
		if len(payload) == 0 && len(images) == 0 {
			return errUsage
		}
		issueNum := pos[0]
		n, nErr := parseUintArg(issueNum)
		if nErr != nil {
			return nErr
		}
		if len(images) > 0 {
			md, upErr := c.uploadIssueImages(org, slug, n, images)
			if upErr != nil {
				return upErr
			}
			baseBody := text
			if !bodySet {
				var cur map[string]any
				if err := c.request(http.MethodGet, "/projects/"+org+"/"+slug+"/issues/"+issueNum, nil, &cur); err != nil {
					return err
				}
				if b, ok := cur["body"].(string); ok {
					baseBody = b
				}
			}
			payload["body"] = appendMarkdownImages(baseBody, md)
		}
		var out any
		if err := c.request(http.MethodPatch, "/projects/"+org+"/"+slug+"/issues/"+issueNum, payload, &out); err != nil {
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
	case "comments":
		fs := flag.NewFlagSet("xg issue comments", flag.ContinueOnError)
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
		if err := c.request(http.MethodGet, "/projects/"+org+"/"+slug+"/issues/"+pos[0]+"/comments", nil, &out); err != nil {
			return err
		}
		return printJSON(out)
	case "comment":
		fs := flag.NewFlagSet("xg issue comment", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		body := fs.String("body", "", "texto")
		bodyFile := fs.String("body-file", "", "arquivo markdown")
		repo := fs.String("repo", "", "org/slug")
		asCursor := fs.Bool("cursor", false, "publicar como Cursor (<modelo>)")
		model := fs.String("model", "", "slug do modelo (com --cursor)")
		var images stringSlice
		fs.Var(&images, "image", "caminho de imagem (repetível)")
		if fs.Parse(reorderFlagArgs(args[1:], "body", "body-file", "repo", "image", "cursor", "model")) != nil {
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
			md, upErr := c.uploadIssueImages(org, slug, n, images)
			if upErr != nil {
				return upErr
			}
			text = appendMarkdownImages(text, md)
		}
		payload := map[string]string{"body": text}
		if *asCursor {
			payload["agent_label"] = cursorAgentLabel(*model)
		}
		var out any
		if err := c.request(http.MethodPost, "/projects/"+org+"/"+slug+"/issues/"+pos[0]+"/comments", payload, &out); err != nil {
			return err
		}
		return printJSON(out)
	default:
		return errUsage
	}
}

func issueNumberFrom(out map[string]any) (uint, error) {
	switch v := out["number"].(type) {
	case float64:
		if v <= 0 {
			return 0, fmt.Errorf("issue sem number")
		}
		return uint(v), nil
	case json.Number:
		n, err := v.Int64()
		if err != nil || n <= 0 {
			return 0, fmt.Errorf("issue sem number")
		}
		return uint(n), nil
	default:
		return 0, fmt.Errorf("issue sem number")
	}
}

func appendMarkdownImages(body string, lines []string) string {
	if len(lines) == 0 {
		return body
	}
	block := strings.Join(lines, "\n")
	body = strings.TrimRight(body, "\n")
	if body == "" {
		return block
	}
	return body + "\n\n" + block
}

func (c *client) uploadIssueImages(org, slug string, issueNumber uint, paths []string) ([]string, error) {
	if issueNumber == 0 {
		return nil, fmt.Errorf("issue inválida")
	}
	base := fmt.Sprintf("/projects/%s/%s/issues/%d/attachments", org, slug, issueNumber)
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		att, err := c.uploadIssueAttachment(base, p)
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

type issueAttUpload struct {
	ID   uint   `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
}

func (c *client) uploadIssueAttachment(apiPath, filePath string) (issueAttUpload, error) {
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
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", w.FormDataContentType())
	res, err := c.http.Do(req)
	if err != nil {
		return issueAttUpload{}, fmt.Errorf("%w: provider indisponível: %v", errAuth, err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if res.StatusCode >= 300 {
		he := &httpError{status: res.StatusCode, body: strings.TrimSpace(string(data))}
		switch {
		case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
			return issueAttUpload{}, fmt.Errorf("%w: %v", errAuth, he)
		case res.StatusCode == http.StatusNotFound:
			return issueAttUpload{}, fmt.Errorf("%w: %v", errNotFound, he)
		default:
			return issueAttUpload{}, he
		}
	}
	var att issueAttUpload
	if err := json.Unmarshal(data, &att); err != nil {
		return issueAttUpload{}, err
	}
	if att.URL == "" {
		return issueAttUpload{}, fmt.Errorf("upload sem url")
	}
	return att, nil
}
