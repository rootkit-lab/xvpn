package api

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

// rbacFixtures agrupa os recursos que os testes de matriz de rotas
// precisam para exercitar cada endpoint autenticado sem que checagens
// internas do handler (CanManage, "device de outro dono" etc.) se
// confundam com a checagem de rota (RequireRole) que este arquivo quer
// isolar.
type rbacFixtures struct {
	app             *App
	router          http.Handler
	token           string
	targetUserID    uint
	targetDeviceID  uint
	ownDeviceID     uint
	waitlistID      uint
	marketAppID     uint
	marketVersionID uint
	marketAssetID   uint
}

// setupRBACFixtures monta um App novo com um usuário autenticado no papel
// pedido, mais um usuário-alvo de rank sempre gerenciável (member) — assim
// super_admin/admin nunca tomam um 403 "de negócio" (CanManage) que
// mascare o resultado da checagem de rota que estamos testando aqui.
func setupRBACFixtures(t *testing.T, role store.Role) rbacFixtures {
	t.Helper()
	app, _ := newTestApp(t)
	router := NewRouter(app)

	caller := createTestUserWithRole(t, app, "caller", "senha-caller-123", role)
	token := loginAndGetToken(t, app, router, "caller", "senha-caller-123")

	target := createTestUserWithRole(t, app, "target", "senha-target-123", store.RoleMember)

	targetDevice := store.Device{UserID: target.ID, Name: "device-do-alvo", PublicKey: testPublicKey, AllowedIP: "10.66.66.50/32"}
	if err := app.Store.DB.Create(&targetDevice).Error; err != nil {
		t.Fatalf("erro criando device do alvo: %v", err)
	}
	ownDevice := store.Device{UserID: caller.ID, Name: "device-proprio", PublicKey: testPublicKey2, AllowedIP: "10.66.66.51/32"}
	if err := app.Store.DB.Create(&ownDevice).Error; err != nil {
		t.Fatalf("erro criando device próprio: %v", err)
	}

	entry := store.WaitlistEntry{Name: "Fulano", Email: "fulano@example.com", Status: waitlistStatusPending, CreatedAt: time.Now()}
	if err := app.Store.DB.Create(&entry).Error; err != nil {
		t.Fatalf("erro criando cadastro de waitlist: %v", err)
	}

	// Fixture do marketplace (Fase 11): um app global com uma versão e um
	// asset cujo blob existe de verdade em disco — assim o caso
	// "download-marketplace-asset" da matriz exercita o caminho completo
	// (não só "não é 403"), já que Visibility global libera qualquer
	// papel autenticado (ver PLAN.md §6.7).
	marketApp := store.App{
		Slug: "rbac-app", Name: "App de teste RBAC", Visibility: store.AppVisibilityGlobal,
		Source: store.AppSourceBuild, SourcePath: "apps/rbac-app",
	}
	if err := app.Store.DB.Create(&marketApp).Error; err != nil {
		t.Fatalf("erro criando app de marketplace de teste: %v", err)
	}
	marketVersion := store.AppVersion{AppID: marketApp.ID, Version: "1.0.0", Channel: store.ChannelStable}
	if err := app.Store.DB.Create(&marketVersion).Error; err != nil {
		t.Fatalf("erro criando versão de marketplace de teste: %v", err)
	}
	putRes, err := app.Marketplace.Put(strings.NewReader("conteudo de teste rbac"))
	if err != nil {
		t.Fatalf("erro gravando blob de teste: %v", err)
	}
	marketAsset := store.AppAsset{
		AppVersionID: marketVersion.ID,
		Platform:     store.PlatformLinux,
		Arch:         "amd64",
		Filename:     "teste.deb",
		SHA256:       putRes.SHA256,
		SizeBytes:    putRes.Size,
		StoragePath:  putRes.RelPath,
	}
	if err := app.Store.DB.Create(&marketAsset).Error; err != nil {
		t.Fatalf("erro criando asset de marketplace de teste: %v", err)
	}

	return rbacFixtures{
		app:             app,
		router:          router,
		token:           token,
		targetUserID:    target.ID,
		targetDeviceID:  targetDevice.ID,
		ownDeviceID:     ownDevice.ID,
		waitlistID:      entry.ID,
		marketAppID:     marketApp.ID,
		marketVersionID: marketVersion.ID,
		marketAssetID:   marketAsset.ID,
	}
}

// rbacRouteCase descreve um endpoint autenticado e o tier mínimo de papel
// exigido pela matriz da Fase 10 (ver PLAN.md §6.7 e server.go). path é um
// template com "{user}"/"{device}"/"{waitlist}" substituídos pelos IDs dos
// fixtures de cada subteste.
type rbacRouteCase struct {
	name   string
	method string
	path   string
	body   any
	// tier: "any" (qualquer papel autenticado), "viewerUp" (viewer/admin/
	// super_admin) ou "adminOnly" (admin/super_admin).
	tier string
}

