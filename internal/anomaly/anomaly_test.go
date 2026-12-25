package anomaly

import (
	"testing"
	"time"

	"github.com/Cole-Z/gatewitness/internal/model"
)

func TestStaleApproval(t *testing.T) {
	m := model.MergeEvidence{
		Author:               "a",
		MergedBy:             "b",
		MergedAt:             time.Now().UTC(),
		CommitsAfterApproval: []string{"abc1234"},
		Attribution:          model.AttributionUnknown,
	}
	findings := Detect(m, DefaultOptions())
	if !hasCode(findings, model.AnomalyStaleApproval) {
		t.Fatalf("missing stale approval: %+v", findings)
	}
}

func TestCheckAfterMerge(t *testing.T) {
	merged := time.Date(2026, 3, 13, 20, 15, 0, 0, time.UTC)
	done := merged.Add(15 * time.Minute)
	m := model.MergeEvidence{
		MergedAt:    merged,
		Attribution: model.AttributionUnknown,
		Checks: []model.Check{{
			Name:        "ci/tests",
			Status:      "completed",
			Conclusion:  "success",
			CompletedAt: &done,
		}},
	}
	findings := Detect(m, DefaultOptions())
	if !hasCode(findings, model.AnomalyCheckAfterMerge) {
		t.Fatalf("missing check-after-merge: %+v", findings)
	}
}

func TestAgentViaHuman(t *testing.T) {
	m := model.MergeEvidence{Attribution: model.AttributionAgentAttributed}
	findings := Detect(m, DefaultOptions())
	if !hasCode(findings, model.AnomalyAgentViaHuman) {
		t.Fatal("expected agent_via_human_account")
	}
}

func TestSelfApprovalAndSingleActor(t *testing.T) {
	m := model.MergeEvidence{
		Author:   "jordan-dev",
		MergedBy: "jordan-dev",
		Approvals: []model.Approval{{
			User: "jordan-dev",
		}},
		Attribution: model.AttributionUnknown,
	}
	findings := Detect(m, DefaultOptions())
	if !hasCode(findings, model.AnomalySelfApproval) {
		t.Fatal("expected self-approval")
	}
	if !hasCode(findings, model.AnomalySingleActor) {
		t.Fatal("expected single-actor")
	}
}

func TestUnprotectedBranch(t *testing.T) {
	m := model.MergeEvidence{
		BaseBranch:  "main",
		Attribution: model.AttributionUnknown,
		BranchProtection: &model.BranchProtectionStatus{
			Protected: false,
			Verified:  true,
			Source:    "branch_protection",
		},
	}
	findings := Detect(m, DefaultOptions())
	if !hasCode(findings, model.AnomalyUnprotectedBranch) {
		t.Fatal("expected unprotected_branch")
	}
}

func TestMissingRequiredCheck(t *testing.T) {
	m := model.MergeEvidence{
		Attribution: model.AttributionUnknown,
		BranchProtection: &model.BranchProtectionStatus{
			Protected:        true,
			Verified:         true,
			RequiredContexts: []string{"ci/lint"},
		},
	}
	findings := Detect(m, DefaultOptions())
	if !hasCode(findings, model.AnomalyCheckMissing) {
		t.Fatal("expected check_missing")
	}
}

func hasCode(findings []model.Anomaly, code model.AnomalyCode) bool {
	for _, f := range findings {
		if f.Code == code {
			return true
		}
	}
	return false
}
