// Package anomaly flags gate-control failures on reconstructed merge evidence.
package anomaly

import (
	"fmt"
	"strings"
	"time"

	"github.com/Cole-Z/gatewitness/internal/model"
)

// Options tunes anomaly heuristics.
type Options struct {
	ProtectionWindow time.Duration
	RequiredChecks   []string
}

// DefaultOptions returns defaults used by the CLI.
func DefaultOptions() Options {
	return Options{ProtectionWindow: 24 * time.Hour}
}

// Analyze mutates merges in place with anomaly findings.
func Analyze(merges []model.MergeEvidence, opts Options) []model.MergeEvidence {
	if opts.ProtectionWindow <= 0 {
		opts.ProtectionWindow = DefaultOptions().ProtectionWindow
	}
	out := make([]model.MergeEvidence, len(merges))
	copy(out, merges)
	for i := range out {
		out[i].Anomalies = Detect(out[i], opts)
	}
	return out
}

// Detect returns anomalies for a single merge.
func Detect(m model.MergeEvidence, opts Options) []model.Anomaly {
	var findings []model.Anomaly

	if m.Attribution == model.AttributionAgentAttributed {
		findings = append(findings, model.Anomaly{
			Code:     model.AnomalyAgentViaHuman,
			Severity: model.SeverityCritical,
			Title:    "Agent-submitted approval via human account",
			Detail:   "Local agent session evidence indicates the GitHub approval/merge was performed through the developer's credentials by an agent.",
		})
	}
	if m.Attribution == model.AttributionUnknown {
		findings = append(findings, model.Anomaly{
			Code:     model.AnomalyAttributionUnknown,
			Severity: model.SeverityInfo,
			Title:    "Approval attribution unknown",
			Detail:   "No local agent log or HookProof record matched. Unknown is not proof of a human — transcripts may be missing or deleted.",
		})
	}

	// Self-approval / single-actor patterns.
	approvers := map[string]struct{}{}
	for _, a := range m.Approvals {
		approvers[strings.ToLower(a.User)] = struct{}{}
		if strings.EqualFold(a.User, m.Author) {
			findings = append(findings, model.Anomaly{
				Code:     model.AnomalySelfApproval,
				Severity: model.SeverityWarning,
				Title:    "Self-approval",
				Detail:   fmt.Sprintf("PR author %q also submitted an approval.", m.Author),
			})
		}
	}
	if len(approvers) == 1 {
		for u := range approvers {
			if strings.EqualFold(u, m.MergedBy) {
				findings = append(findings, model.Anomaly{
					Code:     model.AnomalySingleActor,
					Severity: model.SeverityWarning,
					Title:    "Single-actor approve + merge",
					Detail:   fmt.Sprintf("Same account %q approved and merged.", m.MergedBy),
				})
			}
		}
	}

	if len(m.CommitsAfterApproval) > 0 {
		findings = append(findings, model.Anomaly{
			Code:     model.AnomalyStaleApproval,
			Severity: model.SeverityCritical,
			Title:    "Stale approval",
			Detail:   fmt.Sprintf("%d commit(s) landed after the latest approval (e.g. %s).", len(m.CommitsAfterApproval), shortSHA(m.CommitsAfterApproval[0])),
		})
	}

	required := opts.RequiredChecks
	if m.BranchProtection != nil && len(m.BranchProtection.RequiredContexts) > 0 {
		required = m.BranchProtection.RequiredContexts
	}
	seen := map[string]model.Check{}
	for _, c := range m.Checks {
		seen[strings.ToLower(c.Name)] = c
		if strings.EqualFold(c.Status, "completed") {
			if isFailure(c.Conclusion) {
				findings = append(findings, model.Anomaly{
					Code:     model.AnomalyCheckFailed,
					Severity: model.SeverityCritical,
					Title:    "Required/observed check failed",
					Detail:   fmt.Sprintf("Check %q concluded %q.", c.Name, c.Conclusion),
				})
			}
			if c.CompletedAt != nil && c.CompletedAt.After(m.MergedAt) {
				findings = append(findings, model.Anomaly{
					Code:     model.AnomalyCheckAfterMerge,
					Severity: model.SeverityCritical,
					Title:    "Check finished after merge",
					Detail:   fmt.Sprintf("Check %q completed at %s, after merge at %s.", c.Name, c.CompletedAt.UTC().Format(time.RFC3339), m.MergedAt.UTC().Format(time.RFC3339)),
				})
			}
		}
	}
	for _, name := range required {
		if _, ok := seen[strings.ToLower(name)]; !ok {
			findings = append(findings, model.Anomaly{
				Code:     model.AnomalyCheckMissing,
				Severity: model.SeverityWarning,
				Title:    "Required check missing",
				Detail:   fmt.Sprintf("Required context %q was not observed on head SHA.", name),
			})
		}
	}

	if m.BranchProtection != nil {
		if m.BranchProtection.Verified && !m.BranchProtection.Protected {
			findings = append(findings, model.Anomaly{
				Code:     model.AnomalyUnprotectedBranch,
				Severity: model.SeverityCritical,
				Title:    "Merge into unprotected branch",
				Detail:   fmt.Sprintf("Branch %q was not protected at audit time.", m.BaseBranch),
			})
		}
	}

	for _, ev := range m.ProtectionEvents {
		d := ev.At.Sub(m.MergedAt)
		if d < 0 {
			d = -d
		}
		if d <= opts.ProtectionWindow {
			findings = append(findings, model.Anomaly{
				Code:     model.AnomalyProtectionChanged,
				Severity: model.SeverityWarning,
				Title:    "Branch protection changed near merge",
				Detail:   fmt.Sprintf("%s by %s at %s (%s).", ev.Action, ev.Actor, ev.At.UTC().Format(time.RFC3339), ev.Description),
			})
		}
	}

	return findings
}

func isFailure(conclusion string) bool {
	switch strings.ToLower(conclusion) {
	case "failure", "failed", "timed_out", "cancelled", "canceled", "action_required", "error":
		return true
	default:
		return false
	}
}

func shortSHA(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}
