// Package audit orchestrates evidence ingestion, correlation, and anomaly analysis.
package audit

import (
	"fmt"
	"time"

	"github.com/Cole-Z/gatewitness/internal/agent"
	"github.com/Cole-Z/gatewitness/internal/anomaly"
	"github.com/Cole-Z/gatewitness/internal/correlate"
	"github.com/Cole-Z/gatewitness/internal/github"
	"github.com/Cole-Z/gatewitness/internal/hookproof"
	"github.com/Cole-Z/gatewitness/internal/model"
)

// Version is set from main.
var Version = "0.1.0"

// Options configures an audit run.
type Options struct {
	Repo         string
	Branch       string
	FixturePath  string
	InputPath    string // alias of fixture
	Since        *time.Time
	Limit        int
	ClaudeRoots  []string
	CodexRoots   []string
	HookProofLog string
	SkipSessions bool
	CorrWindow   time.Duration
}

// Run executes a full local audit and returns the evidence report.
func Run(opts Options) (*model.AuditReport, error) {
	fixture := opts.FixturePath
	if fixture == "" {
		fixture = opts.InputPath
	}

	var (
		merges []model.MergeEvidence
		gaps   []model.VerificationGap
		repo   = opts.Repo
		branch = opts.Branch
		mode   string
	)
	if branch == "" {
		branch = "main"
	}

	if fixture != "" {
		bundle, err := github.LoadFixture(fixture)
		if err != nil {
			return nil, err
		}
		merges, gaps = bundle.ToMerges()
		if repo == "" {
			repo = bundle.Repo
		}
		if opts.Branch == "" && bundle.TargetBranch != "" {
			branch = bundle.TargetBranch
		}
		mode = "fixture"
	} else {
		if repo == "" {
			return nil, fmt.Errorf("repo is required unless --fixture/--input is set (owner/name)")
		}
		ref, err := github.ParseRepo(repo)
		if err != nil {
			return nil, err
		}
		client := github.NewClient()
		merges, gaps, err = client.FetchMergedPRs(ref.Owner, ref.Name, branch, opts.Since, opts.Limit)
		if err != nil {
			return nil, err
		}
		mode = "live"
	}

	var actions []model.AgentAction
	if !opts.SkipSessions {
		claude := opts.ClaudeRoots
		codex := opts.CodexRoots
		if len(claude) == 0 {
			claude = agent.DefaultClaudeRoots()
		}
		if len(codex) == 0 {
			codex = agent.DefaultCodexRoots()
		}
		found, err := agent.ScanSessions(agent.ScanOptions{ClaudeRoots: claude, CodexRoots: codex})
		if err != nil {
			return nil, fmt.Errorf("scan sessions: %w", err)
		}
		actions = append(actions, found...)
	}

	hpPath := opts.HookProofLog
	if hpPath == "" {
		hpPath = hookproof.DefaultLogPath()
	}
	hpActions, err := hookproof.LoadActions(hpPath)
	if err != nil {
		gaps = append(gaps, model.VerificationGap{
			Signal: "hookproof",
			Reason: err.Error(),
			Impact: "forward-looking recorder evidence unavailable",
		})
	} else {
		actions = append(actions, hpActions...)
	}

	corrOpts := correlate.DefaultOptions()
	if opts.CorrWindow > 0 {
		corrOpts.Window = opts.CorrWindow
	}
	merges = correlate.Apply(merges, actions, corrOpts)
	merges = anomaly.Analyze(merges, anomaly.DefaultOptions())

	rep := &model.AuditReport{
		GeneratedAt:     time.Now().UTC(),
		Repo:            repo,
		TargetBranch:    branch,
		WindowStart:     opts.Since,
		SourceMode:      mode,
		ToolVersion:     Version,
		EpistemicNotice: model.EpistemicNotice,
		Merges:          merges,
		Gaps:            gaps,
	}
	return rep, nil
}
