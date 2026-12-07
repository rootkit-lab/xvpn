package forge

import (
	"errors"
	"strings"
)

var ErrTagExists = errors.New("tag já existe")

// Needles include the PEM dashes so source files that *mention* the
// algorithm name are not false positives. String parts are concatenated so
// this file itself does not contain a contiguous PEM header (git grep).
// Without this, every HTTPS push was accepted by receive-pack then rolled
// back by rejectSecretPush (#194 assign-agent E2E).
var privateKeyNeedles = []string{
	"-----BEGIN " + "RSA PRIVATE KEY-----",
	"-----BEGIN " + "OPENSSH PRIVATE KEY-----",
	"-----BEGIN " + "EC PRIVATE KEY-----",
	"-----BEGIN " + "DSA PRIVATE KEY-----",
	"-----BEGIN " + "PRIVATE KEY-----",
}

// RevHasPrivateKey procura PEM de chave privada na tree do rev (descomprimida).
func RevHasPrivateKey(root, slug, rev string) bool {
	if !Exists(root, slug) || strings.TrimSpace(rev) == "" || IsZeroOID(rev) {
		return false
	}
	dir, err := RepoPath(root, slug)
	if err != nil {
		return false
	}
	bin, err := LookGit()
	if err != nil {
		return false
	}
	args := []string{"--git-dir=" + dir, "grep", "-I", "-l"}
	for _, n := range privateKeyNeedles {
		args = append(args, "-e", n)
	}
	args = append(args, rev)
	out, err := gitCmd(bin, args...).Output()
	return err == nil && strings.TrimSpace(string(out)) != ""
}

// ResetRef volta um ref ao SHA anterior (ou apaga se zero).
func ResetRef(root, slug, ref, sha string) error {
	dir, err := RepoPath(root, slug)
	if err != nil {
		return err
	}
	bin, err := LookGit()
	if err != nil {
		return err
	}
	if IsZeroOID(sha) || strings.TrimSpace(sha) == "" {
		return gitCmd(bin, "--git-dir="+dir, "update-ref", "-d", ref).Run()
	}
	return gitCmd(bin, "--git-dir="+dir, "update-ref", ref, sha).Run()
}

// CreateTag cria uma tag leve no commit informado. Não sobrescreve tags existentes.
func CreateTag(root, slug, name, sha string) error {
	name = strings.TrimSpace(name)
	sha = strings.TrimSpace(sha)
	if !ValidBranchName(name) || strings.HasPrefix(name, "refs/") || strings.Contains(name, "..") {
		return ErrInvalidBranch
	}
	if sha == "" || IsZeroOID(sha) {
		return ErrBranchMissing
	}
	dir, err := RepoPath(root, slug)
	if err != nil {
		return err
	}
	bin, err := LookGit()
	if err != nil {
		return err
	}
	if _, err := RevParseRaw(root, slug, sha); err != nil {
		return err
	}
	ref := "refs/tags/" + name
	if _, err := gitCmd(bin, "--git-dir="+dir, "show-ref", "--verify", "--quiet", ref).Output(); err == nil {
		return ErrTagExists
	}
	if err := gitCmd(bin, "--git-dir="+dir, "update-ref", ref, sha).Run(); err != nil {
		return err
	}
	return nil
}
