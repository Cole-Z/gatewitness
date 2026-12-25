// Package hashchain provides SHA-256 hash-chained JSONL and evidence pack integrity.
package hashchain

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// GenesisPrev is the previous-hash value for the first record in a chain.
const GenesisPrev = "0000000000000000000000000000000000000000000000000000000000000000"

// Record is one hash-chained JSONL entry.
type Record struct {
	Seq       int64           `json:"seq"`
	At        time.Time       `json:"at"`
	PrevHash  string          `json:"prev_hash"`
	Hash      string          `json:"hash"`
	Kind      string          `json:"kind"`
	Payload   json.RawMessage `json:"payload"`
}

// hashFields hashes seq|at|prev_hash|kind|payload (Hash itself is excluded).
func hashFields(seq int64, at time.Time, prev, kind string, payload []byte) string {
	h := sha256.New()
	at = at.UTC().Truncate(time.Microsecond)
	fmt.Fprintf(h, "%d|%s|%s|%s|", seq, at.Format(time.RFC3339Nano), prev, kind)
	h.Write(payload)
	return hex.EncodeToString(h.Sum(nil))
}

// Append writes a new chained record to path (creating the file if needed).
func Append(path, kind string, payload any) (*Record, error) {
	body, err := marshalStable(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal payload: %w", err)
	}

	prev := GenesisPrev
	var seq int64 = 1

	if st, err := os.Stat(path); err == nil && st.Size() > 0 {
		last, err := ReadLast(path)
		if err != nil {
			return nil, err
		}
		prev = last.Hash
		seq = last.Seq + 1
	} else if err != nil && !os.IsNotExist(err) {
		return nil, err
	}

	at := time.Now().UTC().Truncate(time.Microsecond)
	rec := &Record{
		Seq:      seq,
		At:       at,
		PrevHash: prev,
		Kind:     kind,
		Payload:  body,
		Hash:     hashFields(seq, at, prev, kind, body),
	}

	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(rec); err != nil {
		return nil, err
	}
	return rec, nil
}

// ReadAll loads and verifies every record in a JSONL chain file.
func ReadAll(path string) ([]Record, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return DecodeAndVerify(f)
}

// ReadLast returns the last record without full verification of earlier records.
func ReadLast(path string) (*Record, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[len(lines)-1]) == "" {
		return nil, fmt.Errorf("empty chain file")
	}
	var rec Record
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &rec); err != nil {
		return nil, err
	}
	return &rec, nil
}

// DecodeAndVerify parses a JSONL stream and verifies the hash chain.
func DecodeAndVerify(r io.Reader) ([]Record, error) {
	dec := json.NewDecoder(r)
	var out []Record
	prev := GenesisPrev
	var expectSeq int64 = 1

	for {
		var rec Record
		if err := dec.Decode(&rec); err == io.EOF {
			break
		} else if err != nil {
			return nil, fmt.Errorf("decode record: %w", err)
		}
		if rec.Seq != expectSeq {
			return nil, fmt.Errorf("chain break: expected seq %d, got %d", expectSeq, rec.Seq)
		}
		if rec.PrevHash != prev {
			return nil, fmt.Errorf("chain break at seq %d: prev_hash mismatch", rec.Seq)
		}
		want := hashFields(rec.Seq, rec.At.UTC().Truncate(time.Microsecond), rec.PrevHash, rec.Kind, rec.Payload)
		if !strings.EqualFold(rec.Hash, want) {
			return nil, fmt.Errorf("chain break at seq %d: hash mismatch", rec.Seq)
		}
		out = append(out, rec)
		prev = rec.Hash
		expectSeq++
	}
	return out, nil
}

// Manifest describes an evidence pack for auditor verification.
type Manifest struct {
	Algorithm     string            `json:"algorithm"`
	GeneratedAt   time.Time         `json:"generated_at"`
	RecordCount   int               `json:"record_count"`
	GenesisPrev   string            `json:"genesis_prev"`
	TipHash       string            `json:"tip_hash"`
	ContentSHA256 string            `json:"content_sha256"`
	Fields        map[string]string `json:"fields,omitempty"`
}

// BuildManifest creates a verification manifest for a chain of records and
// the canonical JSON content of the evidence pack body.
func BuildManifest(records []Record, content []byte) Manifest {
	tip := GenesisPrev
	if len(records) > 0 {
		tip = records[len(records)-1].Hash
	}
	sum := sha256.Sum256(content)
	return Manifest{
		Algorithm:     "SHA-256",
		GeneratedAt:   time.Now().UTC(),
		RecordCount:   len(records),
		GenesisPrev:   GenesisPrev,
		TipHash:       tip,
		ContentSHA256: hex.EncodeToString(sum[:]),
	}
}

// Pack is a hash-chained JSON evidence pack with an embedded manifest.
type Pack struct {
	Manifest Manifest        `json:"manifest"`
	Records  []Record        `json:"records,omitempty"`
	Report   json.RawMessage `json:"report"`
}

// marshalStable marshals v as compact JSON without HTML escaping.
func marshalStable(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	// Encode adds a trailing newline; strip for stable digests.
	return bytes.TrimSuffix(buf.Bytes(), []byte{'\n'}), nil
}

// SealReport wraps a report JSON blob into a verifiable pack.
func SealReport(report any) (*Pack, []byte, error) {
	body, err := marshalStable(report)
	if err != nil {
		return nil, nil, err
	}
	// Truncate to UTC microseconds so JSON round-trips match hashFields.
	at := time.Now().UTC().Truncate(time.Microsecond)
	rec := Record{
		Seq:      1,
		At:       at,
		PrevHash: GenesisPrev,
		Kind:     "audit_report",
		Payload:  append(json.RawMessage(nil), body...),
	}
	rec.Hash = hashFields(rec.Seq, rec.At, rec.PrevHash, rec.Kind, rec.Payload)
	records := []Record{rec}
	pack := &Pack{
		Manifest: BuildManifest(records, body),
		Records:  records,
		Report:   append(json.RawMessage(nil), body...),
	}
	// Compact JSON only: Encoder.SetIndent re-encodes RawMessage and breaks digests.
	out, err := marshalStable(pack)
	if err != nil {
		return nil, nil, err
	}
	out = append(out, '\n')
	return pack, out, nil
}

// VerifyPack checks hash-chain integrity and content digest.
func VerifyPack(data []byte) error {
	var pack Pack
	if err := json.Unmarshal(data, &pack); err != nil {
		return err
	}
	if pack.Manifest.Algorithm != "SHA-256" {
		return fmt.Errorf("unsupported algorithm %q", pack.Manifest.Algorithm)
	}
	sum := sha256.Sum256(pack.Report)
	if hex.EncodeToString(sum[:]) != pack.Manifest.ContentSHA256 {
		return fmt.Errorf("content digest mismatch")
	}
	if len(pack.Records) == 0 {
		return fmt.Errorf("missing chain records")
	}
	prev := GenesisPrev
	for i, rec := range pack.Records {
		if rec.PrevHash != prev {
			return fmt.Errorf("chain break at index %d", i)
		}
		// Normalize time the same way SealReport does.
		at := rec.At.UTC().Truncate(time.Microsecond)
		want := hashFields(rec.Seq, at, rec.PrevHash, rec.Kind, rec.Payload)
		if !strings.EqualFold(rec.Hash, want) {
			return fmt.Errorf("hash mismatch at index %d", i)
		}
		prev = rec.Hash
	}
	if pack.Manifest.TipHash != prev {
		return fmt.Errorf("tip hash mismatch")
	}
	return nil
}
