package api

import (
	"bufio"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/rootkit-lab/xvpn/server/internal/driver"
	"github.com/rootkit-lab/xvpn/server/internal/store"
)

const (
	agentEventsMaxText  = 8 << 10
	agentEventsMaxItems = 200
	agentEventsDirRel   = ".cursor/agent"
)

type agentEventJSON struct {
	ID       string    `json:"id"`
	Kind     string    `json:"kind"`
	Title    string    `json:"title,omitempty"`
	Text     string    `json:"text,omitempty"`
	Tool     string    `json:"tool,omitempty"`
	At       time.Time `json:"at"`
	MemberID uint      `json:"member_id,omitempty"`
	Source   string    `json:"source,omitempty"` // codespace public id
}

func (a *App) handleCodespaceAgentEvents(c *gin.Context) {
	_, _, cs, ok := a.loadCodespace(c)
	if !ok {
		return
	}
	since := parseAgentEventsSince(c.Query("since"))
	root := a.codespaceFilesRoot(cs)
	items := readAgentEvents(root, cs.PublicID, 0, since)
	c.JSON(http.StatusOK, gin.H{"items": items, "cursor": agentEventsCursor(items)})
}

func (a *App) handleSwarmAgentEvents(c *gin.Context) {
	_, _, swarm, ok := a.loadSwarm(c)
	if !ok {
		return
	}
	since := parseAgentEventsSince(c.Query("since"))
	var runs []store.AgentSwarmRun
	_ = a.Store.DB.Where("swarm_id = ?", swarm.ID).Order("id asc").Find(&runs).Error
	var merged []agentEventJSON
	for _, run := range runs {
		if run.CodespacePublicID == "" {
			continue
		}
		var cs store.CodeSpace
		if err := a.Store.DB.Where("public_id = ?", run.CodespacePublicID).First(&cs).Error; err != nil {
			continue
		}
		root := a.codespaceFilesRoot(cs)
		merged = append(merged, readAgentEvents(root, cs.PublicID, run.MemberID, since)...)
	}
	sort.Slice(merged, func(i, j int) bool { return merged[i].At.Before(merged[j].At) })
	if len(merged) > agentEventsMaxItems {
		merged = merged[len(merged)-agentEventsMaxItems:]
	}
	c.JSON(http.StatusOK, gin.H{"items": merged, "cursor": agentEventsCursor(merged)})
}

func parseAgentEventsSince(raw string) time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}
	if ms, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if ms > 1_000_000_000_000 {
			return time.UnixMilli(ms)
		}
		return time.Unix(ms, 0)
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t
	}
	return time.Time{}
}

func agentEventsCursor(items []agentEventJSON) string {
	if len(items) == 0 {
		return ""
	}
	last := items[len(items)-1].At
	return strconv.FormatInt(last.UnixMilli(), 10)
}

func readAgentEvents(workspaceRoot, source string, memberID uint, since time.Time) []agentEventJSON {
	agentDir, err := safeAgentEventsDir(workspaceRoot)
	if err != nil {
		return nil
	}
	var out []agentEventJSON
	out = append(out, readAgentEventsJSONL(agentDir, source, memberID, since)...)
	out = append(out, readAgentEventLogs(agentDir, source, memberID, since)...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].At.Equal(out[j].At) {
			return out[i].ID < out[j].ID
		}
		return out[i].At.Before(out[j].At)
	})
	if len(out) > agentEventsMaxItems {
		out = out[len(out)-agentEventsMaxItems:]
	}
	return out
}

func safeAgentEventsDir(workspaceRoot string) (string, error) {
	root, err := filepath.Abs(filepath.Clean(workspaceRoot))
	if err != nil {
		return "", err
	}
	if err := driver.RejectSymlinks(root, root); err != nil {
		return "", err
	}
	dir, err := safeCodespaceFile(filepath.Dir(root), filepath.Base(root), agentEventsDirRel)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o750); err != nil && !os.IsExist(err) {
		return "", err
	}
	return dir, nil
}

func readAgentEventsJSONL(dir, source string, memberID uint, since time.Time) []agentEventJSON {
	path := filepath.Join(dir, "events.jsonl")
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []agentEventJSON
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), agentEventsMaxText+1024)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var raw struct {
			TS    string `json:"ts"`
			Kind  string `json:"kind"`
			Title string `json:"title"`
			Text  string `json:"text"`
			Name  string `json:"name"`
			Phase string `json:"phase"`
		}
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, raw.TS)
		if err != nil {
			at, err = time.Parse(time.RFC3339, raw.TS)
			if err != nil {
				continue
			}
		}
		if !since.IsZero() && !at.After(since) {
			continue
		}
		kind := strings.TrimSpace(raw.Kind)
		if kind == "" {
			kind = "status"
		}
		title := strings.TrimSpace(raw.Title)
		if title == "" && raw.Phase != "" {
			title = raw.Phase
		}
		if title == "" && raw.Name != "" {
			title = raw.Name
		}
		ev := agentEventJSON{
			ID:       "jsonl:" + source + ":" + strconv.Itoa(lineNo),
			Kind:     kind,
			Title:    redactAgentText(title),
			Text:     redactAgentText(trimAgentText(raw.Text)),
			Tool:     strings.TrimSpace(raw.Name),
			At:       at,
			MemberID: memberID,
			Source:   source,
		}
		out = append(out, ev)
	}
	return out
}

func readAgentEventLogs(dir, source string, memberID uint, since time.Time) []agentEventJSON {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []agentEventJSON
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".log") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		at := info.ModTime()
		if !since.IsZero() && !at.After(since) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		if err := driver.RejectSymlinks(dir, path); err != nil {
			continue
		}
		raw, err := os.ReadFile(path)
		if err != nil || len(raw) == 0 {
			continue
		}
		title, body := parseAgentLogFile(string(raw))
		kind := "tool"
		tool := ""
		parts := strings.SplitN(strings.TrimSuffix(e.Name(), ".log"), "-", 2)
		if len(parts) == 2 {
			tool = parts[1]
		}
		if tool == "run_terminal" {
			kind = "terminal"
		}
		out = append(out, agentEventJSON{
			ID:       "log:" + source + ":" + e.Name(),
			Kind:     kind,
			Title:    redactAgentText(title),
			Text:     redactAgentText(trimAgentText(body)),
			Tool:     tool,
			At:       at,
			MemberID: memberID,
			Source:   source,
		})
	}
	return out
}

func parseAgentLogFile(raw string) (title, body string) {
	raw = strings.TrimPrefix(raw, "\ufeff")
	if strings.HasPrefix(raw, "# ") {
		if i := strings.Index(raw, "\n"); i >= 0 {
			title = strings.TrimSpace(strings.TrimPrefix(raw[:i], "#"))
			body = strings.TrimSpace(raw[i+1:])
			return title, body
		}
	}
	return "", strings.TrimSpace(raw)
}

func trimAgentText(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > agentEventsMaxText {
		return s[:agentEventsMaxText] + "…"
	}
	return s
}

func redactAgentText(s string) string {
	return redactCiSecrets(s)
}
