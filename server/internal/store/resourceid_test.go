package store

import (
	"strings"
	"testing"
)

func TestNewPublicID(t *testing.T) {
	id, err := NewPublicID(PrefixServiceAccount)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(id, "sa-") {
		t.Fatalf("prefixo: %q", id)
	}
	id2, err := NewPublicID(PrefixServiceAccount)
	if err != nil {
		t.Fatal(err)
	}
	if id == id2 {
		t.Fatalf("ids colidiram: %q", id)
	}
}

func TestNewPublicID_EmptyPrefix(t *testing.T) {
	if _, err := NewPublicID("  "); err == nil {
		t.Fatal("esperava erro")
	}
}
