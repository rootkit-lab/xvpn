package gitssh

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/rootkit-lab/xvpn/server/internal/ci"
	"github.com/rootkit-lab/xvpn/server/internal/forge"
	"github.com/rootkit-lab/xvpn/server/internal/store"
	"github.com/rootkit-lab/xvpn/server/internal/webhook"
)

// Service executa git-(upload|receive)-pack para sessões SSH do forge.
type Service struct {
	Access *Access
}

// Run atende SSH_ORIGINAL_COMMAND para o usuário do painel indicado.
func (s *Service) Run(panelUser, originalCmd string, stdin io.Reader, stdout, stderr io.Writer) error {
	cmd, err := ParseOriginalCommand(originalCmd)
	if err != nil {
		return err
	}
	if id, ok := ParseDeployIdentity(panelUser); ok {
		return s.runDeployKey(id, cmd, stdin, stdout, stderr)
	}
	user, err := s.Access.LoadUser(panelUser)
	if err != nil {
		return ErrNotFound
	}
	org, slug, _ := forge.SplitRepo(cmd.Repo)
	proj, ok := s.Access.FindProject(org, slug)
	if !ok {
		return ErrNotFound
	}
	if !s.Access.CanGitRead(user, proj) {
		return ErrNotFound
	}
	gitDir, err := forge.RepoPath(s.Access.GitDir, cmd.Repo)
	if err != nil || !forge.Exists(s.Access.GitDir, cmd.Repo) {
		return ErrNotFound
	}
	bin, err := forge.LookGit()
	if err != nil {
		return err
	}

	switch cmd.Service {
	case "upload-pack":
		return runGit(bin, gitDir, "upload-pack", stdin, stdout, stderr)
	case "receive-pack":
		if !s.Access.CanGitPush(user, proj) {
			return ErrAccessDenied
		}
		before, _ := listHeads(gitDir)
		if err := runGit(bin, gitDir, "receive-pack", stdin, stdout, stderr); err != nil {
			return err
		}
		after, _ := listHeads(gitDir)
		s.enqueuePushJobs(proj, diffHeads(before, after), user.Username)
		return nil
	default:
		return fmt.Errorf("serviço não suportado")
	}
}

// ParseDeployIdentity reconhece identities `deploy-<id>` do authorized_keys.
func ParseDeployIdentity(raw string) (uint, bool) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "deploy-") {
		return 0, false
	}
	n, err := strconv.ParseUint(strings.TrimPrefix(raw, "deploy-"), 10, 64)
	if err != nil || n == 0 {
		return 0, false
	}
	return uint(n), true
}

// IsDeployIdentity reporta se o argumento do git-shell é uma deploy key.
func IsDeployIdentity(raw string) bool {
	_, ok := ParseDeployIdentity(raw)
	return ok
}

func (s *Service) runDeployKey(keyID uint, cmd ParsedCommand, stdin io.Reader, stdout, stderr io.Writer) error {
	var key store.ProjectDeployKey
	if err := s.Access.DB.First(&key, keyID).Error; err != nil {
		return ErrNotFound
	}
	var proj store.Project
	if err := s.Access.DB.Preload("Organization").First(&proj, key.ProjectID).Error; err != nil {
		return ErrNotFound
	}
	repo := s.Access.ProjectRepo(proj)
	if repo == "" || repo != cmd.Repo {
		return ErrAccessDenied
	}
	gitDir, err := forge.RepoPath(s.Access.GitDir, cmd.Repo)
	if err != nil || !forge.Exists(s.Access.GitDir, cmd.Repo) {
		return ErrNotFound
	}
	bin, err := forge.LookGit()
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	_ = s.Access.DB.Model(&key).Update("last_used_at", now).Error

	switch cmd.Service {
	case "upload-pack":
		return runGit(bin, gitDir, "upload-pack", stdin, stdout, stderr)
	case "receive-pack":
		if key.ReadOnly {
			return ErrAccessDenied
		}
		before, _ := listHeads(gitDir)
		if err := runGit(bin, gitDir, "receive-pack", stdin, stdout, stderr); err != nil {
			return err
		}
		after, _ := listHeads(gitDir)
		s.enqueuePushJobs(proj, diffHeads(before, after), fmt.Sprintf("deploy-%d", key.ID))
		return nil
	default:
		return fmt.Errorf("serviço não suportado")
	}
}

func runGit(bin, gitDir, subcmd string, stdin io.Reader, stdout, stderr io.Writer) error {
	// SSH usa upload-pack/receive-pack sem --stateless-rpc (só HTTP).
	c := exec.Command(bin, "-c", "safe.directory=*", "-c", forge.SharedRepoGitConfig, subcmd, ".")
	c.Dir = gitDir
	c.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"LC_ALL=C",
		"GIT_SHARED_REPOSITORY=group",
	}
	c.Stdin = stdin
	c.Stdout = stdout
	c.Stderr = stderr
	if err := c.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return ee
		}
		return err
	}
	return nil
}

