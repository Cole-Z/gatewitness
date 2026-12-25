package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseClaudeFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sess.jsonl")
	content := `{"timestamp":"2026-03-12T18:03:00Z","message":{"content":[{"type":"tool_use","input":{"command":"gh pr review 102 --repo acme/payments-api --approve"}}]}}
{"timestamp":"2026-03-12T18:22:00Z","message":{"content":[{"type":"tool_use","input":{"command":"gh pr merge 102 --repo acme/payments-api"}}]}}
{"timestamp":"2026-03-12T18:23:00Z","message":{"content":"just chatting"}}
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	actions, err := ParseClaudeFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) < 2 {
		t.Fatalf("want >=2 actions, got %d: %+v", len(actions), actions)
	}
	if actions[0].Source != "claude" || actions[0].PRNumber != 102 {
		t.Fatalf("unexpected action: %+v", actions[0])
	}
	if actions[0].Kind != "approve" {
		t.Fatalf("kind=%s", actions[0].Kind)
	}
}

func TestParseCodexFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sess.jsonl")
	content := `{"timestamp":"2026-03-12T18:03:00Z","payload":{"command":"gh api repos/acme/payments-api/pulls/55/reviews -f event=APPROVE"}}
{"timestamp":"2026-03-12T19:00:00Z","payload":{"message":"no gate action here"}}
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	actions, err := ParseCodexFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 1 {
		t.Fatalf("want 1 action, got %d", len(actions))
	}
	if actions[0].Source != "codex" || actions[0].PRNumber != 55 {
		t.Fatalf("unexpected: %+v", actions[0])
	}
}

func TestScanSessionsMissingRoot(t *testing.T) {
	actions, err := ScanSessions(ScanOptions{
		ClaudeRoots: []string{filepath.Join(t.TempDir(), "missing")},
		CodexRoots:  nil,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 0 {
		t.Fatalf("expected empty, got %d", len(actions))
	}
}
