package forge

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

const maxDiffBytes = 1 << 20

// CompareResult is the payload for GET …/compare.
type CompareResult struct {
	Base      string       `json:"base"`
	Head      string       `json:"head"`
	BaseSHA   string       `json:"base_sha"`
	HeadSHA   string       `json:"head_sha"`
	Ahead     int          `json:"ahead"`
	Behind    int          `json:"behind"`
	Mergeable string       `json:"mergeable"` // clean | conflict | unknown
	Commits   []CommitInfo `json:"commits"`
	Diff      string       `json:"diff"`
}

// CompareRange builds commits + diff + ahead/behind + mergeable for base...head.
func CompareRange(root, slug, base, head string, n int) (CompareResult, error) {
	out := CompareResult{Base: base, Head: head, Mergeable: "unknown", Commits: []CommitInfo{}}
	baseSHA, err := resolveRev(root, slug, base)
	if err != nil {
		return out, err
	}
	headSHA, err := resolveRev(root, slug, head)
	if err != nil {
		return out, err
	}
	out.BaseSHA = baseSHA
	out.HeadSHA = headSHA
	if baseSHA == headSHA {
		out.Mergeable = "clean"
		return out, nil
	}
	commits, err := CompareCommitsSHA(root, slug, baseSHA, headSHA, n)
	if err != nil {
		return out, err
	}
	out.Commits = commits
	diff, err := DiffUnifiedSHA(root, slug, baseSHA, headSHA)
	if err != nil {
		diff = ""
	}
	out.Diff = diff
	behind, ahead, err := AheadBehind(root, slug, baseSHA, headSHA)
	if err == nil {
		out.Behind = behind
		out.Ahead = ahead
	}
	out.Mergeable = MergeableStatus(root, slug, baseSHA, headSHA)
	return out, nil
}

// AheadBehind returns (behind, ahead) for base...head (left-right --count).
func AheadBehind(root, slug, baseSHA, headSHA string) (behind, ahead int, err error) {
	dir, err := RepoPath(root, slug)
	if err != nil {
		return 0, 0, err
	}
	bin, err := LookGit()
	if err != nil {
		return 0, 0, err
	}
	cmd := gitCmd(bin, "--git-dir="+dir, "rev-list", "--left-right", "--count", baseSHA+"..."+headSHA)
	out, err := cmd.Output()
	if err != nil {
		return 0, 0, err
	}
	fields := strings.Fields(strings.TrimSpace(string(out)))
	if len(fields) < 2 {
		return 0, 0, fmt.Errorf("rev-list count")
	}
	behind, _ = strconv.Atoi(fields[0])
	ahead, _ = strconv.Atoi(fields[1])
	return behind, ahead, nil
}

// MergeableStatus uses git merge-tree --write-tree (clean | conflict | unknown).
func MergeableStatus(root, slug, baseSHA, headSHA string) string {
	dir, err := RepoPath(root, slug)
	if err != nil {
		return "unknown"
	}
	bin, err := LookGit()
	if err != nil {
		return "unknown"
	}
	cmd := gitCmd(bin, "--git-dir="+dir, "merge-tree", "--write-tree", baseSHA, headSHA)
	err = cmd.Run()
	if err == nil {
		return "clean"
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 1 {
		return "conflict"
	}
	return "unknown"
}

// CompareCommits lista commits em head que não estão em base (base..head).
func CompareCommits(root, slug, base, head string, n int) ([]CommitInfo, error) {
	baseSHA, err := resolveRev(root, slug, base)
	if err != nil {
		return nil, err
	}
	headSHA, err := resolveRev(root, slug, head)
	if err != nil {
		return nil, err
	}
	return CompareCommitsSHA(root, slug, baseSHA, headSHA, n)
}

// CompareCommitsSHA lista commits em range SHA (base..head).
func CompareCommitsSHA(root, slug, baseSHA, headSHA string, n int) ([]CommitInfo, error) {
	if n <= 0 || n > 80 {
		n = 40
	}
	dir, err := RepoPath(root, slug)
	if err != nil {
		return nil, err
	}
	bin, err := LookGit()
	if err != nil {
		return nil, err
	}
	cmd := gitCmd(bin, "--git-dir="+dir, "log", "-n", strconv.Itoa(n),
		"--format=%H%x09%s%x09%an%x09%aI", baseSHA+".."+headSHA)
	out, err := cmd.Output()
	if err != nil {
		return []CommitInfo{}, nil
	}
	items := make([]CommitInfo, 0)
	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "\t", 4)
		if len(parts) < 4 {
			continue
		}
		items = append(items, CommitInfo{SHA: parts[0], Subject: parts[1], Author: parts[2], Date: parts[3]})
	}
	return items, nil
}

