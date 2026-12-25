// Package correlate matches GitHub merge evidence to local agent / HookProof actions.
package correlate

import (
	"strings"
	"time"

	"github.com/Cole-Z/gatewitness/internal/model"
)

// Options controls matching windows and repo normalization.
type Options struct {
	// Window is how far before/after a GitHub approval or merge to look for agent actions.
	Window time.Duration
}

// DefaultOptions returns sensible correlation defaults.
func DefaultOptions() Options {
	return Options{Window: 2 * time.Hour}
}

// Apply attributes each merge using HookProof first, then agent session logs.
// Epistemic rule: no match => AttributionUnknown (never silently "human").
func Apply(merges []model.MergeEvidence, actions []model.AgentAction, opts Options) []model.MergeEvidence {
	if opts.Window <= 0 {
		opts.Window = DefaultOptions().Window
	}
	out := make([]model.MergeEvidence, len(merges))
	copy(out, merges)

	for i := range out {
		m := &out[i]
		matched := matchActions(*m, actions, opts.Window)

		hookproofHits := filterSource(matched, "hookproof")
		agentHits := filterNotSource(matched, "hookproof")

		switch {
		case len(hookproofHits) > 0 && allHumanHint(hookproofHits):
			m.Attribution = model.AttributionHumanVerified
			m.AttributionNote = "HookProof recorded an interactive (non-agent) gate action"
			m.MatchedActions = hookproofHits
		case hasAgentHint(hookproofHits) || len(agentHits) > 0:
			m.Attribution = model.AttributionAgentAttributed
			if hasAgentHint(hookproofHits) {
				m.AttributionNote = "HookProof recorded agent environment markers around the gate action"
				m.MatchedActions = append(hookproofHits, agentHits...)
			} else {
				m.AttributionNote = "matched local agent session log (Claude Code / Codex)"
				m.MatchedActions = agentHits
			}
		default:
			m.Attribution = model.AttributionUnknown
			m.AttributionNote = "no local agent log or HookProof record matched — unknown is not human"
			m.MatchedActions = nil
		}
	}
	return out
}

func matchActions(m model.MergeEvidence, actions []model.AgentAction, window time.Duration) []model.AgentAction {
	var hits []model.AgentAction
	repo := normalizeRepo(m.Repo)

	anchors := []time.Time{m.MergedAt}
	for _, a := range m.Approvals {
		anchors = append(anchors, a.SubmittedAt)
	}

	for _, act := range actions {
		if act.PRNumber != 0 && act.PRNumber != m.PRNumber {
			continue
		}
		if act.Repo != "" && normalizeRepo(act.Repo) != repo {
			continue
		}
		// Require either PR number or repo+kind near an anchor.
		if act.PRNumber == 0 && act.Repo == "" {
			// Still allow if the raw command mentions this PR and repo.
			raw := strings.ToLower(act.RawCommand)
			if !strings.Contains(raw, "#"+itoa(m.PRNumber)) &&
				!strings.Contains(raw, "/pulls/"+itoa(m.PRNumber)) &&
				!strings.Contains(raw, " "+itoa(m.PRNumber)) {
				continue
			}
		}
		if act.At.IsZero() {
			// Without a timestamp we only accept exact PR+repo matches.
			if act.PRNumber == m.PRNumber && (act.Repo == "" || normalizeRepo(act.Repo) == repo) {
				hits = append(hits, act)
			}
			continue
		}
		if nearAny(act.At, anchors, window) {
			hits = append(hits, act)
		}
	}
	return hits
}

func nearAny(t time.Time, anchors []time.Time, window time.Duration) bool {
	for _, a := range anchors {
		if a.IsZero() {
			continue
		}
		d := t.Sub(a)
		if d < 0 {
			d = -d
		}
		if d <= window {
			return true
		}
	}
	return false
}

func filterSource(actions []model.AgentAction, source string) []model.AgentAction {
	var out []model.AgentAction
	for _, a := range actions {
		if a.Source == source {
			out = append(out, a)
		}
	}
	return out
}

func filterNotSource(actions []model.AgentAction, source string) []model.AgentAction {
	var out []model.AgentAction
	for _, a := range actions {
		if a.Source != source {
			out = append(out, a)
		}
	}
	return out
}

func hasAgentHint(actions []model.AgentAction) bool {
	for _, a := range actions {
		for _, h := range a.EnvHints {
			u := strings.ToUpper(h)
			if strings.Contains(u, "CLAUDE") || strings.Contains(u, "CODEX") ||
				strings.Contains(u, "CURSOR") || strings.Contains(u, "AGENT") {
				return true
			}
		}
		if a.TTY != nil && !*a.TTY {
			// Non-TTY alone is weak; combine with parent chain hints.
			for _, p := range a.ParentChain {
				lp := strings.ToLower(p)
				if strings.Contains(lp, "claude") || strings.Contains(lp, "codex") ||
					strings.Contains(lp, "node") || strings.Contains(lp, "cursor") {
					return true
				}
			}
		}
		for _, p := range a.ParentChain {
			lp := strings.ToLower(p)
			if strings.Contains(lp, "claude") || strings.Contains(lp, "codex") {
				return true
			}
		}
	}
	return false
}

func allHumanHint(actions []model.AgentAction) bool {
	if len(actions) == 0 {
		return false
	}
	if hasAgentHint(actions) {
		return false
	}
	for _, a := range actions {
		if a.TTY != nil && *a.TTY {
			return true
		}
		// Explicit human marker in env hints.
		for _, h := range a.EnvHints {
			if strings.EqualFold(h, "GATEWITNESS_HUMAN=1") || strings.EqualFold(h, "human") {
				return true
			}
		}
	}
	// HookProof without agent markers: treat as human-verified only when TTY was true
	// or no agent env was present AND TTY is unknown but parent chain looks like a shell.
	for _, a := range actions {
		if len(a.EnvHints) == 0 {
			for _, p := range a.ParentChain {
				lp := strings.ToLower(p)
				if strings.Contains(lp, "zsh") || strings.Contains(lp, "bash") || strings.Contains(lp, "fish") {
					return true
				}
			}
		}
	}
	return false
}

func normalizeRepo(repo string) string {
	repo = strings.TrimSpace(repo)
	repo = strings.TrimPrefix(repo, "https://github.com/")
	repo = strings.TrimPrefix(repo, "http://github.com/")
	repo = strings.TrimSuffix(repo, ".git")
	return strings.ToLower(repo)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [16]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
