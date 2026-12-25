// Package hookproof is the forward-looking recorder for gh gate actions.
package hookproof

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Cole-Z/gatewitness/internal/agent"
	"github.com/Cole-Z/gatewitness/internal/hashchain"
	"github.com/Cole-Z/gatewitness/internal/model"
)

// DefaultLogPath returns ~/.gatewitness/hookproof.jsonl
func DefaultLogPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "hookproof.jsonl"
	}
	return filepath.Join(home, ".gatewitness", "hookproof.jsonl")
}

// Event is the payload stored for each intercepted gh gate command.
type Event struct {
	Command     []string  `json:"command"`
	Kind        string    `json:"kind"`
	Repo        string    `json:"repo,omitempty"`
	PRNumber    int       `json:"pr_number,omitempty"`
	TTY         bool      `json:"tty"`
	ParentChain []string  `json:"parent_chain"`
	EnvHints    []string  `json:"env_hints"`
	ExitCode    int       `json:"exit_code"`
	At          time.Time `json:"at"`
	RealGH      string    `json:"real_gh"`
}

// KnownAgentEnv lists environment variables that indicate an agent session.
var KnownAgentEnv = []string{
	"CLAUDECODE",
	"CLAUDE_CODE",
	"CODEX_HOME",
	"CODEX_THREAD_ID",
	"CODEX_SESSION",
	"CURSOR_AGENT",
	"CURSOR_TRACE_ID",
	"AIDER_MODEL",
	"CONTINUE_SESSION",
}

// DetectEnvHints collects present agent-related environment markers.
func DetectEnvHints() []string {
	var hints []string
	for _, k := range KnownAgentEnv {
		if v, ok := os.LookupEnv(k); ok {
			hints = append(hints, fmt.Sprintf("%s=%s", k, truncate(v, 80)))
		}
	}
	// Prefix scan for CODEX_*
	for _, e := range os.Environ() {
		if strings.HasPrefix(e, "CODEX_") || strings.HasPrefix(e, "CLAUDE") {
			if !containsHint(hints, e) {
				hints = append(hints, truncate(e, 120))
			}
		}
	}
	return hints
}

func containsHint(hints []string, e string) bool {
	key := e
	if i := strings.IndexByte(e, '='); i >= 0 {
		key = e[:i]
	}
	for _, h := range hints {
		if strings.HasPrefix(h, key+"=") {
			return true
		}
	}
	return false
}

// ParentChain walks PPID process names up to max depth.
func ParentChain(max int) []string {
	if max <= 0 {
		max = 8
	}
	var chain []string
	pid := os.Getppid()
	for i := 0; i < max && pid > 1; i++ {
		name, ppid := procName(pid)
		if name == "" {
			break
		}
		chain = append(chain, fmt.Sprintf("%s(%d)", name, pid))
		pid = ppid
	}
	return chain
}

func procName(pid int) (string, int) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return "", 0
	}
	s := string(data)
	l := strings.IndexByte(s, '(')
	r := strings.LastIndexByte(s, ')')
	if l < 0 || r < 0 || r <= l {
		return "", 0
	}
	name := s[l+1 : r]
	fields := strings.Fields(s[r+2:])
	if len(fields) < 2 {
		return name, 0
	}
	ppid, _ := strconv.Atoi(fields[1])
	return name, ppid
}

// IsTTY reports whether stdin is a terminal.
func IsTTY() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

// FindRealGH locates the real gh binary, skipping our shim directory.
func FindRealGH(skipDir string) (string, error) {
	if override := os.Getenv("GATEWITNESS_REAL_GH"); override != "" {
		return override, nil
	}
	pathEnv := os.Getenv("PATH")
	for _, dir := range filepath.SplitList(pathEnv) {
		if skipDir != "" && sameDir(dir, skipDir) {
			continue
		}
		cand := filepath.Join(dir, "gh")
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			return cand, nil
		}
	}
	return exec.LookPath("gh")
}

func sameDir(a, b string) bool {
	aa, err1 := filepath.Abs(a)
	bb, err2 := filepath.Abs(b)
	if err1 != nil || err2 != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return aa == bb
}