// DiffUnified devolve o diff unificado base...head (três pontos = merge-base).
func DiffUnified(root, slug, base, head string) (string, error) {
	baseSHA, err := resolveRev(root, slug, base)
	if err != nil {
		return "", err
	}
	headSHA, err := resolveRev(root, slug, head)
	if err != nil {
		return "", err
	}
	return DiffUnifiedSHA(root, slug, baseSHA, headSHA)
}

// DiffUnifiedSHA diff três pontos entre dois SHAs.
func DiffUnifiedSHA(root, slug, baseSHA, headSHA string) (string, error) {
	dir, err := RepoPath(root, slug)
	if err != nil {
		return "", err
	}
	bin, err := LookGit()
	if err != nil {
		return "", err
	}
	cmd := gitCmd(bin, "--git-dir="+dir, "diff", "--no-color", "--find-renames", baseSHA+"..."+headSHA)
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("diff indisponível")
	}
	if len(out) > maxDiffBytes {
		return string(out[:maxDiffBytes]) + "\n… (diff truncado)\n", nil
	}
	return string(out), nil
}

// MergeParentSHAs devolve (first-parent, second-parent) de um merge commit --no-ff.
func MergeParentSHAs(root, slug, mergeSHA string) (parent1, parent2 string, err error) {
	full, err := RevParseRaw(root, slug, strings.TrimSpace(mergeSHA))
	if err != nil {
		return "", "", err
	}
	dir, err := RepoPath(root, slug)
	if err != nil {
		return "", "", err
	}
	bin, err := LookGit()
	if err != nil {
		return "", "", err
	}
	cmd := gitCmd(bin, "--git-dir="+dir, "rev-list", "--parents", "-n", "1", full)
	out, err := cmd.Output()
	if err != nil {
		return "", "", fmt.Errorf("parents indisponíveis")
	}
	fields := strings.Fields(strings.TrimSpace(string(out)))
	// format: <commit> <parent1> [<parent2> ...]
	if len(fields) < 3 {
		return "", "", fmt.Errorf("não é merge commit")
	}
	return fields[1], fields[2], nil
}

// ArchiveZIP empacota a árvore de ref em um zip.
func ArchiveZIP(root, slug, ref string) ([]byte, error) {
	return archiveFormat(root, slug, ref, "zip")
}

// ArchiveTarGZ empacota a árvore de ref em tar.gz.
func ArchiveTarGZ(root, slug, ref string) ([]byte, error) {
	return archiveFormat(root, slug, ref, "tar.gz")
}

func archiveFormat(root, slug, ref, format string) ([]byte, error) {
	sha, err := resolveRev(root, slug, ref)
	if err != nil {
		return nil, err
	}
	dir, err := RepoPath(root, slug)
	if err != nil {
		return nil, err
	}
	bin, err := LookGit()
	if err != nil {
		return nil, err
	}
	cmd := gitCmd(bin, "--git-dir="+dir, "archive", "--format="+format, sha)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("archive falhou")
	}
	if len(out) > 32<<20 {
		return nil, fmt.Errorf("archive grande demais")
	}
	return out, nil
}