func (s *Service) enforceProtectedPush(user store.User, proj store.Project, updates []forge.RefUpdate) bool {
	rules := s.Access.ProtectedBranchRules(proj.ID)
	for _, u := range updates {
		for _, rule := range rules {
			if !forge.MatchProtected([]string{rule.Pattern}, u.Ref) {
				continue
			}
			if !s.Access.CanGitPushProtected(user, proj, rule.MinPushRole) {
				return false
			}
		}
	}
	return true
}

func (s *Service) rejectSecretPush(proj store.Project, updates []forge.RefUpdate) bool {
	repo := s.Access.ProjectRepo(proj)
	reject := false
	for _, u := range updates {
		if forge.IsZeroOID(u.NewHex) {
			continue
		}
		if !forge.RevHasPrivateKey(s.Access.GitDir, repo, u.NewHex) {
			continue
		}
		reject = true
		_ = forge.ResetRef(s.Access.GitDir, repo, u.Ref, u.OldHex)
		_ = s.Access.DB.Create(&store.SecAlert{
			ProjectID: proj.ID,
			Kind:      store.SecKindSecret,
			Severity:  "critical",
			Title:     "chave privada no push",
			Tool:      "receive-pack",
			Status:    store.SecStatusOpen,
		}).Error
	}
	return reject
}

func (s *Service) enqueuePushJobs(proj store.Project, updates []forge.RefUpdate, actor string) {
	for _, u := range updates {
		if forge.IsZeroOID(u.NewHex) {
			continue
		}
		trigger := ci.TriggerPush
		if !strings.HasPrefix(u.Ref, "refs/heads/") && !strings.HasPrefix(u.Ref, "refs/tags/") {
			continue
		}
		branch := strings.TrimPrefix(u.Ref, "refs/heads/")
		mrNumber := s.Access.openMRNumberForBranch(proj, branch)
		if mrNumber != nil {
			s.enqueueMatchingWorkflows(proj, ci.TriggerMR, u.Ref, u.NewHex, mrNumber, actor)
			continue
		}
		s.enqueueMatchingWorkflows(proj, trigger, u.Ref, u.NewHex, nil, actor)
	}
	s.dispatchPushWebhooks(proj, updates, actor)
}

func (s *Service) dispatchPushWebhooks(proj store.Project, updates []forge.RefUpdate, actor string) {
	if s.Access == nil || s.Access.DB == nil {
		return
	}
	for _, u := range updates {
		if forge.IsZeroOID(u.NewHex) && forge.IsZeroOID(u.OldHex) {
			continue
		}
		if !strings.HasPrefix(u.Ref, "refs/heads/") && !strings.HasPrefix(u.Ref, "refs/tags/") {
			continue
		}
		webhook.Dispatch(s.Access.DB, proj, store.WebhookEventPush, map[string]any{
			"ref":    u.Ref,
			"before": u.OldHex,
			"after":  u.NewHex,
			"pusher": strings.TrimSpace(actor),
		})
	}
}

func (s *Service) enqueueMatchingWorkflows(proj store.Project, trigger, ref, sha string, mrNumber *uint, actor string) {
	repo := s.Access.ProjectRepo(proj)
	all, err := ci.Discover(s.Access.GitDir, repo, sha)
	if err != nil || len(all) == 0 {
		s.createCiJob(proj, trigger, ref, sha, mrNumber, actor, "ci")
		return
	}
	matched := ci.Matching(all, trigger, ref)
	if len(matched) == 0 {
		return
	}
	for _, wf := range matched {
		s.createCiJob(proj, trigger, ref, sha, mrNumber, actor, wf.Name)
	}
}

func (s *Service) createCiJob(proj store.Project, trigger, ref, sha string, mrNumber *uint, actor, workflow string) {
	var last store.CiJob
	number := uint(1)
	if err := s.Access.DB.Where("project_id = ?", proj.ID).Order("number desc").First(&last).Error; err == nil {
		number = last.Number + 1
	}
	if workflow == "" {
		workflow = "ci"
	}
	_ = s.Access.DB.Create(&store.CiJob{
		ProjectID:          proj.ID,
		Number:             number,
		Trigger:            trigger,
		Ref:                ref,
		SHA:                sha,
		MergeRequestNumber: mrNumber,
		Workflow:           workflow,
		Actor:              strings.TrimSpace(actor),
		Status:             store.CiPending,
	}).Error
}
