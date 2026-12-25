//go:build ignore

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Cole-Z/gatewitness/internal/hookproof"
)

func main() {
	path := "examples/fixture/hookproof/hookproof.jsonl"
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		panic(err)
	}
	_ = os.Remove(path)

	events := []hookproof.Event{
		{
			Command:     []string{"gh", "pr", "review", "101", "--repo", "acme/payments-api", "--approve"},
			Kind:        "approve",
			Repo:        "acme/payments-api",
			PRNumber:    101,
			TTY:         true,
			ParentChain: []string{"zsh(2201)", "login(2100)"},
			EnvHints:    []string{},
			ExitCode:    0,
			At:          time.Date(2026, 3, 10, 15, 0, 2, 0, time.UTC),
			RealGH:      "/usr/bin/gh",
		},
		{
			Command:     []string{"gh", "pr", "merge", "101", "--repo", "acme/payments-api", "--squash"},
			Kind:        "merge",
			Repo:        "acme/payments-api",
			PRNumber:    101,
			TTY:         true,
			ParentChain: []string{"zsh(2201)", "login(2100)"},
			EnvHints:    []string{},
			ExitCode:    0,
			At:          time.Date(2026, 3, 10, 15, 12, 1, 0, time.UTC),
			RealGH:      "/usr/bin/gh",
		},
	}

	prev := "0000000000000000000000000000000000000000000000000000000000000000"
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetEscapeHTML(false)

	for i, ev := range events {
		body, err := marshalStable(ev)
		if err != nil {
			panic(err)
		}
		seq := int64(i + 1)
		at := ev.At.UTC().Truncate(time.Microsecond)
		h := hashFields(seq, at, prev, "hookproof", body)
		rec := struct {
			Seq      int64           `json:"seq"`
			At       time.Time       `json:"at"`
			PrevHash string          `json:"prev_hash"`
			Hash     string          `json:"hash"`
			Kind     string          `json:"kind"`
			Payload  json.RawMessage `json:"payload"`
		}{
			Seq:      seq,
			At:       at,
			PrevHash: prev,
			Hash:     h,
			Kind:     "hookproof",
			Payload:  body,
		}
		if err := enc.Encode(rec); err != nil {
			panic(err)
		}
		prev = h
	}
	fmt.Println("wrote", path)
}

func marshalStable(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte{'\n'}), nil
}

func hashFields(seq int64, at time.Time, prev, kind string, payload []byte) string {
	h := sha256.New()
	at = at.UTC().Truncate(time.Microsecond)
	fmt.Fprintf(h, "%d|%s|%s|%s|", seq, at.Format(time.RFC3339Nano), prev, kind)
	h.Write(payload)
	return hex.EncodeToString(h.Sum(nil))
}
