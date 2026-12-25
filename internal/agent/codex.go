package agent

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/Cole-Z/gatewitness/internal/model"
)

// ParseCodexFile extracts gate actions from a Codex JSONL session.
func ParseCodexFile(path string) ([]model.AgentAction, error) {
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
		texts := collectCodexTexts(raw)
		at := extractTime(raw)
		if at.IsZero() {
			// Codex sometimes nests timestamps under "payload".
			if p, ok := raw["payload"]; ok {
				var nested map[string]json.RawMessage
				if json.Unmarshal(p, &nested) == nil {
					at = extractTime(nested)
				}
			}
		}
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
				Source:      "codex",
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

func collectCodexTexts(raw map[string]json.RawMessage) []string {
	var out []string
	for _, key := range []string{"message", "content", "text", "command", "input", "payload", "item"} {
		if v, ok := raw[key]; ok {
			out = append(out, flattenJSONText(v)...)
		}
	}
	if len(out) == 0 {
		b, _ := json.Marshal(raw)
		s := string(b)
		if IsGateRelated(s) {
			out = append(out, s)
		}
	}
	return out
}

// DefaultClaudeRoots returns typical Claude Code session roots.
func DefaultClaudeRoots() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return []string{filepath.Join(home, ".claude", "projects")}
}

// DefaultCodexRoots returns typical Codex session roots.
func DefaultCodexRoots() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	return []string{filepath.Join(home, ".codex", "sessions")}
}
