package hashchain

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestAppendAndVerify(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chain.jsonl")

	r1, err := Append(path, "hookproof", map[string]string{"a": "1"})
	if err != nil {
		t.Fatal(err)
	}
	if r1.Seq != 1 || r1.PrevHash != GenesisPrev {
		t.Fatalf("bad first record: %+v", r1)
	}
	r2, err := Append(path, "hookproof", map[string]string{"a": "2"})
	if err != nil {
		t.Fatal(err)
	}
	if r2.PrevHash != r1.Hash {
		t.Fatalf("chain link broken")
	}

	recs, err := ReadAll(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 2 {
		t.Fatalf("want 2 records, got %d", len(recs))
	}
}

func TestTamperDetected(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chain.jsonl")
	if _, err := Append(path, "hookproof", map[string]int{"n": 1}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	corrupted := append([]byte{}, data...)
	for i := range corrupted {
		if corrupted[i] == '1' {
			corrupted[i] = '9'
			break
		}
	}
	bad := filepath.Join(dir, "bad.jsonl")
	if err := os.WriteFile(bad, corrupted, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadAll(bad); err == nil {
		t.Fatal("expected verification failure")
	}
}

func TestSealAndVerifyPack(t *testing.T) {
	report := map[string]any{"ok": true, "n": 1}
	pack, data, err := SealReport(report)
	if err != nil {
		t.Fatal(err)
	}
	if pack.Manifest.RecordCount != 1 {
		t.Fatalf("unexpected manifest: %+v", pack.Manifest)
	}

	sum := sha256.Sum256(pack.Report)
	direct := hex.EncodeToString(sum[:])
	if direct != pack.Manifest.ContentSHA256 {
		t.Fatalf("pre-marshal digest mismatch: %s vs %s report=%s", direct, pack.Manifest.ContentSHA256, pack.Report)
	}

	var pack2 Pack
	if err := json.Unmarshal(data, &pack2); err != nil {
		t.Fatal(err)
	}
	sum2 := sha256.Sum256(pack2.Report)
	after := hex.EncodeToString(sum2[:])
	if after != pack2.Manifest.ContentSHA256 {
		t.Fatalf("post-unmarshal digest mismatch:\n  after=%s\n  manif=%s\n  report1=%s\n  report2=%s\n  data=%s",
			after, pack2.Manifest.ContentSHA256, pack.Report, pack2.Report, data)
	}

	if err := VerifyPack(data); err != nil {
		t.Fatal(err)
	}
	data[len(data)/2] ^= 0xff
	if err := VerifyPack(data); err == nil {
		t.Fatal("expected pack verify failure after tamper")
	}
}
