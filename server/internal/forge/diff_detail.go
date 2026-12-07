package forge

import (
	"fmt"
	"strconv"
	"strings"
)

// DiffFileEntry is one changed path with stats and optional patch hunk.
type DiffFileEntry struct {
	Path      string `json:"path"`
	OldPath   string `json:"old_path,omitempty"`
	Status    string `json:"status"`
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
	Patch     string `json:"patch"`
}

// DiffDetail is unified diff plus per-file breakdown.
type DiffDetail struct {
	Diff      string          `json:"diff"`
	Files     []DiffFileEntry `json:"files"`
	Additions int             `json:"additions"`
	Deletions int             `json:"deletions"`
}

// DiffDetailed returns unified diff and per-file stats/patches (three-dot range).
func DiffDetailed(root, slug, base, head string) (DiffDetail, error) {
	baseSHA, err := resolveRev(root, slug, base)
	if err != nil {
		return DiffDetail{}, err
	}
	headSHA, err := resolveRev(root, slug, head)
	if err != nil {
		return DiffDetail{}, err
	}
	return DiffDetailedSHA(root, slug, baseSHA, headSHA)
}

// DiffDetailedSHA is DiffDetailed with resolved SHAs.
func DiffDetailedSHA(root, slug, baseSHA, headSHA string) (DiffDetail, error) {
	raw, err := DiffUnifiedSHA(root, slug, baseSHA, headSHA)
	if err != nil {
		return DiffDetail{}, err
	}
	meta, err := diffFileMeta(root, slug, baseSHA, headSHA)
	if err != nil {
		meta = map[string]DiffFileEntry{}
	}
	patches := splitUnifiedDiff(raw)
	files := make([]DiffFileEntry, 0, len(meta))
	var addTotal, delTotal int
	seen := map[string]struct{}{}
	for path, m := range meta {
		if p, ok := patches[path]; ok {
			m.Patch = p
		} else if op := m.OldPath; op != "" {
			if p, ok := patches[op]; ok {
				m.Patch = p
			}
		}
		files = append(files, m)
		addTotal += m.Additions
		delTotal += m.Deletions
		seen[path] = struct{}{}
	}
	// Patches without numstat (edge case)
	for path, patch := range patches {
		if _, ok := seen[path]; ok {
			continue
		}
		files = append(files, DiffFileEntry{Path: path, Status: "modified", Patch: patch})
	}
	sortDiffFiles(files)
	return DiffDetail{
		Diff:      raw,
		Files:     files,
		Additions: addTotal,
		Deletions: delTotal,
	}, nil
}

func sortDiffFiles(files []DiffFileEntry) {
	for i := 0; i < len(files); i++ {
		for j := i + 1; j < len(files); j++ {
			if files[j].Path < files[i].Path {
				files[i], files[j] = files[j], files[i]
			}
		}
	}
}

func diffFileMeta(root, slug, baseSHA, headSHA string) (map[string]DiffFileEntry, error) {
	dir, err := RepoPath(root, slug)
	if err != nil {
		return nil, err
	}
	bin, err := LookGit()
	if err != nil {
		return nil, err
	}
	rangeArg := baseSHA + "..." + headSHA
	nsCmd := gitCmd(bin, "--git-dir="+dir, "diff", "--name-status", "--find-renames", rangeArg)
	nsOut, err := nsCmd.Output()
	if err != nil {
		return nil, fmt.Errorf("name-status")
	}
	statCmd := gitCmd(bin, "--git-dir="+dir, "diff", "--numstat", rangeArg)
	statOut, err := statCmd.Output()
	if err != nil {
		return nil, fmt.Errorf("numstat")
	}
	stats := parseNumstat(string(statOut))
	out := map[string]DiffFileEntry{}
	for _, line := range strings.Split(strings.ReplaceAll(string(nsOut), "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			continue
		}
		code := parts[0]
		entry := DiffFileEntry{}
		switch {
		case strings.HasPrefix(code, "R") || strings.HasPrefix(code, "C"):
			if len(parts) < 3 {
				continue
			}
			entry.OldPath = parts[1]
			entry.Path = parts[2]
			if strings.HasPrefix(code, "R") {
				entry.Status = "renamed"
			} else {
				entry.Status = "copied"
			}
		case code == "A":
			entry.Path = parts[1]
			entry.Status = "added"
		case code == "D":
			entry.Path = parts[1]
			entry.Status = "deleted"
		case code == "M", code == "T":
			entry.Path = parts[1]
			entry.Status = "modified"
		default:
			entry.Path = parts[1]
			entry.Status = "modified"
		}
		if st, ok := stats[entry.Path]; ok {
			entry.Additions = st.add
			entry.Deletions = st.del
		} else if entry.OldPath != "" {
			if st, ok := stats[entry.OldPath]; ok {
				entry.Additions = st.add
				entry.Deletions = st.del
			}
		}
		out[entry.Path] = entry
	}
	return out, nil
}

type lineStat struct {
	add, del int
}

func parseNumstat(raw string) map[string]lineStat {
	out := map[string]lineStat{}
	for _, line := range strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			continue
		}
		add, del := 0, 0
		if parts[0] != "-" {
			add, _ = strconv.Atoi(parts[0])
		}
		if parts[1] != "-" {
			del, _ = strconv.Atoi(parts[1])
		}
		out[parts[2]] = lineStat{add: add, del: del}
	}
	return out
}

func splitUnifiedDiff(raw string) map[string]string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return map[string]string{}
	}
	lines := strings.Split(raw, "\n")
	var chunks []string
	var cur strings.Builder
	for _, line := range lines {
		if strings.HasPrefix(line, "diff --git ") && cur.Len() > 0 {
			chunks = append(chunks, cur.String())
			cur.Reset()
		}
		if cur.Len() > 0 || strings.HasPrefix(line, "diff --git ") {
			cur.WriteString(line)
			cur.WriteByte('\n')
		}
	}
	if cur.Len() > 0 {
		chunks = append(chunks, cur.String())
	}
	out := map[string]string{}
	for _, chunk := range chunks {
		path := parseDiffGitPath(chunk)
		if path == "" {
			continue
		}
		out[path] = chunk
	}
	return out
}

func parseDiffGitPath(chunk string) string {
	first, _, ok := strings.Cut(chunk, "\n")
	if !ok {
		first = chunk
	}
	first = strings.TrimSpace(first)
	if !strings.HasPrefix(first, "diff --git ") {
		return ""
	}
	rest := strings.TrimPrefix(first, "diff --git ")
	fields := strings.Fields(rest)
	if len(fields) < 2 {
		return ""
	}
	bPath := fields[1]
	return strings.TrimPrefix(bPath, "b/")
}
