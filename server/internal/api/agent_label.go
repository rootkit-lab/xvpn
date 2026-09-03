package api

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// NormalizeCursorAgentLabel valida o rótulo de agente Cursor nas superfícies
// do forge (discussion, issue, PR). Vazio = comentário humano normal.
func NormalizeCursorAgentLabel(label string) (string, error) {
	label = strings.TrimSpace(label)
	if label == "" {
		return "", nil
	}
	if !strings.HasPrefix(label, "Cursor (") || !strings.HasSuffix(label, ")") {
		return "", fmt.Errorf("agent_label deve ser Cursor (<modelo>)")
	}
	if utf8.RuneCountInString(label) > 80 {
		return "", fmt.Errorf("agent_label longo demais")
	}
	return label, nil
}
