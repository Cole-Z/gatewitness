package hookproof

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Cole-Z/gatewitness/internal/hashchain"
)

func TestShouldRecord(t *testing.T) {
	if !ShouldRecord([]string{"pr", "review", "1", "--approve"}) {
		t.Fatal("expected record for approve")
	}
	if !ShouldRecord([]string{"pr", "merge", "1"}) {
		t.Fatal("expected record for merge")
	}
	if ShouldRecord([]string{"pr", "view", "1"}) {
		t.Fatal("should not record view")
	}
}

func TestRecordEventChain(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "hookproof.jsonl")
	if err := RecordEvent(logPath, []string{"pr", "review", "7", "--repo", "acme/x", "--approve"}, 0, "/usr/bin/gh"); err != nil {
		t.Fatal(err)
	}
	if err := RecordEvent(logPath, []string{"pr", "merge", "7", "--repo", "acme/x"}, 0, "/usr/bin/gh"); err != nil {
		t.Fatal(err)
	}
	if _, err := hashchain.ReadAll(logPath); err != nil {
		t.Fatal(err)
	}
	actions, err := LoadActions(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 2 {
		t.Fatalf("want 2 actions, got %d", len(actions))
	}
	if actions[0].Source != "hookproof" || actions[0].PRNumber != 7 {
		t.Fatalf("unexpected: %+v", actions[0])
	}
}

func TestInstallShim(t *testing.T) {
	dir := t.TempDir()
	shimDir := filepath.Join(dir, "bin")
	gw := filepath.Join(dir, "gatewitness")
	if err := os.WriteFile(gw, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := InstallShim(shimDir, gw); err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(shimDir, "gh")
	st, err := os.Stat(wrapper)
	if err != nil {
		t.Fatal(err)
	}
	if st.Mode()&0o111 == 0 {
		t.Fatal("shim not executable")
	}
}

func TestLoadActionsMissing(t *testing.T) {
	actions, err := LoadActions(filepath.Join(t.TempDir(), "nope.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(actions) != 0 {
		t.Fatalf("want empty, got %d", len(actions))
	}
}

func TestDetectEnvHints(t *testing.T) {
	t.Setenv("CLAUDECODE", "1")
	hints := DetectEnvHints()
	found := false
	for _, h := range hints {
		if len(h) >= 10 && h[:10] == "CLAUDECODE" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected CLAUDECODE hint, got %v", hints)
	}
}
