package forge

import (
	"regexp"
	"strconv"
)

var mrLinkIssueRe = regexp.MustCompile(`(?mi)(?:close[sd]?|fix(?:e[sd])?|resolve[sd]?)\s+#(\d+)`)

// LinkedIssueNumbers extracts issue numbers from PR description keywords (closes/fixes/resolves #n).
func LinkedIssueNumbers(text string) []uint {
	if text == "" {
		return nil
	}
	seen := map[uint]struct{}{}
	var out []uint
	for _, m := range mrLinkIssueRe.FindAllStringSubmatch(text, -1) {
		if len(m) < 2 {
			continue
		}
		n, err := strconv.ParseUint(m[1], 10, 32)
		if err != nil || n == 0 {
			continue
		}
		u := uint(n)
		if _, ok := seen[u]; ok {
			continue
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	return out
}
