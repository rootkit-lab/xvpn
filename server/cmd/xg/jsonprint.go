package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// printJSON emits indented JSON via encoding/json (RFC-strict).
//
// Warning: zsh/bash `echo` interprets backslash escapes and corrupts multiline
// string values. Scripts must use `printf '%s\n' "$json" | jq …`, pipe directly
// (`xg pr view N | jq …`), or `xg pr view N --jq EXPR`.
func printJSON(v any) error {
	return printJSONJQ(v, "")
}

func printJSONJQ(v any, jqExpr string) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	expr := strings.TrimSpace(jqExpr)
	if expr == "" {
		fmt.Println(string(data))
		return nil
	}
	jqPath, err := exec.LookPath("jq")
	if err != nil {
		return fmt.Errorf("jq necessário para --jq (instale jq ou omita a flag): %w", err)
	}
	cmd := exec.Command(jqPath, "-r", expr)
	cmd.Stdin = bytes.NewReader(append(data, '\n'))
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("jq: %w", err)
	}
	return nil
}
