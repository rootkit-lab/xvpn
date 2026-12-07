package api

import (
	"fmt"
	"net"
	"net/http"
	"testing"

	"github.com/rootkit-lab/xvpn/server/internal/provision"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

func TestCodespacePortBindable_FalseWhenTaken(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port
	if codespacePortBindable(port) {
		t.Fatalf("porta %d deveria estar ocupada", port)
	}
}

func TestAllocateCodespacePort_SkipsBoundPort(t *testing.T) {
	app, _ := newTestApp(t)
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", provision.CodespacePortMin))
	if err != nil {
		t.Skipf("não conseguiu bind %d: %v", provision.CodespacePortMin, err)
	}
	defer ln.Close()

	port, err := app.allocateCodespacePort()
	if err != nil {
		t.Fatal(err)
	}
	if port == provision.CodespacePortMin {
		t.Fatalf("deveria saltar porta ocupada, got %d", port)
	}
	if port < provision.CodespacePortMin || port > provision.CodespacePortMax {
		t.Fatalf("porta fora da faixa: %d", port)
	}
}

func TestAllocateCodespacePort_RespectsDBRunning(t *testing.T) {
	app, router, adminTok := setupGitApp(t)
	rec := doJSON(t, router, http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "lab", Name: "Lab"}, adminTok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create project: %d %s", rec.Code, rec.Body.String())
	}
	var proj store.Project
	if err := app.Store.DB.Where("slug = ?", "lab").First(&proj).Error; err != nil {
		t.Fatal(err)
	}
	var user store.User
	if err := app.Store.DB.First(&user).Error; err != nil {
		t.Fatal(err)
	}
	cs := store.CodeSpace{
		PublicID: "aabbccddeeff", UserID: user.ID, ProjectID: proj.ID, Branch: "main",
		RelPath: "u/lab/aabbccddeeff", Kind: store.CodespaceKindRemote,
		Status: store.CodespaceRunning, HostPort: provision.CodespacePortMin + 1,
	}
	if err := app.Store.DB.Create(&cs).Error; err != nil {
		t.Fatal(err)
	}
	port, err := app.allocateCodespacePort()
	if err != nil {
		t.Fatal(err)
	}
	if port == provision.CodespacePortMin+1 {
		t.Fatalf("não deveria reutilizar host_port da DB: %d", port)
	}
}
