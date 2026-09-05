package api

import (
	"fmt"
	"strings"

	"github.com/rootkit-lab/xvpn/server/internal/store"
)

const issueHygieneMarker = "<!-- xgit-hygiene-bot -->"

// maybePostIssueHygieneBot comenta checklist F9 após abrir issue.
// Skip: autor RoleBot (evita loop), issue restricted, thread ausente.
func (a *App) maybePostIssueHygieneBot(proj store.Project, author store.User, issue store.Issue) {
	if issue.Restricted || issue.ThreadID == 0 {
		return
	}
	if author.Role == store.RoleBot || author.Username == "xbot" {
		return
	}
	bot, err := a.ensureXbotUser()
	if err != nil {
		return
	}
	body := issueHygieneChecklist(issue.Title, issue.Body)
	_ = a.postIssueCommentByNumber(proj, bot, issue.Number, body)
}

func issueHygieneChecklist(title, body string) string {
	bodyLower := strings.ToLower(body)
	has := func(needles ...string) bool {
		for _, n := range needles {
			if strings.Contains(bodyLower, strings.ToLower(n)) {
				return true
			}
		}
		return false
	}
	mark := func(ok bool) string {
		if ok {
			return "[x]"
		}
		return "[ ]"
	}

	objetivo := has("## objetivo", "## objectivo")
	escopo := has("## escopo")
	aceite := has("## critério de aceite", "## criterio de aceite", "critério de aceite")
	wire := has("## wireframe") && (has("_n/a", "n/a — sem ui", "sem ui") || has("┌", "flowchart", "wireframe aprovado") || len(body) > 200)
	melhorar := has("## como melhorar")
	// Dedup não dá para provar no body — fica aberto.
	dedup := false

	var b strings.Builder
	b.WriteString(issueHygieneMarker)
	b.WriteString("\n## Checklist XGIT (bot)\n\n")
	b.WriteString(fmt.Sprintf("- %s Dedup (`xg tarefa buscar` — abertas **e** fechadas)?\n", mark(dedup)))
	b.WriteString(fmt.Sprintf("- %s Secção **Objetivo**\n", mark(objetivo)))
	b.WriteString(fmt.Sprintf("- %s Secção **Escopo**\n", mark(escopo)))
	b.WriteString(fmt.Sprintf("- %s **Wireframe** (layout) ou `_N/A — sem UI_`\n", mark(wire)))
	b.WriteString(fmt.Sprintf("- %s **Critério de aceite**\n", mark(aceite)))
	b.WriteString(fmt.Sprintf("- %s **Como melhorar?** (1–3 quick wins)\n", mark(melhorar)))
	b.WriteString("\n_Comentário automático do `xbot` (F9). Título: `")
	b.WriteString(strings.TrimSpace(title))
	b.WriteString("`._\n")
	return b.String()
}
