package forge

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// CommitDetail é um commit com mensagem completa e autor (GraphQL / release-please).
type CommitDetail struct {
	SHA         string
	Message     string
	AuthorName  string
	AuthorEmail string
}

// ListCommitHistory pagina o histórico first-parent a partir de ref.
// afterSHA, se não vazio, começa nos pais desse commit (cursor estilo GitHub).
func ListCommitHistory(root, slug, ref, afterSHA string, first int) ([]CommitDetail, bool, error) {
	if first <= 0 {
		first = 10
	}
	if first > 100 {
		first = 100
	}
	start := strings.TrimSpace(ref)
	if after := strings.TrimSpace(afterSHA); after != "" {
		start = after + "^"
	}
	sha, err := resolveRev(root, slug, start)
	if err != nil {
		// after^ inexistente (root commit) → página vazia
		if afterSHA != "" {
			return nil, false, nil
		}
		return nil, false, err
	}
	dir, err := RepoPath(root, slug)
	if err != nil {
		return nil, false, err
	}
	bin, err := LookGit()
	if err != nil {
		return nil, false, err
	}
	// first+1 para detectar hasNextPage
	cmd := gitCmd(bin, "--git-dir="+dir, "log", "--first-parent", "-n", strconv.Itoa(first+1),
		"--format=%H%x00%B%x00%an%x00%ae%x00%x1e", sha)
	out, err := cmd.Output()
	if err != nil {
		return nil, false, ErrEmptyRepo
	}
	records := strings.Split(string(out), "\x1e")
	items := make([]CommitDetail, 0, first)
	for _, rec := range records {
		rec = strings.TrimSpace(rec)
		if rec == "" {
			continue
		}
		parts := strings.SplitN(rec, "\x00", 4)
		if len(parts) < 4 {
			continue
		}
		items = append(items, CommitDetail{
			SHA:         strings.TrimSpace(parts[0]),
			Message:     strings.TrimRight(parts[1], "\n"),
			AuthorName:  parts[2],
			AuthorEmail: strings.TrimSpace(parts[3]),
		})
	}
	hasNext := len(items) > first
	if hasNext {
		items = items[:first]
	}
	return items, hasNext, nil
}

// CommitView is the payload for GET …/commits/:sha.
type CommitView struct {
	SHA     string   `json:"sha"`
	Subject string   `json:"subject"`
	Message string   `json:"message"`
	Author  string   `json:"author"`
	Date    string   `json:"date"`
	Parents []string `json:"parents"`
	Files   []string `json:"files"`
	Diff    string   `json:"diff"`
}

// GetCommitView resolves sha (short/full) and returns message, parents, files, diff.
func GetCommitView(root, slug, rev string) (CommitView, error) {
	var empty CommitView
	full, err := RevParseRaw(root, slug, strings.TrimSpace(rev))
	if err != nil {
		return empty, err
	}
	dir, err := RepoPath(root, slug)
	if err != nil {
		return empty, err
	}
	bin, err := LookGit()
	if err != nil {
		return empty, err
	}
	cmd := gitCmd(bin, "--git-dir="+dir, "log", "-n", "1",
		"--format=%H%x00%s%x00%B%x00%an%x00%aI", full)
	out, err := cmd.Output()
	if err != nil {
		return empty, ErrBranchMissing
	}
	parts := strings.SplitN(string(out), "\x00", 5)
	if len(parts) < 5 {
		return empty, fmt.Errorf("commit parse")
	}
	view := CommitView{
		SHA:     strings.TrimSpace(parts[0]),
		Subject: parts[1],
		Message: strings.TrimRight(parts[2], "\n"),
		Author:  parts[3],
		Date:    strings.TrimSpace(parts[4]),
		Parents: []string{},
		Files:   []string{},
	}
	parents, _ := commitParents(root, slug, view.SHA)
	view.Parents = parents
	files, err := CommitChangedFiles(root, slug, view.SHA, 300)
	if err == nil {
		view.Files = files
	}
	view.Diff = commitDiff(root, slug, view.SHA, parents)
	return view, nil
}

