package store

import (
	"strings"
	"testing"
)

func TestValidEnvironmentName(t *testing.T) {
	ok := []string{"production", "staging", "prod-1", "QA_ENV", "a"}
	for _, n := range ok {
		if !ValidEnvironmentName(n) {
			t.Fatalf("esperava válido: %q", n)
		}
	}
	bad := []string{"", "1prod", "-x", "has space", "too-long-" + strings.Repeat("x", 60)}
	for _, n := range bad {
		if ValidEnvironmentName(n) {
			t.Fatalf("esperava inválido: %q", n)
		}
	}
}
