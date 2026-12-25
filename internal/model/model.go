// Package model defines GateWitness evidence types and attribution states.
package model

import "time"

// Attribution is the epistemic honesty status for who approved a merge.
// Agent transcripts can be missing or deleted, so "unknown" must never be
// silently treated as "human".
type Attribution string

const (
	// AttributionHumanVerified means approval is backed by HookProof
	// (forward-looking recorder) or other explicit non-agent evidence.
	AttributionHumanVerified Attribution = "human-verified"
	// AttributionAgentAttributed means a local agent session log matched
	// the approval/merge action.
	AttributionAgentAttributed Attribution = "agent-attributed"
	// AttributionUnknown means no local agent log matched. Absence of
	// evidence is not evidence of a human.
	AttributionUnknown Attribution = "unknown"
)

// Severity ranks anomaly impact for reports.
type Severity string

const (
	SeverityInfo     Severity = "info"
	SeverityWarning  Severity = "warning"
	SeverityCritical Severity = "critical"
)

// AnomalyCode identifies a gate-control failure mode.
type AnomalyCode string

const (
	AnomalyAgentViaHuman       AnomalyCode = "agent_via_human_account"
	AnomalySelfApproval        AnomalyCode = "self_approval"
	AnomalySingleActor         AnomalyCode = "single_actor_approve_merge"
	AnomalyStaleApproval       AnomalyCode = "stale_approval"
	AnomalyCheckFailed         AnomalyCode = "check_failed"
	AnomalyCheckMissing        AnomalyCode = "check_missing"
	AnomalyCheckAfterMerge     AnomalyCode = "check_after_merge"
	AnomalyUnprotectedBranch   AnomalyCode = "unprotected_branch"
	AnomalyProtectionChanged   AnomalyCode = "protection_changed_near_merge"
	AnomalyAttributionUnknown  AnomalyCode = "attribution_unknown"
)

// Anomaly is a single gate-control finding for a merge.
type Anomaly struct {
	Code        AnomalyCode `json:"code"`
	Severity    Severity    `json:"severity"`
	Title       string      `json:"title"`
	Detail      string      `json:"detail"`
	EvidenceRef string      `json:"evidence_ref,omitempty"`
}

// Approval is a PR review approval captured from GitHub.
type Approval struct {
	ID          int64     `json:"id"`
	User        string    `json:"user"`
	State       string    `json:"state"`
	SubmittedAt time.Time `json:"submitted_at"`
	CommitID    string    `json:"commit_id,omitempty"`
	Body        string    `json:"body,omitempty"`
}

// Check is a CI check run or commit status.
type Check struct {
	Name       string     `json:"name"`
	Status     string     `json:"status"` // queued, in_progress, completed
	Conclusion string     `json:"conclusion,omitempty"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	SHA        string     `json:"sha,omitempty"`
	Source     string     `json:"source"` // check_run | status
}

// BranchProtectionStatus summarizes protection / ruleset visibility.
type BranchProtectionStatus struct {
	Protected           bool     `json:"protected"`
	RequiredReviews     int      `json:"required_reviews,omitempty"`
	RequireStatusChecks bool     `json:"require_status_checks,omitempty"`
	RequiredContexts    []string `json:"required_contexts,omitempty"`
	Source              string   `json:"source"` // branch_protection | ruleset | unavailable
	Verified            bool     `json:"verified"`
	Note                string   `json:"note,omitempty"`
}

// ProtectionEvent is a near-merge protection/ruleset/audit change.
type ProtectionEvent struct {
	At          time.Time `json:"at"`
	Actor       string    `json:"actor,omitempty"`
	Action      string    `json:"action"`
	Description string    `json:"description"`
	Source      string    `json:"source"`
}

// AgentAction is a GitHub approval/merge action extracted from a local session.
type AgentAction struct {
	Source      string    `json:"source"` // claude | codex | hookproof
	SessionID   string    `json:"session_id"`
	SessionPath string    `json:"session_path"`
	At          time.Time `json:"at"`
	Kind        string    `json:"kind"` // approve | merge | review_api | merge_api
	Repo        string    `json:"repo,omitempty"`
	PRNumber    int       `json:"pr_number,omitempty"`
	RawCommand  string    `json:"raw_command,omitempty"`
	TTY         *bool     `json:"tty,omitempty"`
	ParentChain []string  `json:"parent_chain,omitempty"`
	EnvHints    []string  `json:"env_hints,omitempty"`
}

// VerificationGap records an endpoint or signal that could not be verified.
type VerificationGap struct {
	Signal  string `json:"signal"`
	Reason  string `json:"reason"`
	Impact  string `json:"impact"`
}

// MergeEvidence is the reconstructed evidence pack for one merged PR.
type MergeEvidence struct {
	Repo            string                  `json:"repo"`
	PRNumber        int                     `json:"pr_number"`
	Title           string                  `json:"title"`
	URL             string                  `json:"url,omitempty"`
	Author          string                  `json:"author"`
	MergedAt        time.Time               `json:"merged_at"`
	MergedBy        string                  `json:"merged_by"`
	MergeCommitSHA  string                  `json:"merge_commit_sha"`
	HeadSHA         string                  `json:"head_sha"`
	BaseBranch      string                  `json:"base_branch"`
	CommitsAfterApproval []string           `json:"commits_after_approval,omitempty"`
	Approvals       []Approval              `json:"approvals"`
	Checks          []Check                 `json:"checks"`
	BranchProtection *BranchProtectionStatus `json:"branch_protection,omitempty"`
	ProtectionEvents []ProtectionEvent      `json:"protection_events,omitempty"`
	Attribution     Attribution             `json:"attribution"`
	AttributionNote string                  `json:"attribution_note"`
	MatchedActions  []AgentAction           `json:"matched_actions,omitempty"`
	Anomalies       []Anomaly               `json:"anomalies"`
	Gaps            []VerificationGap       `json:"verification_gaps,omitempty"`
}

// AuditReport is the full local evidence pack for a scan window.
type AuditReport struct {
	GeneratedAt     time.Time         `json:"generated_at"`
	Repo            string            `json:"repo"`
	TargetBranch    string            `json:"target_branch"`
	WindowStart     *time.Time        `json:"window_start,omitempty"`
	WindowEnd       *time.Time        `json:"window_end,omitempty"`
	SourceMode      string            `json:"source_mode"` // live | fixture
	ToolVersion     string            `json:"tool_version"`
	EpistemicNotice string            `json:"epistemic_notice"`
	Merges          []MergeEvidence   `json:"merges"`
	Gaps            []VerificationGap `json:"global_gaps,omitempty"`
	Summary         ReportSummary     `json:"summary"`
}

// ReportSummary is a scannable rollup for terminal and HTML reports.
type ReportSummary struct {
	TotalMerges        int `json:"total_merges"`
	HumanVerified      int `json:"human_verified"`
	AgentAttributed    int `json:"agent_attributed"`
	UnknownAttribution int `json:"unknown_attribution"`
	AnomalyCount       int `json:"anomaly_count"`
	CriticalAnomalies  int `json:"critical_anomalies"`
}

// EpistemicNotice is printed and embedded in every report format.
const EpistemicNotice = `Attribution states are epistemic, not absolute. Agent session logs can be missing or deleted. ` +
	`"unknown" means no local log matched — it does NOT mean the approval was human. ` +
	`Only "human-verified" (HookProof / explicit non-agent evidence) or "agent-attributed" (matched session) are positive claims.`
