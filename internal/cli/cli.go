// Package cli implements the gatewitness command surface.
package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Cole-Z/gatewitness/internal/audit"
	"github.com/Cole-Z/gatewitness/internal/hashchain"
	"github.com/Cole-Z/gatewitness/internal/hookproof"
	"github.com/Cole-Z/gatewitness/internal/model"
	"github.com/Cole-Z/gatewitness/internal/report"
)

// Version is injected from main.
var Version = "0.1.0"

// Execute is the program entry after main sets Version.
func Execute(args []string) int {
	if len(args) == 0 {
		printRootHelp(os.Stdout)
		return 0
	}
	switch args[0] {
	case "audit":
		return cmdAudit(args[1:])
	case "demo":
		return cmdDemo(args[1:])
	case "record":
		return cmdRecord(args[1:])
	case "shim":
		return cmdShim(args[1:])
	case "shim-exec":
		return cmdShimExec(args[1:])
	case "verify":
		return cmdVerify(args[1:])
	case "version", "--version", "-V":
		fmt.Printf("gatewitness %s\n", Version)
		return 0
	case "help", "-h", "--help":
		printRootHelp(os.Stdout)
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", args[0])
		printRootHelp(os.Stderr)
		return 2
	}
}

func printRootHelp(w io.Writer) {
	fmt.Fprintln(w, `gatewitness — reconstruct GitHub merge-gate evidence (local, read-only)

Usage:
  gatewitness <command> [flags]

Commands:
  audit       Audit merged PRs and reconstruct approval attribution
  demo        Run the bundled offline fixture demo (no GitHub token)
  record      Record a command via HookProof then run it (gatewitness record -- gh ...)
  shim        Install/manage the optional gh HookProof shim
  verify      Verify a hash-chained JSON evidence pack
  version     Print version

Epistemic rule:
  Attribution is human-verified | agent-attributed | unknown.
  "unknown" means no local log matched — it is NOT proof of a human.

Run "gatewitness <command> --help" for details.`)
}

func cmdAudit(args []string) int {
	fs := flag.NewFlagSet("audit", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	repo := fs.String("repo", envOr("GATEWITNESS_REPO", ""), "GitHub repo owner/name")
	branch := fs.String("branch", envOr("GATEWITNESS_BRANCH", "main"), "target branch")
	fixture := fs.String("fixture", "", "offline fixture JSON path")
	input := fs.String("input", "", "alias for --fixture")
	format := fs.String("format", "table", "output format: table|markdown|csv|json")
	htmlPath := fs.String("html", "", "write self-contained HTML report to path")
	outPath := fs.String("out", "", "write primary format output to file instead of stdout")
	since := fs.String("since", "", "only merges at/after RFC3339 timestamp")
	limit := fs.Int("limit", 30, "max merged PRs to fetch (live mode)")
	claude := fs.String("claude-root", envOr("GATEWITNESS_CLAUDE_ROOT", ""), "Claude Code session root (repeatable via comma-separated)")
	codex := fs.String("codex-root", envOr("GATEWITNESS_CODEX_ROOT", ""), "Codex session root (comma-separated)")
	hookLog := fs.String("hookproof", envOr("GATEWITNESS_HOOKPROOF", ""), "HookProof JSONL path")
	skipSessions := fs.Bool("skip-sessions", false, "do not scan local agent session logs")
	window := fs.Duration("window", 2*time.Hour, "correlation time window")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	audit.Version = Version
	opts := audit.Options{
		Repo:         *repo,
		Branch:       *branch,
		FixturePath:  *fixture,
		InputPath:    *input,
		Limit:        *limit,
		HookProofLog: *hookLog,
		SkipSessions: *skipSessions,
		CorrWindow:   *window,
	}
	if *since != "" {
		t, err := time.Parse(time.RFC3339, *since)
		if err != nil {
			fmt.Fprintf(os.Stderr, "invalid --since: %v\n", err)
			return 2
		}
		opts.Since = &t
	}
	if *claude != "" {
		opts.ClaudeRoots = splitCSV(*claude)
	}
	if *codex != "" {
		opts.CodexRoots = splitCSV(*codex)
	}

	rep, err := audit.Run(opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "audit failed: %v\n", err)
		return 1
	}
	report.Summarize(rep)
	return emit(rep, *format, *htmlPath, *outPath)
}

