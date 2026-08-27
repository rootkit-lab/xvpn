package monitor

import (
	"strings"
)

// NormalizeProbeErr mapeia erros de dial/HTTP/FS para um summary curto e
// estável (UI). O detail guarda a mensagem técnica completa para debug.
func NormalizeProbeErr(err error) (summary, detail string) {
	if err == nil {
		return "", ""
	}
	detail = err.Error()
	msg := strings.ToLower(detail)
	switch {
	case strings.Contains(msg, "no route to host"):
		return "sem rota até o host", detail
	case strings.Contains(msg, "connection refused"):
		return "conexão recusada", detail
	case strings.Contains(msg, "i/o timeout"),
		strings.Contains(msg, "deadline exceeded"),
		strings.Contains(msg, "context deadline exceeded"):
		return "timeout", detail
	case strings.Contains(msg, "network is unreachable"):
		return "rede inalcançável", detail
	case strings.Contains(msg, "connection reset"):
		return "conexão reiniciada", detail
	case strings.Contains(msg, "no such host"),
		strings.Contains(msg, "name or service not known"):
		return "DNS / host desconhecido", detail
	case strings.Contains(msg, "certificate"),
		strings.Contains(msg, "tls:"):
		return "falha TLS", detail
	case strings.Contains(msg, "no such file"),
		strings.Contains(msg, "not exist"):
		return "caminho inexistente", detail
	case strings.Contains(msg, "permission denied"):
		return "permissão negada", detail
	default:
		if len(detail) > 72 || strings.Contains(detail, "dial tcp") || strings.HasPrefix(detail, "Get ") {
			return "falha de probe", detail
		}
		return detail, detail
	}
}
