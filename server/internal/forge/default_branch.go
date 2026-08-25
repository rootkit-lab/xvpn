package forge

import (
	"errors"
	"strings"
)

// ReadSymbolicHEAD devolve o nome da branch apontada por HEAD (ex.: "main"),
// sem o prefixo refs/heads/. Erro se HEAD for detached ou inválido.
func ReadSymbolicHEAD(root, slug string) (string, error) {
	dir, err := RepoPath(root, slug)
	if err != nil {
		return "", err
	}
	bin, err := LookGit()
	if err != nil {
		return "", err
	}
	out, err := gitCmd(bin, "--git-dir="+dir, "symbolic-ref", "--short", "HEAD").CombinedOutput()
	if err != nil {
		return "", errors.New(strings.TrimSpace(string(out)))
	}
	branch := strings.TrimSpace(string(out))
	if branch == "" || !ValidBranchName(branch) {
		return "", errors.New("HEAD simbólico inválido")
	}
	return branch, nil
}

// SetDefaultBranch aponta HEAD do bare para refs/heads/<branch>.
// A branch deve existir (exceto bare vazio — nesse caso só grava o symbolic-ref).
func SetDefaultBranch(root, slug, branch string) error {
	branch = strings.TrimSpace(branch)
	if !ValidBranchName(branch) {
		return ErrInvalidBranch
	}
	dir, err := RepoPath(root, slug)
	if err != nil {
		return err
	}
	bin, err := LookGit()
	if err != nil {
		return err
	}
	if HasCommits(root, slug) && !BranchExists(root, slug, branch) {
		return ErrBranchMissing
	}
	ref := "refs/heads/" + branch
	if out, err := gitCmd(bin, "--git-dir="+dir, "symbolic-ref", "HEAD", ref).CombinedOutput(); err != nil {
		return errors.New(strings.TrimSpace(string(out)))
	}
	return nil
}
