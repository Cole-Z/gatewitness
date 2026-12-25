package agent

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/Cole-Z/gatewitness/internal/model"
)

// ScanOptions configures local session discovery.
type ScanOptions struct {
	ClaudeRoots []string
	CodexRoots  []string
}

// ScanSessions walks Claude Code and Codex roots for gate-related actions.
func ScanSessions(opts ScanOptions) ([]model.AgentAction, error) {
	var actions []model.AgentAction
	for _, root := range opts.ClaudeRoots {
		found, err := walkJSONL(root, ParseClaudeFile)
		if err != nil {
			return nil, err
		}
		actions = append(actions, found...)
	}
	for _, root := range opts.CodexRoots {
		found, err := walkJSONL(root, ParseCodexFile)
		if err != nil {
			return nil, err
		}
		actions = append(actions, found...)
	}
	return actions, nil
}

func walkJSONL(root string, parse func(string) ([]model.AgentAction, error)) ([]model.AgentAction, error) {
	if root == "" {
		return nil, nil
	}
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		if strings.HasSuffix(strings.ToLower(root), ".jsonl") {
			return parse(root)
		}
		return nil, nil
	}
	var actions []model.AgentAction
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			// Skip unreadable leaves; do not abort the whole scan.
			if os.IsPermission(err) {
				return nil
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(strings.ToLower(d.Name()), ".jsonl") {
			return nil
		}
		found, perr := parse(path)
		if perr != nil {
			return nil
		}
		actions = append(actions, found...)
		return nil
	})
	return actions, err
}