// ShouldRecord returns true for gate-related gh subcommands.
func ShouldRecord(args []string) bool {
	joined := "gh " + strings.Join(args, " ")
	return agent.DetectKind(joined) != ""
}

// RecordAndRun records a gate action (if applicable) then execs real gh.
// args are gh subcommand arguments (without the leading "gh").
func RecordAndRun(logPath string, args []string) int {
	realGH, err := FindRealGH(shimBinDir())
	if err != nil {
		fmt.Fprintf(os.Stderr, "gatewitness: cannot find real gh: %v\n", err)
		return 127
	}

	exitCode := 0
	cmd := exec.Command(realGH, args...)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
		} else {
			fmt.Fprintf(os.Stderr, "gatewitness: exec gh: %v\n", err)
			exitCode = 1
		}
	}

	if ShouldRecord(args) {
		if err := RecordEvent(logPath, args, exitCode, realGH); err != nil {
			fmt.Fprintf(os.Stderr, "gatewitness: hookproof record: %v\n", err)
		}
	}
	return exitCode
}

// RecordEvent appends a HookProof event without executing gh (useful for tests).
func RecordEvent(logPath string, args []string, exitCode int, realGH string) error {
	if err := ensureDir(filepath.Dir(logPath)); err != nil {
		return err
	}
	joined := "gh " + strings.Join(args, " ")
	kind := string(agent.DetectKind(joined))
	tty := IsTTY()
	ev := Event{
		Command:     append([]string{"gh"}, args...),
		Kind:        kind,
		Repo:        agent.ExtractRepo(joined),
		PRNumber:    agent.ExtractPRNumber(joined),
		TTY:         tty,
		ParentChain: ParentChain(10),
		EnvHints:    DetectEnvHints(),
		ExitCode:    exitCode,
		At:          time.Now().UTC(),
		RealGH:      realGH,
	}
	_, err := hashchain.Append(logPath, "hookproof", ev)
	return err
}

func shimBinDir() string {
	return os.Getenv("GATEWITNESS_SHIM_DIR")
}

func ensureDir(dir string) error {
	if dir == "" || dir == "." {
		return nil
	}
	return os.MkdirAll(dir, 0o700)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// LoadActions reads HookProof JSONL into AgentAction values for audit correlation.
func LoadActions(path string) ([]model.AgentAction, error) {
	if path == "" {
		path = DefaultLogPath()
	}
	recs, err := hashchain.ReadAll(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var actions []model.AgentAction
	for _, rec := range recs {
		if rec.Kind != "hookproof" {
			continue
		}
		var ev Event
		if err := json.Unmarshal(rec.Payload, &ev); err != nil {
			continue
		}
		tty := ev.TTY
		actions = append(actions, model.AgentAction{
			Source:      "hookproof",
			SessionID:   fmt.Sprintf("hookproof-%d", rec.Seq),
			SessionPath: path,
			At:          ev.At,
			Kind:        ev.Kind,
			Repo:        ev.Repo,
			PRNumber:    ev.PRNumber,
			RawCommand:  strings.Join(ev.Command, " "),
			TTY:         &tty,
			ParentChain: ev.ParentChain,
			EnvHints:    ev.EnvHints,
		})
	}
	return actions, nil
}

// InstallShim places a small wrapper named `gh` that delegates to gatewitness.
func InstallShim(shimDir, gatewitnessPath string) error {
	if err := os.MkdirAll(shimDir, 0o755); err != nil {
		return err
	}
	wrapper := filepath.Join(shimDir, "gh")
	script := fmt.Sprintf(`#!/bin/sh
# GateWitness HookProof shim — records gh pr review/merge, then calls real gh.
export GATEWITNESS_SHIM_DIR=%q
exec %q shim-exec -- "$@"
`, shimDir, gatewitnessPath)
	if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
		return err
	}
	fmt.Printf("Installed HookProof shim at %s\n", wrapper)
	fmt.Printf("Add to PATH before system gh, e.g.:\n  export PATH=%q:$PATH\n", shimDir)
	fmt.Printf("Optional: export GATEWITNESS_REAL_GH=$(command -v gh) before adjusting PATH.\n")
	return nil
}
