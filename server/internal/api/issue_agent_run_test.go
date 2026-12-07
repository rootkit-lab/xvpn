package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestAssignBotCreatesIssueAgentRun_HumanDoesNot(t *testing.T) {
	app, _ := newTestApp(t)
	app.Config.GitDir = t.TempDir()
	router := NewRouter(app)
	adminTok, _, alice := seedLabWithAlice(t, app, router, store.ProjectRoleDeveloper)

	var lab store.Project
	if err := app.Store.DB.Where("slug = ?", "lab").First(&lab).Error; err != nil {
		t.Fatal(err)
	}

	bot := store.User{Username: "ci-bot", PasswordHash: "x", Role: store.RoleBot}
	if err := app.Store.DB.Create(&bot).Error; err != nil {
		t.Fatal(err)
	}
	if err := app.Store.DB.Create(&store.ProjectMember{
		ProjectID: lab.ID, UserID: bot.ID, Role: store.ProjectRoleDeveloper,
	}).Error; err != nil {
		t.Fatal(err)
	}

	rec := doJSON(t, router, http.MethodPost, "/api/projects/xcorp/lab/issues",
		createIssueRequest{Title: "chore: human assign"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created issueJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	rec = doJSON(t, router, http.MethodPatch, "/api/projects/xcorp/lab/issues/"+fmt.Sprint(created.Number),
		patchIssueRequest{Assignees: []string{alice.Username}}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("assign human: %d %s", rec.Code, rec.Body.String())
	}
	var nHuman int64
	_ = app.Store.DB.Model(&store.IssueAgentRun{}).Where("issue_number = ?", created.Number).Count(&nHuman).Error
	if nHuman != 0 {
		t.Fatalf("human assign criou %d runs", nHuman)
	}

	rec = doJSON(t, router, http.MethodPatch, "/api/projects/xcorp/lab/issues/"+fmt.Sprint(created.Number),
		patchIssueRequest{Assignees: []string{bot.Username}}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("assign bot: %d %s", rec.Code, rec.Body.String())
	}
	var runs []store.IssueAgentRun
	if err := app.Store.DB.Where("project_id = ? AND issue_number = ? AND bot_user_id = ?",
		lab.ID, created.Number, bot.ID).Find(&runs).Error; err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("esperava 1 run, got %d", len(runs))
	}
	if runs[0].PublicID == "" || runs[0].IdempotencyKey == "" {
		t.Fatalf("run incompleto: %+v", runs[0])
	}
	switch runs[0].Status {
	case store.IssueAgentRunFailed, store.IssueAgentRunQueued, store.IssueAgentRunRunning, store.IssueAgentRunPending:
	default:
		t.Fatalf("status inesperado: %s err=%s", runs[0].Status, runs[0].Error)
	}

	if !store.IssueAgentRunTerminal(runs[0].Status) {
		rec = doJSON(t, router, http.MethodPatch, "/api/projects/xcorp/lab/issues/"+fmt.Sprint(created.Number),
			patchIssueRequest{Assignees: []string{bot.Username}}, adminTok)
		if rec.Code != http.StatusOK {
			t.Fatalf("reassign: %d", rec.Code)
		}
		var n int64
		_ = app.Store.DB.Model(&store.IssueAgentRun{}).
			Where("project_id = ? AND issue_number = ? AND bot_user_id = ?", lab.ID, created.Number, bot.ID).
			Count(&n).Error
		if n != 1 {
			t.Fatalf("idempotency: got %d runs", n)
		}
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/agent-runs", nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list runs: %d %s", rec.Code, rec.Body.String())
	}
	var listed struct {
		Items []issueAgentRunJSON `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Items) < 1 {
		t.Fatalf("list vazia: %s", rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/lab/issues/"+fmt.Sprint(created.Number), nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get issue: %d", rec.Code)
	}
	var viewed issueJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &viewed); err != nil {
		t.Fatal(err)
	}
	if len(viewed.AgentRuns) < 1 {
		t.Fatalf("issue sem agent_runs: %s", rec.Body.String())
	}
}

func TestIsAssignableAgentBotGate(t *testing.T) {
	app, _ := newTestApp(t)
	router := NewRouter(app)
	adminTok, _, alice := seedLabWithAlice(t, app, router, store.ProjectRoleDeveloper)
	_ = adminTok
	var lab store.Project
	if err := app.Store.DB.Where("slug = ?", "lab").First(&lab).Error; err != nil {
		t.Fatal(err)
	}
	bot := store.User{Username: "gate-bot", PasswordHash: "x", Role: store.RoleBot}
	if err := app.Store.DB.Create(&bot).Error; err != nil {
		t.Fatal(err)
	}
	if app.isAssignableAgentBot(bot, lab) {
		t.Fatal("bot sem membership não deveria passar")
	}
	if err := app.Store.DB.Create(&store.ProjectMember{
		ProjectID: lab.ID, UserID: bot.ID, Role: store.ProjectRoleDeveloper,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if !app.isAssignableAgentBot(bot, lab) {
		t.Fatal("bot membro RoleBot deveria passar")
	}
	if app.isAssignableAgentBot(alice, lab) {
		t.Fatal("humano não deveria passar o gate de bot")
	}
}
