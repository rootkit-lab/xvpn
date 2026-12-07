package store

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"
)

// Resource ID prefixes (PLAN.md §6.0). Opaque public identifiers alongside
// internal uint primary keys.
const (
	PrefixServiceAccount = "sa"
	PrefixAPIKey         = "key"
	PrefixXContainer     = "xc"
	PrefixNetwork        = "net"
	PrefixService        = "svc"
	PrefixClient         = "cli"
	PrefixUsage          = "usg"
	PrefixInvoice        = "inv"
)

const publicIDBytes = 12 // 96 bits → ~16 chars base64url

// NewPublicID returns "<prefix>-<random>" suitable for unique PublicID columns.
func NewPublicID(prefix string) (string, error) {
	prefix = strings.TrimSpace(strings.ToLower(prefix))
	if prefix == "" {
		return "", fmt.Errorf("prefixo de resource id vazio")
	}
	buf := make([]byte, publicIDBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("gerando resource id: %w", err)
	}
	return prefix + "-" + base64.RawURLEncoding.EncodeToString(buf), nil
}
