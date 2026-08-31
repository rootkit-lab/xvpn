// Package forge gerencia repos bare e o smart HTTP do xgit (PLAN.md §6.15).
package forge

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

var (
	ErrInvalidSlug = errors.New("slug inválido")
	ErrGitMissing  = errors.New("git não encontrado no PATH")
)

// SplitRepo lê <org>/<slug>. Sem path plano.
func SplitRepo(repo string) (org, slug string, err error) {
	repo = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(repo)), ".git")
	org, slug, ok := strings.Cut(repo, "/")
	org, slug = NormalizeSlug(org), NormalizeSlug(slug)
	if !ok || strings.Contains(slug, "/") || !store.ValidOrgSlug(org) || !store.ValidProjectSlug(slug) {
		return "", "", ErrInvalidSlug
	}
	return org, slug, nil
}

// RepoName é o path canónico <org>/<slug>.
func RepoName(org, slug string) string {
	return NormalizeSlug(org) + "/" + NormalizeSlug(slug)
}

// RepoPath devolve <root>/<org>/<slug>.git. Recusa path plano e traversal.
func RepoPath(root, repo string) (string, error) {
	org, slug, err := SplitRepo(repo)
	if err != nil || root == "" {
		return "", ErrInvalidSlug
	}
	dir := filepath.Join(filepath.Clean(root), org, slug+".git")
	rel, err := filepath.Rel(filepath.Clean(root), dir)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", ErrInvalidSlug
	}
	return dir, nil
}

func NormalizeSlug(slug string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(slug)), ".git")
}

func Exists(root, slug string) bool {
	dir, err := RepoPath(root, slug)
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, "HEAD"))
	return err == nil
}

func LookGit() (string, error) {
	bin, err := exec.LookPath("git")
	if err != nil {
		return "", ErrGitMissing
	}
	return bin, nil
}

// InitBare cria o repo se ainda não existir. http.receivepack fica ligado
// para o smart HTTP autenticado (git-http-backend).
func InitBare(root, slug string) error {
	dir, err := RepoPath(root, slug)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, "HEAD")); err == nil {
		return nil
	}
	bin, err := LookGit()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Clean(root), 0o750); err != nil {
		return err
	}
	cmd := exec.Command(bin, "init", "--bare", "--initial-branch=main", dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		return errors.New(strings.TrimSpace(string(out)))
	}
	cfg := exec.Command(bin, "--git-dir="+dir, "config", "http.receivepack", "true")
	if out, err := cfg.CombinedOutput(); err != nil {
		return errors.New(strings.TrimSpace(string(out)))
	}
	return ConfigureSharedRepo(dir)
}

// RemoveBare apaga o diretório bare <org>/<slug>.git se existir.
func RemoveBare(root, repo string) error {
	dir, err := RepoPath(root, repo)
	if err != nil {
		return err
	}
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return os.RemoveAll(dir)
}

// CloneBare cria um bare em dstRepo como cópia de srcRepo (fork).
// Falha se a origem não existir ou o destino já tiver HEAD.
func CloneBare(root, srcRepo, dstRepo string) error {
	src, err := RepoPath(root, srcRepo)
	if err != nil {
		return err
	}
	dst, err := RepoPath(root, dstRepo)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(src, "HEAD")); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dst, "HEAD")); err == nil {
		return os.ErrExist
	}
	bin, err := LookGit()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	_ = os.RemoveAll(dst)
	cmd := exec.Command(bin, "clone", "--bare", src, dst)
	if out, err := cmd.CombinedOutput(); err != nil {
		_ = os.RemoveAll(dst)
		return errors.New(strings.TrimSpace(string(out)))
	}
	cfg := exec.Command(bin, "--git-dir="+dst, "config", "http.receivepack", "true")
	if out, err := cfg.CombinedOutput(); err != nil {
		_ = os.RemoveAll(dst)
		return errors.New(strings.TrimSpace(string(out)))
	}
	if err := ConfigureSharedRepo(dst); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	return nil
}

// MoveBare renomeia o bare de fromRepo para toRepo (mesma root).
// No-op se a origem não existir; erro se o destino já tiver HEAD.
func MoveBare(root, fromRepo, toRepo string) error {
	from, err := RepoPath(root, fromRepo)
	if err != nil {
		return err
	}
	to, err := RepoPath(root, toRepo)
	if err != nil {
		return err
	}
	if from == to {
		return nil
	}
	if _, err := os.Stat(from); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(to, "HEAD")); err == nil {
		return os.ErrExist
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
		return err
	}
	return os.Rename(from, to)
}
