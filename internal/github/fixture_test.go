package github

import (
	"path/filepath"
	"runtime"
	"testing"
)

func TestLoadDemoFixture(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("no caller")
	}
	root := filepath.Join(filepath.Dir(file), "..", "..")
	path := filepath.Join(root, "examples", "fixture", "github", "demo.json")
	bundle, err := LoadFixture(path)
	if err != nil {
		t.Fatal(err)
	}
	merges, gaps := bundle.ToMerges()
	if len(merges) != 4 {
		t.Fatalf("want 4 merges, got %d", len(merges))
	}
	if len(gaps) == 0 {
		t.Fatal("expected verification gaps from fixture")
	}
	var stale bool
	for _, m := range merges {
		if m.PRNumber == 104 && len(m.CommitsAfterApproval) > 0 {
			stale = true
		}
	}
	if !stale {
		t.Fatal("PR 104 should expose commits after approval")
	}
}

func TestParseRepo(t *testing.T) {
	ref, err := ParseRepo("acme/payments-api")
	if err != nil || ref.Owner != "acme" || ref.Name != "payments-api" {
		t.Fatalf("%+v %v", ref, err)
	}
	if _, err := ParseRepo("noshift"); err == nil {
		t.Fatal("expected error")
	}
}