func cmdDemo(args []string) int {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	format := fs.String("format", "table", "output format: table|markdown|csv|json")
	htmlPath := fs.String("html", "", "write self-contained HTML report to path")
	outPath := fs.String("out", "", "write primary format output to file")
	fixture := fs.String("fixture", "", "override fixture path (default: bundled examples)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	fixturePath := *fixture
	if fixturePath == "" {
		fixturePath = findDemoFixture()
	}
	if fixturePath == "" {
		fmt.Fprintln(os.Stderr, "could not locate examples/fixture/github/demo.json — pass --fixture")
		return 1
	}

	sessionsClaude := filepath.Join(filepath.Dir(filepath.Dir(fixturePath)), "sessions", "claude")
	sessionsCodex := filepath.Join(filepath.Dir(filepath.Dir(fixturePath)), "sessions", "codex")
	hookLog := filepath.Join(filepath.Dir(filepath.Dir(fixturePath)), "hookproof", "hookproof.jsonl")

	audit.Version = Version
	rep, err := audit.Run(audit.Options{
		FixturePath:  fixturePath,
		ClaudeRoots:  []string{sessionsClaude},
		CodexRoots:   []string{sessionsCodex},
		HookProofLog: hookLog,
		CorrWindow:   2 * time.Hour,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "demo failed: %v\n", err)
		return 1
	}
	report.Summarize(rep)
	fmt.Fprintf(os.Stderr, "Demo fixture: %s\n\n", fixturePath)
	return emit(rep, *format, *htmlPath, *outPath)
}

func cmdRecord(args []string) int {
	fs := flag.NewFlagSet("record", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	logPath := fs.String("log", envOr("GATEWITNESS_HOOKPROOF", hookproof.DefaultLogPath()), "HookProof JSONL path")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage: gatewitness record [--log path] -- <command> [args...]")
		fmt.Fprintln(os.Stderr, "Example: gatewitness record -- gh pr review 42 --approve")
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fs.Usage()
		return 2
	}
	// Allow "record -- gh ..."
	if rest[0] == "--" {
		rest = rest[1:]
	}
	if len(rest) == 0 {
		fs.Usage()
		return 2
	}
	if rest[0] == "gh" {
		return hookproof.RecordAndRun(*logPath, rest[1:])
	}
	// Generic passthrough for non-gh commands (still records if gate-like).
	return hookproof.RecordAndRun(*logPath, rest)
}

func cmdShim(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: gatewitness shim install [--dir path]")
		return 2
	}
	switch args[0] {
	case "install":
		fs := flag.NewFlagSet("shim install", flag.ContinueOnError)
		dir := fs.String("dir", defaultShimDir(), "directory for the gh shim (prepend to PATH)")
		if err := fs.Parse(args[1:]); err != nil {
			return 2
		}
		self, err := os.Executable()
		if err != nil {
			fmt.Fprintf(os.Stderr, "cannot resolve gatewitness binary: %v\n", err)
			return 1
		}
		self, _ = filepath.EvalSymlinks(self)
		if err := hookproof.InstallShim(*dir, self); err != nil {
			fmt.Fprintf(os.Stderr, "shim install failed: %v\n", err)
			return 1
		}
		return 0
	default:
		fmt.Fprintf(os.Stderr, "unknown shim subcommand %q\n", args[0])
		return 2
	}
}

func cmdShimExec(args []string) int {
	fs := flag.NewFlagSet("shim-exec", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	logPath := fs.String("log", envOr("GATEWITNESS_HOOKPROOF", hookproof.DefaultLogPath()), "HookProof JSONL path")
	_ = fs.Parse(args)
	rest := fs.Args()
	if len(rest) > 0 && rest[0] == "--" {
		rest = rest[1:]
	}
	return hookproof.RecordAndRun(*logPath, rest)
}

func cmdVerify(args []string) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "Usage: gatewitness verify <evidence.json>")
		return 2
	}
	path := fs.Arg(0)
	if err := report.VerifyJSONFile(path); err != nil {
		fmt.Fprintf(os.Stderr, "VERIFY FAIL: %v\n", err)
		return 1
	}
	// Also verify HookProof JSONL if the file looks like a chain of records only.
	if strings.HasSuffix(path, ".jsonl") {
		if _, err := hashchain.ReadAll(path); err != nil {
			fmt.Fprintf(os.Stderr, "VERIFY FAIL: %v\n", err)
			return 1
		}
	}
	fmt.Println("VERIFY OK")
	return 0
}

func emit(rep *model.AuditReport, format, htmlPath, outPath string) int {
	var w io.Writer = os.Stdout
	var closer io.Closer
	if outPath != "" {
		f, err := os.Create(outPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "write output: %v\n", err)
			return 1
		}
		w = f
		closer = f
	}
	if err := report.Write(w, rep, format); err != nil {
		fmt.Fprintf(os.Stderr, "render: %v\n", err)
		if closer != nil {
			_ = closer.Close()
		}
		return 1
	}
	if closer != nil {
		_ = closer.Close()
	}
	if htmlPath != "" {
		if err := report.WriteHTMLFile(htmlPath, rep); err != nil {
			fmt.Fprintf(os.Stderr, "html: %v\n", err)
			return 1
		}
		fmt.Fprintf(os.Stderr, "Wrote HTML report: %s\n", htmlPath)
	}
	return 0
}

func findDemoFixture() string {
	candidates := []string{
		"examples/fixture/github/demo.json",
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "examples", "fixture", "github", "demo.json"),
			filepath.Join(dir, "..", "examples", "fixture", "github", "demo.json"),
			filepath.Join(dir, "..", "..", "examples", "fixture", "github", "demo.json"),
		)
	}
	if wd, err := os.Getwd(); err == nil {
		candidates = append(candidates, filepath.Join(wd, "examples", "fixture", "github", "demo.json"))
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			abs, _ := filepath.Abs(c)
			return abs
		}
	}
	return ""
}

func defaultShimDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", "bin")
	}
	return filepath.Join(home, ".gatewitness", "bin")
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	var out []string
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
