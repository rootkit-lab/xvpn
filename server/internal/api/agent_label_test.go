package api

import "testing"

func TestNormalizeCursorAgentLabel(t *testing.T) {
	ok, err := NormalizeCursorAgentLabel("Cursor (composer-2.5)")
	if err != nil || ok != "Cursor (composer-2.5)" {
		t.Fatalf("got %q %v", ok, err)
	}
	empty, err := NormalizeCursorAgentLabel("  ")
	if err != nil || empty != "" {
		t.Fatalf("empty: %q %v", empty, err)
	}
	if _, err := NormalizeCursorAgentLabel("GPT-4"); err == nil {
		t.Fatal("expected error for non-Cursor label")
	}
}
