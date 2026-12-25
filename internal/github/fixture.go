package github

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/Cole-Z/gatewitness/internal/model"
)

// LoadFixture reads an offline evidence bundle from path.
func LoadFixture(path string) (*FixtureBundle, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var bundle FixtureBundle
	if err := json.Unmarshal(data, &bundle); err != nil {
		return nil, fmt.Errorf("parse fixture: %w", err)
	}
	if bundle.Repo == "" {
		return nil, fmt.Errorf("fixture missing repo")
	}
	if bundle.TargetBranch == "" {
		bundle.TargetBranch = "main"
	}
	return &bundle, nil
}

// ToMerges converts a fixture bundle into raw merge evidence (pre-correlation).
func (b *FixtureBundle) ToMerges() ([]model.MergeEvidence, []model.VerificationGap) {
	var gaps []model.VerificationGap
	for _, g := range b.Gaps {
		gaps = append(gaps, model.VerificationGap{
			Signal: g.Signal,
			Reason: g.Reason,
			Impact: g.Impact,
		})
	}

	var merges []model.MergeEvidence
	for _, pr := range b.PullRequests {
		if pr.BaseBranch != "" && b.TargetBranch != "" && pr.BaseBranch != b.TargetBranch {
			continue
		}
		m := model.MergeEvidence{
			Repo:           b.Repo,
			PRNumber:       pr.Number,
			Title:          pr.Title,
			URL:            pr.URL,
			Author:         pr.Author,
			MergedAt:       pr.MergedAt,
			MergedBy:       pr.MergedBy,
			MergeCommitSHA: pr.MergeCommitSHA,
			HeadSHA:        pr.HeadSHA,
			BaseBranch:     pr.BaseBranch,
			Attribution:    model.AttributionUnknown,
			AttributionNote: "no local agent log matched yet",
		}
		for _, r := range pr.Reviews {
			if r.State != "APPROVED" && r.State != "approved" {
				continue
			}
			m.Approvals = append(m.Approvals, model.Approval{
				ID:          r.ID,
				User:        r.User,
				State:       "APPROVED",
				SubmittedAt: r.SubmittedAt,
				CommitID:    r.CommitID,
				Body:        r.Body,
			})
		}
		sha := pr.HeadSHA
		if sha == "" {
			sha = pr.MergeCommitSHA
		}
		if checks, ok := b.Checks[sha]; ok {
			for _, c := range checks {
				m.Checks = append(m.Checks, model.Check{
					Name:        c.Name,
					Status:      c.Status,
					Conclusion:  c.Conclusion,
					StartedAt:   c.StartedAt,
					CompletedAt: c.CompletedAt,
					SHA:         c.SHA,
					Source:      c.Source,
				})
			}
		}
		if b.BranchProtection != nil {
			bp := b.BranchProtection
			m.BranchProtection = &model.BranchProtectionStatus{
				Protected:           bp.Protected,
				RequiredReviews:     bp.RequiredReviews,
				RequireStatusChecks: bp.RequireStatusChecks,
				RequiredContexts:    append([]string(nil), bp.RequiredContexts...),
				Source:              bp.Source,
				Verified:            bp.Verified,
				Note:                bp.Note,
			}
		}
		for _, ev := range b.ProtectionEvents {
			m.ProtectionEvents = append(m.ProtectionEvents, model.ProtectionEvent{
				At:          ev.At,
				Actor:       ev.Actor,
				Action:      ev.Action,
				Description: ev.Description,
				Source:      ev.Source,
			})
		}
		// Detect commits pushed after the latest approval.
		if len(m.Approvals) > 0 {
			latest := m.Approvals[0].SubmittedAt
			for _, a := range m.Approvals[1:] {
				if a.SubmittedAt.After(latest) {
					latest = a.SubmittedAt
				}
			}
			for _, c := range pr.Commits {
				if c.Committed.After(latest) {
					m.CommitsAfterApproval = append(m.CommitsAfterApproval, c.SHA)
				}
			}
		}
		merges = append(merges, m)
	}
	return merges, gaps
}