var rbacRouteCases = []rbacRouteCase{
	{"auth-me", http.MethodGet, "/api/auth/me", nil, "any"},
	{"list-my-devices", http.MethodGet, "/api/me/devices", nil, "any"},
	{"create-my-invite", http.MethodPost, "/api/me/invite", nil, "any"},
	{"refresh-my-device-config", http.MethodPost, "/api/me/devices/{ownDevice}/config", nil, "any"},
	{"delete-my-device", http.MethodDelete, "/api/me/devices/{ownDevice}", nil, "any"},
	{"update-my-ssh-public-key", http.MethodPut, "/api/me/ssh-public-key", updateMySSHPublicKeyRequest{SSHPublicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIE5x portal@test"}, "any"},
	{"change-my-password", http.MethodPatch, "/api/me/password", changeMyPasswordRequest{CurrentPassword: "senha-caller-123", NewPassword: "senha-nova-456"}, "any"},

	{"list-users", http.MethodGet, "/api/users", nil, "viewerUp"},
	{"get-user", http.MethodGet, "/api/users/{user}", nil, "viewerUp"},
	{"list-devices", http.MethodGet, "/api/devices", nil, "viewerUp"},
	{"list-networks", http.MethodGet, "/api/networks", nil, "viewerUp"},
	{"list-waitlist", http.MethodGet, "/api/waitlist", nil, "viewerUp"},
	{"list-audit", http.MethodGet, "/api/audit", nil, "viewerUp"},
	{"get-config", http.MethodGet, "/api/config", nil, "viewerUp"},
	{"list-admin-clients", http.MethodGet, "/api/admin/clients", nil, "viewerUp"},
	{"list-admin-plans", http.MethodGet, "/api/admin/plans", nil, "viewerUp"},
	{"get-xcodespaces-settings", http.MethodGet, "/api/config/xcodespaces", nil, "viewerUp"},
	{"get-dns", http.MethodGet, "/api/dns", nil, "viewerUp"},
	{"marketplace-stats", http.MethodGet, "/api/marketplace/stats", nil, "viewerUp"},

	{"create-user", http.MethodPost, "/api/users", createUserRequest{Username: "gerado-pelo-teste", Password: "senha-valida-123", Role: store.RoleMember}, "adminOnly"},
	{"create-admin-client", http.MethodPost, "/api/admin/clients", createClientRequest{Slug: "rbac-cli", DisplayName: "RBAC"}, "adminOnly"},
	{"create-admin-plan", http.MethodPost, "/api/admin/plans", createPlanRequest{Slug: "rbac-plan", Name: "RBAC"}, "adminOnly"},
	{"update-user", http.MethodPatch, "/api/users/{user}", updateUserRequest{Username: strPtr("renomeado-pelo-teste")}, "adminOnly"},
	{"delete-user", http.MethodDelete, "/api/users/{user}", nil, "adminOnly"},
	{"create-invite", http.MethodPost, "/api/users/{user}/invite", nil, "adminOnly"},
	{"reset-password", http.MethodPost, "/api/users/{user}/reset-password", nil, "adminOnly"},
	{"set-file-access", http.MethodPut, "/api/users/{user}/file-access", fileAccessRequest{}, "adminOnly"},
	{"delete-device", http.MethodDelete, "/api/devices/{device}", nil, "adminOnly"},
	{"approve-waitlist", http.MethodPost, "/api/waitlist/{waitlist}/approve", nil, "adminOnly"},
	{"reject-waitlist", http.MethodPost, "/api/waitlist/{waitlist}/reject", nil, "adminOnly"},
	{"provision-waitlist", http.MethodPost, "/api/waitlist/{waitlist}/provision", provisionWaitlistRequest{Username: "gerado-pelo-teste-2"}, "adminOnly"},
	{"update-config", http.MethodPatch, "/api/config", updateConfigRequest{InviteTokenTTLMinutes: intPtr(30)}, "adminOnly"},
	{"create-network", http.MethodPost, "/api/networks", createNetworkRequest{Slug: "rbac-lab"}, "adminOnly"},
	{"update-xcodespaces-settings", http.MethodPatch, "/api/config/xcodespaces", patchCodespaceSettingsRequest{Provider: ptr("glm")}, "adminOnly"},
	{"test-xcodespaces-llm", http.MethodPost, "/api/config/xcodespaces/test", testCodespaceLLMRequest{Model: ptr("glm-4.7-flash")}, "adminOnly"},
	{"update-dns", http.MethodPatch, "/api/dns", updateDNSSettingsRequest{CacheSize: intPtr(200)}, "adminOnly"},
	{"create-dns-record", http.MethodPost, "/api/dns/records", upsertDNSRecordRequest{Hostname: "lab.corp.ihuull.com", IPv4: "10.66.66.9"}, "adminOnly"},
	{"apply-dns", http.MethodPost, "/api/dns/apply", nil, "adminOnly"},
	{"get-public-dns-settings", http.MethodGet, "/api/dns/public/settings", nil, "viewerUp"},
	{"list-public-zones", http.MethodGet, "/api/dns/public/zones", nil, "viewerUp"},
	{"create-public-zone", http.MethodPost, "/api/dns/public/zones", createPublicZoneRequest{Name: "rbac.ihuull.com"}, "adminOnly"},
	{"create-cf-account", http.MethodPost, "/api/dns/public/settings/accounts", upsertCFAccountRequest{Name: "rbac", Email: "cf@ihuull.com", Token: "token-rbac-16chars"}, "adminOnly"},
	{"me-dns-suffixes", http.MethodGet, "/api/me/dns-suffixes", nil, "any"},
	{"me-client", http.MethodGet, "/api/me/client", nil, "any"},
	{"me-portal", http.MethodGet, "/api/me/portal", nil, "any"},
	{"me-list-services", http.MethodGet, "/api/me/services", nil, "any"},
	{"me-list-xcontainers", http.MethodGet, "/api/me/xcontainers", nil, "any"},

	{"list-marketplace-apps", http.MethodGet, "/api/marketplace/apps", nil, "any"},
	{"download-marketplace-asset", http.MethodGet, "/api/marketplace/assets/{marketAsset}/download", nil, "any"},

	{"set-marketplace-app-access", http.MethodPut, "/api/marketplace/apps/{marketApp}/access", setMarketplaceAppAccessRequest{}, "adminOnly"},

	{"list-projects", http.MethodGet, "/api/projects", nil, "any"},
	{"get-project", http.MethodGet, "/api/projects/xcorp/missing", nil, "any"},
	{"create-project", http.MethodPost, "/api/projects", createProjectRequest{Org: "xcorp", Slug: "rbac-proj", Name: "RBAC"}, "adminOnly"},
	{"get-xgit-settings", http.MethodGet, "/api/xgit/settings", nil, "any"},
	{"get-xgit-overview", http.MethodGet, "/api/xgit/overview", nil, "any"},
	{"get-xgit-stars", http.MethodGet, "/api/xgit/stars", nil, "any"},
	{"list-xgit-packages", http.MethodGet, "/api/xgit/packages", nil, "any"},
	{"list-project-packages", http.MethodGet, "/api/projects/xcorp/missing/packages", nil, "any"},
	{"upload-project-package", http.MethodPost, "/api/projects/xcorp/missing/packages", nil, "any"},
	{"download-project-package", http.MethodGet, "/api/projects/xcorp/missing/packages/1/download", nil, "any"},
	{"npm-packument", http.MethodGet, "/api/packages/xcorp/missing/npm/foo", nil, "any"},
	{"npm-publish", http.MethodPut, "/api/packages/xcorp/missing/npm/foo", nil, "any"},
	{"pypi-upload", http.MethodPost, "/api/packages/xcorp/missing/pypi", nil, "any"},
	{"pypi-simple", http.MethodGet, "/api/packages/xcorp/missing/pypi/simple/", nil, "any"},
	{"pypi-simple-pkg", http.MethodGet, "/api/packages/xcorp/missing/pypi/simple/foo", nil, "any"},
	{"toggle-project-star", http.MethodPost, "/api/projects/xcorp/missing/star", nil, "any"},
	{"patch-xgit-settings", http.MethodPatch, "/api/xgit/settings", updateForgeSettingsRequest{}, "adminOnly"},
	{"list-project-tree", http.MethodGet, "/api/projects/xcorp/missing/tree", nil, "any"},
	{"get-project-blob", http.MethodGet, "/api/projects/xcorp/missing/blob?path=README", nil, "any"},
	{"get-project-raw", http.MethodGet, "/api/projects/xcorp/missing/raw?path=logo.png", nil, "any"},
	{"list-project-commits", http.MethodGet, "/api/projects/xcorp/missing/commits", nil, "any"},
	{"get-project-commit", http.MethodGet, "/api/projects/xcorp/missing/commits/abc1234", nil, "any"},
	{"compare-branches", http.MethodGet, "/api/projects/xcorp/missing/compare?base=main&head=feat", nil, "any"},
	{"update-project", http.MethodPatch, "/api/projects/xcorp/missing", updateProjectRequest{}, "any"},
	{"delete-project", http.MethodDelete, "/api/projects/xcorp/missing", deleteProjectRequest{Confirm: "missing"}, "any"},
	{"transfer-project", http.MethodPost, "/api/projects/xcorp/missing/transfer", transferProjectRequest{Org: "other"}, "adminOnly"},
	{"set-project-members", http.MethodPut, "/api/projects/xcorp/missing/members", setProjectMembersRequest{Members: []projectMemberIn{{UserID: 1, Role: store.ProjectRoleOwner}}}, "adminOnly"},
	{"get-project-git", http.MethodGet, "/api/projects/xcorp/missing/git", nil, "any"},
	{"get-project-codespace-envs", http.MethodGet, "/api/projects/xcorp/missing/codespaces/envs", nil, "any"},
	{"put-project-codespace-envs", http.MethodPut, "/api/projects/xcorp/missing/codespaces/envs", putProjectEnvsRequest{}, "any"},
	{"list-project-environments", http.MethodGet, "/api/projects/xcorp/missing/environments", nil, "any"},
	{"create-project-environment", http.MethodPost, "/api/projects/xcorp/missing/environments", createEnvironmentRequest{Name: "staging"}, "any"},
	{"get-project-environment", http.MethodGet, "/api/projects/xcorp/missing/environments/staging", nil, "any"},
	{"patch-project-environment", http.MethodPatch, "/api/projects/xcorp/missing/environments/staging", patchEnvironmentRequest{}, "any"},
	{"delete-project-environment", http.MethodDelete, "/api/projects/xcorp/missing/environments/staging", nil, "any"},
	{"get-environment-secrets", http.MethodGet, "/api/projects/xcorp/missing/environments/staging/secrets", nil, "any"},
	{"put-environment-secrets", http.MethodPut, "/api/projects/xcorp/missing/environments/staging/secrets", putProjectEnvsRequest{}, "any"},
	{"list-project-hooks", http.MethodGet, "/api/projects/xcorp/missing/hooks", nil, "any"},
	{"create-project-hook", http.MethodPost, "/api/projects/xcorp/missing/hooks", createWebhookRequest{URL: "https://example.com", Events: []string{"push"}}, "any"},
	{"patch-project-hook", http.MethodPatch, "/api/projects/xcorp/missing/hooks/1", patchWebhookRequest{}, "any"},
	{"delete-project-hook", http.MethodDelete, "/api/projects/xcorp/missing/hooks/1", nil, "any"},
	{"list-project-hook-deliveries", http.MethodGet, "/api/projects/xcorp/missing/hooks/1/deliveries", nil, "any"},
	{"list-deploy-keys", http.MethodGet, "/api/projects/xcorp/missing/deploy-keys", nil, "any"},
	{"create-deploy-key", http.MethodPost, "/api/projects/xcorp/missing/deploy-keys", createDeployKeyRequest{Title: "ci", PublicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIFake"}, "any"},
	{"delete-deploy-key", http.MethodDelete, "/api/projects/xcorp/missing/deploy-keys/1", nil, "any"},
	{"create-project-tag", http.MethodPost, "/api/projects/xcorp/missing/tags", createProjectTagRequest{Name: "v0.1.0", Ref: "main"}, "any"},
	{"init-project-git", http.MethodPost, "/api/projects/xcorp/missing/git", nil, "adminOnly"},
	{"set-protected-branches", http.MethodPut, "/api/projects/xcorp/missing/protected-branches", setProtectedBranchesRequest{Branches: []protectedBranchJSON{{Pattern: "main", MinPushRole: store.ProjectRoleMaintainer}}}, "adminOnly"},
	{"list-project-branches", http.MethodGet, "/api/projects/xcorp/missing/branches", nil, "any"},
	{"list-codespaces", http.MethodGet, "/api/xcodespaces", nil, "any"},
	{"create-codespace", http.MethodPost, "/api/xcodespaces", createCodespaceRequest{Org: "xcorp", Slug: "lab"}, "any"},
	{"get-codespace", http.MethodGet, "/api/xcodespaces/x", nil, "any"},
	{"start-codespace", http.MethodPost, "/api/xcodespaces/x/start", nil, "any"},
	{"patch-codespace-demo", http.MethodPatch, "/api/xcodespaces/x/demo", patchCodespaceDemoRequest{Name: "app"}, "any"},
	{"list-xcontainers", http.MethodGet, "/api/xcontainers", nil, "any"},
	{"create-xcontainer", http.MethodPost, "/api/xcontainers", createXContainerRequest{Name: "rbac-app"}, "any"},
	{"get-xcontainer", http.MethodGet, "/api/xcontainers/missing", nil, "any"},
	{"start-xcontainer", http.MethodPost, "/api/xcontainers/missing/start", nil, "any"},
	{"stop-xcontainer", http.MethodPost, "/api/xcontainers/missing/stop", nil, "any"},
	{"delete-xcontainer", http.MethodDelete, "/api/xcontainers/missing", nil, "any"},
	{"stop-codespace", http.MethodPost, "/api/xcodespaces/x/stop", nil, "any"},
	{"delete-codespace", http.MethodDelete, "/api/xcodespaces/x", nil, "any"},
	{"codespace-tree", http.MethodGet, "/api/xcodespaces/x/tree", nil, "any"},
	{"codespace-blob", http.MethodGet, "/api/xcodespaces/x/blob?path=README", nil, "any"},
	{"codespace-write", http.MethodPut, "/api/xcodespaces/x/contents", writeCodespaceRequest{Path: "a", Content: "b"}, "any"},
	{"codespace-commit", http.MethodPost, "/api/xcodespaces/x/commit", commitCodespaceRequest{Message: "m"}, "any"},
	{"list-issues", http.MethodGet, "/api/projects/xcorp/missing/issues", nil, "any"},
	{"create-issue", http.MethodPost, "/api/projects/xcorp/missing/issues", createIssueRequest{Title: "t"}, "any"},
	{"get-issue", http.MethodGet, "/api/projects/xcorp/missing/issues/1", nil, "any"},
	{"patch-issue", http.MethodPatch, "/api/projects/xcorp/missing/issues/1", patchIssueRequest{}, "any"},
	{"list-labels", http.MethodGet, "/api/projects/xcorp/missing/labels", nil, "any"},
	{"list-milestones", http.MethodGet, "/api/projects/xcorp/missing/milestones", nil, "any"},
	{"create-milestone", http.MethodPost, "/api/projects/xcorp/missing/milestones", createMilestoneRequest{Title: "v1"}, "any"},
	{"patch-milestone", http.MethodPatch, "/api/projects/xcorp/missing/milestones/1", patchMilestoneRequest{}, "any"},
	{"list-work-projects", http.MethodGet, "/api/projects/xcorp/missing/work-projects", nil, "any"},
	{"create-work-project", http.MethodPost, "/api/projects/xcorp/missing/work-projects", createWorkProjectRequest{Title: "board"}, "any"},
	{"get-work-project", http.MethodGet, "/api/projects/xcorp/missing/work-projects/1", nil, "any"},
	{"patch-work-project", http.MethodPatch, "/api/projects/xcorp/missing/work-projects/1", patchWorkProjectRequest{}, "any"},
	{"list-work-items", http.MethodGet, "/api/projects/xcorp/missing/work-projects/1/items", nil, "any"},
	{"create-work-item", http.MethodPost, "/api/projects/xcorp/missing/work-projects/1/items", createWorkItemRequest{Title: "card"}, "any"},
	{"patch-work-item", http.MethodPatch, "/api/projects/xcorp/missing/work-projects/1/items/1", patchWorkItemRequest{}, "any"},
	{"delete-work-item", http.MethodDelete, "/api/projects/xcorp/missing/work-projects/1/items/1", nil, "any"},
	{"list-merge-requests", http.MethodGet, "/api/projects/xcorp/missing/merge-requests", nil, "any"},
	{"create-merge-request", http.MethodPost, "/api/projects/xcorp/missing/merge-requests", createMRRequest{Title: "t", SourceBranch: "feat", TargetBranch: "main"}, "any"},
	{"get-merge-request", http.MethodGet, "/api/projects/xcorp/missing/merge-requests/1", nil, "any"},
	{"patch-merge-request", http.MethodPatch, "/api/projects/xcorp/missing/merge-requests/1", nil, "any"},
	{"merge-merge-request", http.MethodPost, "/api/projects/xcorp/missing/merge-requests/1/merge", nil, "any"},
	{"close-merge-request", http.MethodPost, "/api/projects/xcorp/missing/merge-requests/1/close", nil, "any"},
	{"list-mr-commits", http.MethodGet, "/api/projects/xcorp/missing/merge-requests/1/commits", nil, "any"},
	{"get-mr-diff", http.MethodGet, "/api/projects/xcorp/missing/merge-requests/1/diff", nil, "any"},
	{"list-mr-reviews", http.MethodGet, "/api/projects/xcorp/missing/merge-requests/1/reviews", nil, "any"},
	{"create-mr-review", http.MethodPost, "/api/projects/xcorp/missing/merge-requests/1/reviews", nil, "any"},
	{"put-contents", http.MethodPut, "/api/projects/xcorp/missing/contents", putContentsRequest{Path: "README", Content: "x", Message: "m"}, "any"},
	{"list-workflow-templates", http.MethodGet, "/api/ci/workflow-templates", nil, "any"},
	{"apply-workflow-template", http.MethodPost, "/api/projects/xcorp/missing/workflows", applyWorkflowRequest{TemplateID: "go"}, "any"},
	{"get-archive", http.MethodGet, "/api/projects/xcorp/missing/archive", nil, "any"},
	{"list-agent-runs", http.MethodGet, "/api/projects/xcorp/missing/agent-runs", nil, "any"},
	{"get-agent-run", http.MethodGet, "/api/projects/xcorp/missing/agent-runs/x", nil, "any"},
	{"patch-agent-run", http.MethodPatch, "/api/projects/xcorp/missing/agent-runs/x", patchIssueAgentRunRequest{}, "any"},
	{"retry-agent-run", http.MethodPost, "/api/projects/xcorp/missing/agent-runs/x/retry", nil, "any"},
	{"list-ci-jobs", http.MethodGet, "/api/projects/xcorp/missing/jobs", nil, "any"},
	{"get-ci-job", http.MethodGet, "/api/projects/xcorp/missing/jobs/1", nil, "any"},
	{"get-ci-job-log", http.MethodGet, "/api/projects/xcorp/missing/jobs/1/log", nil, "any"},
	{"cancel-ci-job", http.MethodPost, "/api/projects/xcorp/missing/jobs/1/cancel", nil, "any"},
	{"approve-ci-job", http.MethodPost, "/api/projects/xcorp/missing/jobs/1/approve", nil, "any"},
	{"rerun-ci-job", http.MethodPost, "/api/projects/xcorp/missing/jobs/1/rerun", nil, "any"},
	{"list-project-runners", http.MethodGet, "/api/projects/xcorp/missing/runners", nil, "any"},
	{"issue-runner-token", http.MethodPost, "/api/servers/1/runner-token", nil, "adminOnly"},
	{"issue-agent-token", http.MethodPost, "/api/servers/1/agent-token", nil, "adminOnly"},
	{"get-backup-settings", http.MethodGet, "/api/backups/settings", nil, "superOnly"},
	{"get-backup-status", http.MethodGet, "/api/backups/status", nil, "superOnly"},
	{"list-backup-destinations", http.MethodGet, "/api/backups/destinations", nil, "superOnly"},
	{"list-backup-jobs", http.MethodGet, "/api/backups/jobs", nil, "superOnly"},
	{"patch-backup-settings", http.MethodPatch, "/api/backups/settings", patchBackupSettingsRequest{}, "superOnly"},
	{"create-backup-dest", http.MethodPost, "/api/backups/destinations", upsertBackupDestRequest{Name: "nas", Kind: store.BackupKindSFTP}, "superOnly"},
	{"patch-backup-dest", http.MethodPatch, "/api/backups/destinations/1", upsertBackupDestRequest{Name: "nas"}, "superOnly"},
	{"delete-backup-dest", http.MethodDelete, "/api/backups/destinations/1", nil, "superOnly"},
	{"run-backup", http.MethodPost, "/api/backups/destinations/1/run", runBackupRequest{DryRun: true}, "superOnly"},
	{"restore-backup", http.MethodPost, "/api/backups/jobs/1/restore", restoreBackupRequest{DryRun: true}, "superOnly"},

	{"list-services", http.MethodGet, "/api/services", nil, "viewerUp"},
	{"get-service", http.MethodGet, "/api/services/missing", nil, "viewerUp"},
	{"list-mongo-dbs", http.MethodGet, "/api/services/missing/mongo/databases", nil, "viewerUp"},
	{"list-mongo-collections", http.MethodGet, "/api/services/missing/mongo/databases/x/collections", nil, "viewerUp"},
	{"find-mongo-docs", http.MethodPost, "/api/services/missing/mongo/databases/x/collections/y/find", map[string]any{}, "viewerUp"},
	{"count-mongo-docs", http.MethodPost, "/api/services/missing/mongo/databases/x/collections/y/count", map[string]any{}, "viewerUp"},
	{"list-mongo-indexes", http.MethodGet, "/api/services/missing/mongo/databases/x/collections/y/indexes", nil, "viewerUp"},
	{"insert-mongo-doc", http.MethodPost, "/api/services/missing/mongo/databases/x/collections/y/docs", map[string]any{"document": map[string]any{"a": 1}}, "adminOnly"},
	{"replace-mongo-doc", http.MethodPut, "/api/services/missing/mongo/databases/x/collections/y/docs/1", map[string]any{"document": map[string]any{"a": 2}}, "adminOnly"},
	{"delete-mongo-doc", http.MethodDelete, "/api/services/missing/mongo/databases/x/collections/y/docs/1", nil, "adminOnly"},
	{"create-mongo-index", http.MethodPost, "/api/services/missing/mongo/databases/x/collections/y/indexes", map[string]any{"keys": map[string]any{"a": 1}}, "adminOnly"},
	{"drop-mongo-index", http.MethodDelete, "/api/services/missing/mongo/databases/x/collections/y/indexes/a_1", nil, "adminOnly"},
	{"list-mongo-users", http.MethodGet, "/api/services/missing/mongo/users", nil, "viewerUp"},
	{"get-mongo-metrics", http.MethodGet, "/api/services/missing/mongo/metrics", nil, "viewerUp"},
	{"list-mongo-backups", http.MethodGet, "/api/services/missing/mongo/backups", nil, "viewerUp"},
	{"create-mongo-db", http.MethodPost, "/api/services/missing/mongo/databases", createMongoDBRequest{Name: "app"}, "adminOnly"},
	{"create-mongo-user", http.MethodPost, "/api/services/missing/mongo/users", createMongoUserRequest{Username: "app", Password: "password1", Roles: []store.ServiceMongoRoleGrant{{Role: store.MongoRoleReadWrite, DB: "app"}}}, "adminOnly"},
	{"backup-mongo", http.MethodPost, "/api/services/missing/mongo/backup", map[string]any{}, "adminOnly"},
	{"restore-mongo", http.MethodPost, "/api/services/missing/mongo/restore", map[string]any{"dry_run": true, "id": "20260829-120000"}, "adminOnly"},
	{"delete-mongo-user", http.MethodDelete, "/api/services/missing/mongo/users/app", nil, "adminOnly"},
	{"create-service", http.MethodPost, "/api/services", createServiceRequest{Slug: "rbac", Kind: "redis"}, "adminOnly"},
	{"apply-service", http.MethodPost, "/api/services/missing/apply", nil, "adminOnly"},
	{"stop-service", http.MethodPost, "/api/services/missing/stop", nil, "adminOnly"},
	{"rotate-service", http.MethodPost, "/api/services/missing/rotate", nil, "adminOnly"},
	{"delete-service", http.MethodDelete, "/api/services/missing", nil, "adminOnly"},
	{"list-project-services", http.MethodGet, "/api/projects/xcorp/missing/services", nil, "any"},

	{"list-servers", http.MethodGet, "/api/servers", nil, "viewerUp"},
	{"get-server", http.MethodGet, "/api/servers/1", nil, "viewerUp"},
	{"import-servers", http.MethodPost, "/api/servers/import", nil, "adminOnly"},
	{"register-manual-server", http.MethodPost, "/api/servers/register", registerManualMeshServerRequest{Hostname: "rbac-edge", IPv4: "203.0.113.50"}, "adminOnly"},
	{"create-server", http.MethodPost, "/api/servers", createMeshServerRequest{Hostname: "rbac"}, "adminOnly"},
	{"update-server", http.MethodPatch, "/api/servers/1", updateMeshServerRequest{}, "adminOnly"},
	{"destroy-server", http.MethodDelete, "/api/servers/1", nil, "adminOnly"},
	{"rebuild-server", http.MethodPost, "/api/servers/1/rebuild", nil, "adminOnly"},
	{"set-server-access", http.MethodPut, "/api/servers/1/access", setServerAccessRequest{}, "adminOnly"},
	{"list-server-groups", http.MethodGet, "/api/server-groups", nil, "viewerUp"},
	{"create-server-group", http.MethodPost, "/api/server-groups", createServerGroupRequest{Name: "rbac-edge"}, "adminOnly"},
	{"set-group-access", http.MethodPut, "/api/server-groups/1/access", setServerAccessRequest{}, "adminOnly"},
	{"get-compute-settings", http.MethodGet, "/api/compute/settings", nil, "viewerUp"},
	{"create-bitlaunch-account", http.MethodPost, "/api/compute/settings/accounts", upsertBitLaunchAccountRequest{Name: "rbac", Email: "rbac@ihuull.com", Token: "token-rbac-16chars"}, "adminOnly"},
	{"patch-bitlaunch-account", http.MethodPatch, "/api/compute/settings/accounts/1", upsertBitLaunchAccountRequest{Name: "rbac", Email: "rbac@ihuull.com"}, "adminOnly"},
	{"delete-bitlaunch-account", http.MethodDelete, "/api/compute/settings/accounts/1", nil, "adminOnly"},
	{"topup-bitlaunch-account", http.MethodPost, "/api/compute/settings/accounts/1/topup", topUpRequest{AmountUSD: 10, CryptoSymbol: "BTC"}, "adminOnly"},

	{"social-people", http.MethodGet, "/api/social/people", nil, "any"},
	{"social-profile-me", http.MethodGet, "/api/social/profile", nil, "any"},
	{"social-profile-patch", http.MethodPatch, "/api/social/profile", patchSocialProfileRequest{DisplayName: strPtr("Caller")}, "any"},
	{"social-profile-get", http.MethodGet, "/api/social/u/target", nil, "any"},
	{"social-follow", http.MethodPost, "/api/social/follow/target", nil, "any"},
	{"social-unfollow", http.MethodDelete, "/api/social/follow/target", nil, "any"},
	{"social-list-groups", http.MethodGet, "/api/social/groups", nil, "any"},
	{"social-create-group", http.MethodPost, "/api/social/groups", createGroupRequest{Name: "grupo-rbac"}, "any"},
	{"social-list-threads", http.MethodGet, "/api/social/threads", nil, "any"},
	{"social-open-thread", http.MethodPost, "/api/social/threads", openThreadRequest{Username: "target"}, "any"},
	{"social-list-stories", http.MethodGet, "/api/social/stories", nil, "any"},
	{"social-feed", http.MethodGet, "/api/social/feed", nil, "any"},
	{"social-create-post", http.MethodPost, "/api/social/posts", createPostRequest{Body: "olá xgroup"}, "any"},
	{"social-star-post", http.MethodPost, "/api/social/posts/1/star", nil, "any"},
	{"social-list-comments", http.MethodGet, "/api/social/posts/1/comments", nil, "any"},
	{"social-create-comment", http.MethodPost, "/api/social/posts/1/comments", createCommentRequest{Body: "ok"}, "any"},
	{"social-repost", http.MethodPost, "/api/social/posts/1/repost", nil, "any"},
}

func strPtr(s string) *string { return &s }
func intPtr(n int) *int       { return &n }

func tierAllows(tier string, role store.Role) bool {
	switch tier {
	case "any":
		return true
	case "viewerUp":
		for _, r := range store.ViewerUpRoles {
			if r == role {
				return true
			}
		}
		return false
	case "adminOnly":
		for _, r := range store.AdminRoles {
			if r == role {
				return true
			}
		}
		return false
	case "superOnly":
		for _, r := range store.SuperAdminRoles {
			if r == role {
				return true
			}
		}
		return false
	default:
		panic("tier desconhecido: " + tier)
	}
}

func resolveRoutePath(path string, f rbacFixtures) string {
	path = strings.ReplaceAll(path, "{user}", strconv.FormatUint(uint64(f.targetUserID), 10))
	path = strings.ReplaceAll(path, "{device}", strconv.FormatUint(uint64(f.targetDeviceID), 10))
	path = strings.ReplaceAll(path, "{ownDevice}", strconv.FormatUint(uint64(f.ownDeviceID), 10))
	path = strings.ReplaceAll(path, "{waitlist}", strconv.FormatUint(uint64(f.waitlistID), 10))
	path = strings.ReplaceAll(path, "{marketApp}", strconv.FormatUint(uint64(f.marketAppID), 10))
	path = strings.ReplaceAll(path, "{marketVersion}", strconv.FormatUint(uint64(f.marketVersionID), 10))
	path = strings.ReplaceAll(path, "{marketAsset}", strconv.FormatUint(uint64(f.marketAssetID), 10))
	return path
}

// TestRBACRouteMatrix percorre os quatro papéis × todos os endpoints
// autenticados e confirma que a checagem de rota (auth.RequireRole em
// server.go) bate exatamente com a tabela de PLAN.md §6.7: member nunca
// acessa telas de admin (nem leitura), viewer só lê, admin/super_admin têm
// escrita completa. Não valida o resultado *funcional* de cada chamada
// (isso já é coberto nos testes específicos de cada handler) — só que o
// papel errado nunca passa da porta (403) e o papel certo nunca é barrado
// por engano nessa camada.
func TestRBACRouteMatrix(t *testing.T) {
	roles := []store.Role{store.RoleSuperAdmin, store.RoleAdmin, store.RoleViewer, store.RoleMember}

	for _, role := range roles {
		role := role
		t.Run(string(role), func(t *testing.T) {
			// Um fixture por papel — não por rota. Recriar SQLite+login
			// em cada case (4×N) é o que deixava a matriz lenta.
			f := setupRBACFixtures(t, role)
			for _, rc := range rbacRouteCases {
				rc := rc
				t.Run(rc.name, func(t *testing.T) {
					path := resolveRoutePath(rc.path, f)

					rec := doJSON(t, f.router, rc.method, path, rc.body, f.token)

					wantAllowed := tierAllows(rc.tier, role)
					gotForbidden := rec.Code == http.StatusForbidden
					if wantAllowed && gotForbidden {
						t.Fatalf("papel %q deveria poder chamar %s %s, mas levou 403: %s", role, rc.method, path, rec.Body.String())
					}
					if !wantAllowed && !gotForbidden {
						t.Fatalf("papel %q não deveria poder chamar %s %s, mas não levou 403 (obtido %d): %s", role, rc.method, path, rec.Code, rec.Body.String())
					}
				})
			}
		})
	}
}

// TestRBACRouteMatrix_UnauthenticatedAlwaysRejected garante que nenhum dos
// endpoints da matriz aceita requisição sem token — 401, nunca 403 (403
// significa "autenticado mas sem papel suficiente"; sem token o correto é
// sempre 401, ver auth.RequireAuth).
func TestRBACRouteMatrix_UnauthenticatedAlwaysRejected(t *testing.T) {
	f := setupRBACFixtures(t, store.RoleSuperAdmin)
	for _, rc := range rbacRouteCases {
		rc := rc
		t.Run(rc.name, func(t *testing.T) {
			path := resolveRoutePath(rc.path, f)
			rec := doJSON(t, f.router, rc.method, path, rc.body, "")
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("esperado 401 sem token em %s %s, obtido %d: %s", rc.method, path, rec.Code, rec.Body.String())
			}
		})
	}
}
