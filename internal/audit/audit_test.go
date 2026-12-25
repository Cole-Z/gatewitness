package audit_test

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Cole-Z/gatewitness/internal/audit"
	"github.com/Cole-Z/gatewitness/internal/model"
	"github.com/Cole-Z/gatewitness/internal/report"
)

func demoPaths(t *testing.T) (fixture, claude, codex, hook string) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("no caller")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	base := filepath.Join(root, "examples", "fixture")
	return filepath.Join(base, "github", "demo.json"),
		filepath.Join(base, "sessions", "claude"),
		filepath.Join(base, "sessions", "codex"),
		filepath.Join(base, "hookproof", "hookproof.jsonl")
}

func TestDemoFixtureEndToEnd(t *testing.T) {
	fixture, claude, codex, hook := demoPaths(t)
	rep, err := audit.Run(audit.Options{
		FixturePath:  fixture,
		ClaudeRoots:  []string{claude},
		CodexRoots:   []string{codex},
		HookProofLog: hook,
	})
	if err != nil {
		t.Fatal(err)
	}
	report.Summarize(rep)
	if len(rep.Merges) != 4 {
		t.Fatalf("merges=%d", len(rep.Merges))
	}

	byPR := map[int]model.MergeEvidence{}
	for _, m := range rep.Merges {
		byPR[m.PRNumber] = m
	}

	if byPR[101].Attribution != model.AttributionHumanVerified {
		t.Fatalf("PR 101 want human-verified, got %s (%s)", byPR[101].Attribution, byPR[101].AttributionNote)
	}
	if byPR[102].Attribution != model.AttributionAgentAttributed {
		t.Fatalf("PR 102 want agent-attributed, got %s", byPR[102].Attribution)
	}
	if byPR[103].Attribution != model.AttributionUnknown {
		t.Fatalf("PR 103 want unknown, got %s", byPR[103].Attribution)
	}
	if byPR[104].Attribution != model.AttributionUnknown {
		t.Fatalf("PR 104 want unknown, got %s", byPR[104].Attribution)
	}

	if !hasAnomaly(byPR[102], model.AnomalyAgentViaHuman) {
		t.Fatal("PR 102 should flag agent via human")
	}
	if !hasAnomaly(byPR[103], model.AnomalyCheckAfterMerge) {
		t.Fatal("PR 103 should flag check after merge")
	}
	if !hasAnomaly(byPR[104], model.AnomalyStaleApproval) {
		t.Fatal("PR 104 should flag stale approval")
	}
	if rep.Summary.HumanVerified != 1 || rep.Summary.AgentAttributed != 1 || rep.Summary.UnknownAttribution != 2 {
		t.Fatalf("summary mismatch: %+v", rep.Summary)
	}
}

func hasAnomaly(m model.MergeEvidence, code model.AnomalyCode) bool {
	for _, a := range m.Anomalies {
		if a.Code == code {
			return true
		}
	}
	return false
}
