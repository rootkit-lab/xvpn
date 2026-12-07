package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReadAgentEvents_JSONLAndLogs(t *testing.T) {
	root := t.TempDir()
	agent := filepath.Join(root, ".cursor", "agent")
	if err := os.MkdirAll(agent, 0o750); err != nil {
		t.Fatal(err)
	}
	jsonl := `{"ts":"2026-09-02T04:05:12Z","kind":"status","phase":"thinking","text":"Planning scan"}
{"ts":"2026-09-02T04:05:22Z","kind":"tool","name":"read_file","title":"read_file server/main.go","text":"package main"}
`
	if err := os.WriteFile(filepath.Join(agent, "events.jsonl"), []byte(jsonl), 0o640); err != nil {
		t.Fatal(err)
	}
	logBody := "# grep TODO\n\n./main.go:1:TODO fix\n"
	logPath := filepath.Join(agent, "abc-run_terminal.log")
	if err := os.WriteFile(logPath, []byte(logBody), 0o640); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(logPath, time.Unix(1756788325, 0), time.Unix(1756788325, 0))

	items := readAgentEvents(root, "aabbccddeeff", 3, time.Time{})
	if len(items) < 3 {
		t.Fatalf("expected >=3 events, got %d: %+v", len(items), items)
	}
	foundStatus := false
	foundTool := false
	for _, it := range items {
		if it.Kind == "status" && it.Title == "thinking" {
			foundStatus = true
		}
		if it.Tool == "read_file" && it.Kind == "tool" {
			foundTool = true
		}
		if it.Kind == "terminal" && it.Tool == "run_terminal" {
			if !strings.Contains(it.Text, "TODO") {
				t.Fatalf("terminal text: %q", it.Text)
			}
		}
	}
	if !foundStatus {
		t.Fatal("missing status/thinking event")
	}
	if !foundTool {
		t.Fatal("missing read_file tool event")
	}
	if items[len(items)-1].MemberID != 3 {
		t.Fatalf("member_id not propagated")
	}
}

func TestReadAgentEvents_SinceFilter(t *testing.T) {
	root := t.TempDir()
	agent := filepath.Join(root, ".cursor", "agent")
	if err := os.MkdirAll(agent, 0o750); err != nil {
		t.Fatal(err)
	}
	jsonl := `{"ts":"2026-09-02T04:05:12Z","kind":"status","phase":"thinking"}
{"ts":"2026-09-02T04:06:01Z","kind":"reply","text":"done"}
`
	if err := os.WriteFile(filepath.Join(agent, "events.jsonl"), []byte(jsonl), 0o640); err != nil {
		t.Fatal(err)
	}
	since := time.Date(2026, 9, 2, 4, 5, 30, 0, time.UTC)
	items := readAgentEvents(root, "id", 0, since)
	if len(items) != 1 || items[0].Kind != "reply" {
		t.Fatalf("since filter: %+v", items)
	}
}

func TestRedactAgentText(t *testing.T) {
	in := "Authorization: Bearer secret-token-abc"
	out := redactAgentText(in)
	if out == in || strings.Contains(out, "secret-token") {
		t.Fatalf("not redacted: %q", out)
	}
}