func commitParents(root, slug, sha string) ([]string, error) {
	dir, err := RepoPath(root, slug)
	if err != nil {
		return nil, err
	}
	bin, err := LookGit()
	if err != nil {
		return nil, err
	}
	cmd := gitCmd(bin, "--git-dir="+dir, "rev-list", "--parents", "-n", "1", sha)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	fields := strings.Fields(strings.TrimSpace(string(out)))
	if len(fields) < 2 {
		return []string{}, nil
	}
	return fields[1:], nil
}

func commitDiff(root, slug, sha string, parents []string) string {
	dir, err := RepoPath(root, slug)
	if err != nil {
		return ""
	}
	bin, err := LookGit()
	if err != nil {
		return ""
	}
	var cmd *exec.Cmd
	if len(parents) == 0 {
		cmd = gitCmd(bin, "--git-dir="+dir, "show", "--format=", "--find-renames", "--no-color", sha)
	} else if len(parents) == 1 {
		d, err := DiffUnifiedSHA(root, slug, parents[0], sha)
		if err != nil {
			return ""
		}
		return d
	} else {
		// merge: first-parent diff
		d, err := DiffUnifiedSHA(root, slug, parents[0], sha)
		if err != nil {
			return ""
		}
		return d
	}
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	if len(out) > maxDiffBytes {
		return string(out[:maxDiffBytes]) + "\n… (diff truncado)\n"
	}
	return string(out)
}

// CommitChangedFiles lista paths alterados num commit (inclui merge).
func CommitChangedFiles(root, slug, sha string, limit int) ([]string, error) {
	if limit <= 0 || limit > 300 {
		limit = 100
	}
	full, err := RevParseRaw(root, slug, strings.TrimSpace(sha))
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
	cmd := gitCmd(bin, "--git-dir="+dir, "diff-tree", "--no-commit-id", "--name-only", "-r", "-m", "--root", full)
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("diff-tree falhou")
	}
	seen := map[string]struct{}{}
	paths := make([]string, 0)
	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		p := strings.TrimSpace(line)
		if p == "" || !validTreePath(p) {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		paths = append(paths, p)
		if len(paths) >= limit {
			break
		}
	}
	return paths, nil
}

// FindMergeCommitByPRNumber localiza o commit de merge --no-ff com a mensagem padrão do forge.
func FindMergeCommitByPRNumber(root, slug, branch string, number uint) (string, error) {
	if number == 0 {
		return "", ErrBranchMissing
	}
	sha, err := resolveRev(root, slug, branch)
	if err != nil {
		return "", err
	}
	dir, err := RepoPath(root, slug)
	if err != nil {
		return "", err
	}
	bin, err := LookGit()
	if err != nil {
		return "", err
	}
	grep := fmt.Sprintf("Merge pull request #%d ", number)
	cmd := gitCmd(bin, "--git-dir="+dir, "log", "--first-parent", "-n", "1",
		"--grep="+grep, "--fixed-strings", "--format=%H", sha)
	out, err := cmd.Output()
	if err != nil {
		return "", ErrBranchMissing
	}
	oid := strings.TrimSpace(string(out))
	if oid == "" {
		return "", ErrBranchMissing
	}
	return oid, nil
}

// DiffNameOnly lista ficheiros alterados entre base e head (três pontos).
func DiffNameOnly(root, slug, base, head string, limit int) ([]string, error) {
	if limit <= 0 || limit > 300 {
		limit = 100
	}
	baseSHA, err := resolveRev(root, slug, base)
	if err != nil {
		return nil, err
	}
	headSHA, err := resolveRev(root, slug, head)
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
	cmd := gitCmd(bin, "--git-dir="+dir, "diff", "--name-only", "--find-renames", baseSHA+"..."+headSHA)
	out, err := cmd.Output()
	if err != nil {
		return []string{}, nil
	}
	paths := make([]string, 0)
	for _, line := range strings.Split(strings.ReplaceAll(string(out), "\r\n", "\n"), "\n") {
		p := strings.TrimSpace(line)
		if p == "" {
			continue
		}
		paths = append(paths, p)
		if len(paths) >= limit {
			break
		}
	}
	return paths, nil
}
