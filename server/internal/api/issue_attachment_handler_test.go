package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func uploadIssueAttachment(t *testing.T, router http.Handler, token, path, filename string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write: %v", err)
	}
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, path, &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestIssueAttachment_UploadListDownloadACL(t *testing.T) {
	app, router, adminTok := setupGitApp(t)
	reporter := createTestUserWithRole(t, app, "rep", "senha-rep-ok-1", store.RoleMember)
	repTok := loginAndGetToken(t, app, router, "rep", "senha-rep-ok-1")
	guest := createTestUserWithRole(t, app, "gst", "senha-gst-ok-1", store.RoleMember)
	gstTok := loginAndGetToken(t, app, router, "gst", "senha-gst-ok-1")
	_ = createTestUserWithRole(t, app, "out", "senha-out-ok-1", store.RoleMember)
	outTok := loginAndGetToken(t, app, router, "out", "senha-out-ok-1")

	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "att", Name: "Att"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body.String())
	}
	var created projectResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, router, http.MethodPut, "/api/projects/xcorp/att/members", setProjectMembersRequest{
		Members: []projectMemberIn{
			{UserID: created.Members[0].UserID, Role: store.ProjectRoleOwner},
			{UserID: reporter.ID, Role: store.ProjectRoleReporter},
			{UserID: guest.ID, Role: store.ProjectRoleGuest},
		},
	}, adminTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("members: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/att/issues", createIssueRequest{
		Title: "Com anexo", Body: "ver imagem",
	}, repTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("issue: %d %s", rec.Code, rec.Body.String())
	}

	base := "/api/projects/xcorp/att/issues/1/attachments"
	png := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d}

	rec = uploadIssueAttachment(t, router, gstTok, base, "nope.png", png)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("guest upload: %d %s", rec.Code, rec.Body.String())
	}

	rec = uploadIssueAttachment(t, router, repTok, base, "shot.png", png)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body.String())
	}
	var att issueAttachmentJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &att); err != nil {
		t.Fatal(err)
	}
	if att.ID == 0 || att.Name != "shot.png" || att.ContentType != "image/png" {
		t.Fatalf("att: %+v", att)
	}
	wantURL := "/api/projects/xcorp/att/issues/1/attachments/" + fmt.Sprint(att.ID)
	if att.URL != wantURL {
		t.Fatalf("url: %q want %q", att.URL, wantURL)
	}

	rec = uploadIssueAttachment(t, router, repTok, base, "notes.txt", []byte("hello"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("mime inválido: %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(t, router, http.MethodGet, base, nil, gstTok)
	if rec.Code != http.StatusOK {
		t.Fatalf("guest list: %d", rec.Code)
	}
	var listed struct {
		Items []issueAttachmentJSON `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Items) != 1 {
		t.Fatalf("list: %+v", listed.Items)
	}

	req := httptest.NewRequest(http.MethodGet, att.URL, nil)
	req.Header.Set("Authorization", "Bearer "+gstTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("guest download: %d %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/png" {
		t.Fatalf("Content-Type: %q", ct)
	}
	if !bytes.Equal(rec.Body.Bytes(), png) {
		t.Fatalf("body mismatch")
	}

	req = httptest.NewRequest(http.MethodGet, att.URL, nil)
	req.Header.Set("Authorization", "Bearer "+outTok)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound && rec.Code != http.StatusForbidden {
		t.Fatalf("outsider download: %d %s", rec.Code, rec.Body.String())
	}
}

func TestIssueAttachment_QuotaAndOversize(t *testing.T) {
	_, router, adminTok := setupGitApp(t)
	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "quota", Name: "Q"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d", rec.Code)
	}
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/quota/issues", createIssueRequest{Title: "q"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("issue: %d", rec.Code)
	}
	base := "/api/projects/xcorp/quota/issues/1/attachments"
	png := []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a}

	for i := 0; i < maxIssueAttachments; i++ {
		rec = uploadIssueAttachment(t, router, adminTok, base, fmt.Sprintf("a%d.png", i), png)
		if rec.Code != http.StatusCreated {
			t.Fatalf("upload %d: %d %s", i, rec.Code, rec.Body.String())
		}
	}
	rec = uploadIssueAttachment(t, router, adminTok, base, "overflow.png", png)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "quota") {
		t.Fatalf("quota: %d %s", rec.Code, rec.Body.String())
	}

	huge := bytes.Repeat([]byte{0x89}, maxIssueAttachmentBytes+1)
	// Reset quota by using a new issue.
	rec = doJSON(t, router, http.MethodPost, "/api/projects/xcorp/quota/issues", createIssueRequest{Title: "big"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("issue2: %d", rec.Code)
	}
	rec = uploadIssueAttachment(t, router, adminTok, "/api/projects/xcorp/quota/issues/2/attachments", "big.png", huge)
	if rec.Code != http.StatusRequestEntityTooLarge && rec.Code != http.StatusBadRequest {
		t.Fatalf("oversize: %d %s", rec.Code, rec.Body.String())
	}
}
