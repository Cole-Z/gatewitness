package correlate

import (
	"testing"
	"time"

	"github.com/Cole-Z/gatewitness/internal/model"
)

func TestApplyAgentAttributed(t *testing.T) {
	merged := time.Date(2026, 3, 12, 18, 25, 0, 0, time.UTC)
	merges := []model.MergeEvidence{{
		Repo:     "acme/payments-api",
		PRNumber: 102,
		MergedAt: merged,
		Approvals: []model.Approval{{
			User:        "jordan-dev",
			SubmittedAt: merged.Add(-20 * time.Minute),
		}},
	}}
	actions := []model.AgentAction{{
		Source:    "claude",
		PRNumber:  102,
		Repo:      "acme/payments-api",
		Kind:      "approve",
		At:        merged.Add(-22 * time.Minute),
		SessionID: "s1",
	}}
	out := Apply(merges, actions, DefaultOptions())
	if out[0].Attribution != model.AttributionAgentAttributed {
		t.Fatalf("got %s", out[0].Attribution)
	}
}

func TestApplyUnknownWhenNoMatch(t *testing.T) {
	merges := []model.MergeEvidence{{
		Repo:     "acme/payments-api",
		PRNumber: 103,
		MergedAt: time.Date(2026, 3, 13, 20, 15, 0, 0, time.UTC),
	}}
	out := Apply(merges, nil, DefaultOptions())
	if out[0].Attribution != model.AttributionUnknown {
		t.Fatalf("absence of logs must be unknown, got %s", out[0].Attribution)
	}
}

func TestApplyHumanVerifiedHookProof(t *testing.T) {
	merged := time.Date(2026, 3, 10, 15, 12, 0, 0, time.UTC)
	tty := true
	merges := []model.MergeEvidence{{
		Repo:     "acme/payments-api",
		PRNumber: 101,
		MergedAt: merged,
		Approvals: []model.Approval{{
			User:        "sam-lead",
			SubmittedAt: merged.Add(-12 * time.Minute),
		}},
	}}
	actions := []model.AgentAction{{
		Source:      "hookproof",
		PRNumber:    101,
		Repo:        "acme/payments-api",
		Kind:        "approve",
		At:          merged.Add(-12 * time.Minute),
		TTY:         &tty,
		ParentChain: []string{"zsh(1)"},
	}}
	out := Apply(merges, actions, DefaultOptions())
	if out[0].Attribution != model.AttributionHumanVerified {
		t.Fatalf("got %s note=%s", out[0].Attribution, out[0].AttributionNote)
	}
}

func TestApplyHookProofAgentEnv(t *testing.T) {
	merged := time.Date(2026, 3, 12, 18, 25, 0, 0, time.UTC)
	tty := false
	merges := []model.MergeEvidence{{
		Repo:     "acme/x",
		PRNumber: 1,
		MergedAt: merged,
	}}
	actions := []model.AgentAction{{
		Source:   "hookproof",
		PRNumber: 1,
		Repo:     "acme/x",
		Kind:     "approve",
		At:       merged,
		TTY:      &tty,
		EnvHints: []string{"CLAUDECODE=1"},
	}}
	out := Apply(merges, actions, DefaultOptions())
	if out[0].Attribution != model.AttributionAgentAttributed {
		t.Fatalf("got %s", out[0].Attribution)
	}
}

func TestWrongPRNoMatch(t *testing.T) {
	merged := time.Now().UTC()
	merges := []model.MergeEvidence{{Repo: "a/b", PRNumber: 1, MergedAt: merged}}
	actions := []model.AgentAction{{
		Source: "claude", PRNumber: 2, Repo: "a/b", Kind: "approve", At: merged,
	}}
	out := Apply(merges, actions, DefaultOptions())
	if out[0].Attribution != model.AttributionUnknown {
		t.Fatalf("got %s", out[0].Attribution)
	}
}
