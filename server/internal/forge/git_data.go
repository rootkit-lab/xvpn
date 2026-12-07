package forge

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
	"time"
)

// WriteBlob grava um blob e devolve o SHA (Git Data API).
func WriteBlob(root, slug, content string, asBase64 bool) (string, error) {
	raw := []byte(content)
	if asBase64 {
		decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(content, "\n", ""))
		if err != nil {
			return "", err
		}
		raw = decoded
	}
	if len(raw) > maxBlobBytes {
		return "", fmt.Errorf("blob too large")
	}
	dir, err := RepoPath(root, slug)
	if err != nil {
		return "", err
	}
	bin, err := LookGit()
	if err != nil {
		return "", err
	}
	cmd := gitCmd(bin, "--git-dir="+dir, "hash-object", "-w", "--stdin")
	cmd.Stdin = bytes.NewReader(raw)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// GitTreeWrite é uma entrada de POST /git/trees.
type GitTreeWrite struct {
	Path    string
	Mode    string
	Type    string
	SHA     string
	Content string // se set e SHA vazio, grava blob primeiro
}

// CreateGitTree cria uma tree a partir de base_tree + entradas (GitHub Data API).
func CreateGitTree(root, slug, baseTree string, entries []GitTreeWrite) (string, error) {
	dir, err := RepoPath(root, slug)
	if err != nil {
		return "", err
	}
	bin, err := LookGit()
	if err != nil {
		return "", err
	}
	idx, err := os.CreateTemp("", "xgit-index-*")
	if err != nil {
		return "", err
	}
	idxPath := idx.Name()
	_ = idx.Close()
	defer os.Remove(idxPath)

	run := func(args ...string) ([]byte, error) {
		cmd := gitCmd(bin, append([]string{"--git-dir=" + dir}, args...)...)
		cmd.Env = append(cmd.Env, "GIT_INDEX_FILE="+idxPath)
		return cmd.Output()
	}
	if base := strings.TrimSpace(baseTree); base != "" {
		// GitHub aceita commit SHA em base_tree — resolve para ^{tree}.
		treeOID := base
		if out, err := gitCmd(bin, "--git-dir="+dir, "rev-parse", "--verify", base+"^{tree}").Output(); err == nil {
			treeOID = strings.TrimSpace(string(out))
		}
		if _, err := run("read-tree", treeOID); err != nil {
			return "", fmt.Errorf("read-tree: %w", err)
		}
	}
	for _, e := range entries {
		path := strings.Trim(strings.ReplaceAll(e.Path, "\\", "/"), "/")
		if path == "" || !validTreePath(path) {
			return "", ErrInvalidSlug
		}
		mode := strings.TrimSpace(e.Mode)
		if mode == "" {
			mode = "100644"
		}
		sha := strings.TrimSpace(e.SHA)
		if sha == "" && e.Content != "" {
			blob, err := WriteBlob(root, slug, e.Content, false)
			if err != nil {
				return "", err
			}
			sha = blob
		}
		if sha == "" {
			// GitHub: sha null = delete path from tree
			if _, err := run("update-index", "--force-remove", path); err != nil {
				return "", fmt.Errorf("remove %s: %w", path, err)
			}
			continue
		}
		if _, err := run("update-index", "--add", "--cacheinfo", mode+","+sha+","+path); err != nil {
			return "", fmt.Errorf("update-index %s: %w", path, err)
		}
	}
	out, err := run("write-tree")
	if err != nil {
		return "", fmt.Errorf("write-tree: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// CreateGitCommitOpts descreve POST /git/commits.
type CreateGitCommitOpts struct {
	Message        string
	Tree           string
	Parents        []string
	AuthorName     string
	AuthorEmail    string
	AuthorDate     string
	CommitterName  string
	CommitterEmail string
	CommitterDate  string
}

// CreateGitCommit cria um commit apontando para tree (commit-tree).
func CreateGitCommit(root, slug string, opts CreateGitCommitOpts) (string, error) {
	tree := strings.TrimSpace(opts.Tree)
	msg := strings.TrimSpace(opts.Message)
	if tree == "" || msg == "" {
		return "", ErrEmptyMessage
	}
	dir, err := RepoPath(root, slug)
	if err != nil {
		return "", err
	}
	bin, err := LookGit()
	if err != nil {
		return "", err
	}
	args := []string{"--git-dir=" + dir, "commit-tree", tree, "-m", msg}
	for _, p := range opts.Parents {
		p = strings.TrimSpace(p)
		if p != "" {
			args = append(args, "-p", p)
		}
	}
	cmd := gitCmd(bin, args...)
	an := strings.TrimSpace(opts.AuthorName)
	ae := strings.TrimSpace(opts.AuthorEmail)
	if an == "" {
		an = "xgit"
	}
	if ae == "" {
		ae = "xgit@corp.ihuull.com"
	}
	cn := strings.TrimSpace(opts.CommitterName)
	ce := strings.TrimSpace(opts.CommitterEmail)
	if cn == "" {
		cn = an
	}
	if ce == "" {
		ce = ae
	}
	now := time.Now().Format(time.RFC3339)
	ad := strings.TrimSpace(opts.AuthorDate)
	if ad == "" {
		ad = now
	}
	cd := strings.TrimSpace(opts.CommitterDate)
	if cd == "" {
		cd = now
	}
	cmd.Env = append(cmd.Env,
		"GIT_AUTHOR_NAME="+an,
		"GIT_AUTHOR_EMAIL="+ae,
		"GIT_AUTHOR_DATE="+ad,
		"GIT_COMMITTER_NAME="+cn,
		"GIT_COMMITTER_EMAIL="+ce,
		"GIT_COMMITTER_DATE="+cd,
	)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
