package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func setupDiscussionProject(t *testing.T) (*App, http.Handler, string, string) {
	t.Helper()
	app, router, adminTok := setupGitApp(t)
	reporter := createTestUserWithRole(t, app, "drep", "senha-rep-ok-1", store.RoleMember)
	repTok := loginAndGetToken(t, app, router, "drep", "senha-rep-ok-1")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "disc", Name: "Disc"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created projectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/disc/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: reporter.ID, Role: store.ProjectRoleReporter},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}
	return app, router, adminTok, repTok
}

func TestDiscussionLifecycle(t *testing.T) {
	_, router, adminTok, repTok := setupDiscussionProject(t)

	rec := doJSON(t, router, http.MethodPost, "/api/projects/xcorp/disc/discussions", createDiscussionRequest{
		Title: "Brainstorm API", Body: "vamos discutir", Category: "general",
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var disc discussionJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &disc); err != nil {
		t.Fatal(err)
	}
	if disc.Number != 1 || disc.Category != "general" {
		t.Fatalf("created: %+v", disc)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/disc/discussions/1/vote", nil, repTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("vote: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/disc/discussions/1/comments", createDiscussionCommentRequest{
		Body: "concordo",
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("comment: %d %s", rec.Code, rec.Body.String())
	}

	pinned := true
	rec = doJSON(t, router, http.MethodPatch, "/api/projects/xcorp/disc/discussions/1", patchDiscussionRequest{
		Pinned: &pinned,
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("pin: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &disc); err != nil {
		t.Fatal(err)
	}
	if !disc.Pinned {
		t.Fatalf("expected pinned: %+v", disc)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/disc/discussions/1", nil, repTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("get: %d %s", rec.Code, rec.Body.String())
	}
}

func TestDiscussionQAndAAnswer(t *testing.T) {
	_, router, adminTok, repTok := setupDiscussionProject(t)

	rec := doJSON(t, router, http.MethodPost, "/api/projects/xcorp/disc/discussions", createDiscussionRequest{
		Title: "Como usar class vs id?", Body: "duvida", Category: "q-and-a",
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/disc/discussions/1/comments", createDiscussionCommentRequest{
		Body: "id é único, class pode repetir",
	}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("answer comment: %d %s", rec.Code, rec.Body.String())
	}
	var cmt discussionCommentJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &cmt); err != nil {
		t.Fatal(err)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/disc/discussions/1/answer", markAnswerRequest{
		MessageID: cmt.ID,
	}, repTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("mark answer: %d %s", rec.Code, rec.Body.String())
	}
	var disc discussionJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &disc); err != nil {
		t.Fatal(err)
	}
	if !disc.Answered || disc.AnswerMessageID == nil || *disc.AnswerMessageID != cmt.ID {
		t.Fatalf("answered: %+v", disc)
	}
}

func TestDiscussionPoll(t *testing.T) {
	_, router, _, repTok := setupDiscussionProject(t)

	rec := doJSON(t, router, http.MethodPost, "/api/projects/xcorp/disc/discussions", createDiscussionRequest{
		Title: "Qual stack?", Category: "poll",
		PollOptions: []string{"React", "Vue", "Svelte"},
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create poll: %d %s", rec.Code, rec.Body.String())
	}
	var disc discussionJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &disc); err != nil {
		t.Fatal(err)
	}
	if len(disc.PollOptions) != 3 {
		t.Fatalf("poll options: %+v", disc.PollOptions)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/disc/discussions/1/poll/vote", pollVoteRequest{
		OptionID: disc.PollOptions[0].ID,
	}, repTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("poll vote: %d %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &disc); err != nil {
		t.Fatal(err)
	}
	if disc.UserPollOptionID == nil || *disc.UserPollOptionID != disc.PollOptions[0].ID {
		t.Fatalf("user poll vote: %+v", disc)
	}
	if disc.PollOptions[0].VoteCount != 1 {
		t.Fatalf("vote count: %+v", disc.PollOptions)
	}
}

func TestDiscussionRelatedIssue(t *testing.T) {
	_, router, adminTok, repTok := setupDiscussionProject(t)

	rec := doJSON(t, router, http.MethodPost, "/api/projects/xcorp/disc/issues", createIssueRequest{
		Title: "Bug no login",
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("issue: %d %s", rec.Code, rec.Body.String())
	}

	one := uint(1)
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/disc/discussions", createDiscussionRequest{
		Title: "Debate sobre fix", Category: "general", RelatedIssueNumber: &one,
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create with related: %d %s", rec.Code, rec.Body.String())
	}
	var disc discussionJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &disc); err != nil {
		t.Fatal(err)
	}
	if disc.RelatedIssueNumber == nil || *disc.RelatedIssueNumber != 1 {
		t.Fatalf("related: %+v", disc)
	}

	bad := uint(99)
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/disc/discussions", createDiscussionRequest{
		Title: "Bad link", Category: "general", RelatedIssueNumber: &bad,
	}, repTok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad related expected 400: %d", rec.Code)
	}

	rec = doJSON(t, router, http.MethodGet, fmt.Sprintf("/api/projects/xcorp/disc/discussions?category=general"), nil, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
}

func TestDiscussionCommentAgentLabel(t *testing.T) {
	_, router, _, repTok := setupDiscussionProject(t)

	rec := doJSON(t, router, http.MethodPost, "/api/projects/xcorp/disc/discussions", createDiscussionRequest{
		Title: "Agent label test", Body: "debate", Category: "general",
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}

	label := "Cursor (composer-2.5-fast)"
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/disc/discussions/1/comments", createDiscussionCommentRequest{
		Body: "Minha análise como agente", AgentLabel: label,
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("comment with label: %d %s", rec.Code, rec.Body.String())
	}
	var cmt discussionCommentJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &cmt); err != nil {
		t.Fatal(err)
	}
	if cmt.AgentLabel != label {
		t.Fatalf("agent_label: got %q want %q", cmt.AgentLabel, label)
	}

	rec = doJSON(t, router, http.MethodGet, "/api/projects/xcorp/disc/discussions/1/comments", nil, repTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("list comments: %d %s", rec.Code, rec.Body.String())
	}
	var listed struct {
		Items []discussionCommentJSON `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Items) != 1 || listed.Items[0].AgentLabel != label {
		t.Fatalf("comments: %+v", listed.Items)
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/disc/discussions/1/comments", createDiscussionCommentRequest{
		Body: "bad", AgentLabel: "GPT-4",
	}, repTok)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid label expected 400: %d %s", rec.Code, rec.Body.String())
	}
}
