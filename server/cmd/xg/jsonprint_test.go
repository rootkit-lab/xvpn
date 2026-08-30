package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestPrintJSON_roundTripMultiline(t *testing.T) {
	payload := map[string]any{
		"description": "## Summary\n- bullet\n",
		"status":      "open",
		"path":        `C:\new\tmp`,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["description"] != payload["description"] {
		t.Fatalf("description=%q", decoded["description"])
	}
	if decoded["path"] != payload["path"] {
		t.Fatalf("path=%q", decoded["path"])
	}
}

func TestPrintJSONJQ(t *testing.T) {
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("jq not installed")
	}
	oldStdout := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	err = printJSONJQ(map[string]any{"checks_status": "success", "status": "open"}, ".checks_status")
	_ = w.Close()
	os.Stdout = oldStdout
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(r)
	got := strings.TrimSpace(buf.String())
	if got != "success" {
		t.Fatalf("got %q", got)
	}
}

func TestShellEchoCorruptsJSON_document(t *testing.T) {
	// Documents why land-pr must use printf, not echo: zsh expands \n inside JSON.
	payload := map[string]any{"description": "a\nb"}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	corrupted := expandShellBackslashEscapes(string(data))
	if err := json.Unmarshal([]byte(corrupted), new(map[string]any)); err == nil {
		t.Fatal("expected shell-expanded JSON to be invalid")
	}
}

func expandShellBackslashEscapes(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			case 't':
				b.WriteByte('\t')
				i++
				continue
			case 'r':
				b.WriteByte('\r')
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
