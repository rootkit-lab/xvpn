package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestIssueHygieneChecklistHeuristics(t *testing.T) {
	body := `## Objetivo
x

## Escopo
- [ ] a

## Wireframe
_N/A — sem UI_

## Critério de aceite
ok

## Como melhorar?
- [ ] y
`
	out := issueHygieneChecklist("feat: x", body)
	if !strings.Contains(out, issueHygieneMarker) {
		t.Fatal("marker ausente")
	}
	if !strings.Contains(out, "- [x] Secção **Objetivo**") {
		t.Fatalf("objetivo: %s", out)
	}
	if !strings.Contains(out, "- [x] **Wireframe**") {
		t.Fatalf("wire: %s", out)
	}
	if !strings.Contains(out, "- [ ] Dedup") {
		t.Fatalf("dedup deve ficar aberto: %s", out)
	}
}

func TestIssueHygieneBotPostsOnCreate(t *testing.T) {
	app, _ := newTestApp(t)
	createTestUser(t, app, "admin", "senha-forte-123")
	router := NewRouter(app)
	tok := loginAndGetToken(t, app, router, "admin", "senha-forte-123")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "hyg", Name: "Hyg"}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("project %d: %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/hyg/issues", map[string]any{
		"title": "feat: hygiene",
		"body":  "## Objetivo\n\nok\n\n## Wireframe\n\n_N/A — sem UI_\n",
	}, tok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("issue %d: %s", rec.Code, rec.Body.String())
	}
	var issue map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &issue)
	num := uint(issue["number"].(float64))

	path := "/api/projects/xcorp/hyg/issues/" + strconv.FormatUint(uint64(num), 10) + "/comments"
	rec = doJSON(t, router, http.MethodGet, path, nil, tok)
	if rec.Code != http.StatusOK {
		t.Fatalf("comments %d: %s", rec.Code, rec.Body.String())
	}
	var listed struct {
		Items []issueCommentJSON `json:"items"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listed)
	found := false
	for _, c := range listed.Items {
		if c.Author == "xbot" && strings.Contains(c.Body, issueHygieneMarker) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("esperava comentário xbot hygiene, got %+v", listed.Items)
	}

	bot, err := app.ensureXbotUser()
	if err != nil {
		t.Fatal(err)
	}
	if bot.Role != store.RoleBot {
		t.Fatalf("role=%q", bot.Role)
	}
}
