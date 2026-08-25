package gitssh

import (
	"bufio"
	"os/exec"
	"strings"

	"github.com/rootkit-lab/xvpn/server/internal/forge"
)

func listHeads(gitDir string) (map[string]string, error) {
	bin, err := forge.LookGit()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(bin, "-c", "safe.directory=*", "for-each-ref", "refs/heads", "--format=%(refname) %(objectname)")
	cmd.Dir = gitDir
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	heads := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		ref, sha, ok := strings.Cut(line, " ")
		if !ok || ref == "" || sha == "" {
			continue
		}
		heads[ref] = sha
	}
	return heads, sc.Err()
}

func diffHeads(before, after map[string]string) []forge.RefUpdate {
	zero := strings.Repeat("0", 40)
	seen := map[string]struct{}{}
	var updates []forge.RefUpdate
	for ref, newHex := range after {
		seen[ref] = struct{}{}
		oldHex := before[ref]
		if oldHex == newHex {
			continue
		}
		if oldHex == "" {
			oldHex = zero
		}
		updates = append(updates, forge.RefUpdate{Ref: ref, OldHex: oldHex, NewHex: newHex})
	}
	for ref, oldHex := range before {
		if _, ok := seen[ref]; ok {
			continue
		}
		updates = append(updates, forge.RefUpdate{Ref: ref, OldHex: oldHex, NewHex: zero})
	}
	return updates
}
