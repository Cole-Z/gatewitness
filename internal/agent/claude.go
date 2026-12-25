package agent

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Cole-Z/gatewitness/internal/model"
)

// ParseClaudeFile extracts gate actions from a Claude Code JSONL session.
func ParseClaudeFile(path string) ([]model.AgentAction, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	sessionID := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	var actions []model.AgentAction
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			continue
		}
		texts := collectClaudeTexts(raw)
		at := extractTime(raw)
		seen := map[string]struct{}{}
		for _, text := range texts {
			if !IsGateRelated(text) {
				continue
			}
			kind := DetectKind(text)
			if kind == "" {
				continue
			}
			key := string(kind) + "|" + truncate(text, 200)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			actions = append(actions, model.AgentAction{
				Source:      "claude",
				SessionID:   sessionID,
				SessionPath: path,
				At:          at,
				Kind:        string(kind),
				Repo:        ExtractRepo(text),
				PRNumber:    ExtractPRNumber(text),
				RawCommand:  truncate(text, 500),
			})
		}
	}
	return actions, sc.Err()
}

func collectClaudeTexts(raw map[string]json.RawMessage) []string {
	var out []string
	for _, key := range []string{"message", "content", "text", "input", "toolInput", "tool_input", "command", "display"} {
		if v, ok := raw[key]; ok {
			out = append(out, flattenJSONText(v)...)
		}
	}
	if len(out) == 0 {
		// Full-line fallback for nested tool use blobs.
		b, _ := json.Marshal(raw)
		s := string(b)
		if IsGateRelated(s) {
			out = append(out, s)
		}
	}
	return out
}

func flattenJSONText(v json.RawMessage) []string {
	var s string
	if err := json.Unmarshal(v, &s); err == nil {
		return []string{s}
	}
	var arr []json.RawMessage
	if err := json.Unmarshal(v, &arr); err == nil {
		var out []string
		for _, item := range arr {
			out = append(out, flattenJSONText(item)...)
		}
		return out
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(v, &obj); err == nil {
		var out []string
		for _, key := range []string{"text", "content", "command", "input", "query", "cmd"} {
			if x, ok := obj[key]; ok {
				out = append(out, flattenJSONText(x)...)
			}
		}
		if len(out) == 0 {
			out = append(out, string(v))
		}
		return out
	}
	return []string{string(v)}
}

func extractTime(raw map[string]json.RawMessage) time.Time {
	for _, key := range []string{"timestamp", "time", "created_at", "createdAt", "ts"} {
		v, ok := raw[key]
		if !ok {
			continue
		}
		var s string
		if err := json.Unmarshal(v, &s); err == nil {
			if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
				return t
			}
			if t, err := time.Parse(time.RFC3339, s); err == nil {
				return t
			}
		}
		var f float64
		if err := json.Unmarshal(v, &f); err == nil {
			if f > 1e12 {
				return time.UnixMilli(int64(f)).UTC()
			}
			return time.Unix(int64(f), 0).UTC()
		}
	}
	return time.Time{}
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
