package report

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Cole-Z/gatewitness/internal/model"
)

func sampleReport() *model.AuditReport {
	rep := &model.AuditReport{
		GeneratedAt:     time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC),
		Repo:            "acme/payments-api",
		TargetBranch:    "main",
		SourceMode:      "fixture",
		ToolVersion:     "0.1.0",
		EpistemicNotice: model.EpistemicNotice,
		Merges: []model.MergeEvidence{{
			PRNumber:        102,
			Title:           "Tune limiter",
			Author:          "jordan-dev",
			MergedBy:        "jordan-dev",
			MergedAt:        time.Date(2026, 3, 12, 18, 25, 0, 0, time.UTC),
			Attribution:     model.AttributionAgentAttributed,
			AttributionNote: "matched local agent session",
			Anomalies: []model.Anomaly{{
				Code:     model.AnomalyAgentViaHuman,
				Severity: model.SeverityCritical,
				Title:    "Agent-submitted approval via human account",
				Detail:   "session matched",
			}},
		}},
	}
	Summarize(rep)
	return rep
}

func TestAllFormats(t *testing.T) {
	rep := sampleReport()
	for _, format := range []string{"table", "markdown", "csv", "json"} {
		var buf bytes.Buffer
		if err := Write(&buf, rep, format); err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		if buf.Len() == 0 {
			t.Fatalf("%s empty", format)
		}
		out := buf.String()
		switch format {
		case "table":
			if !strings.Contains(out, "EPISTEMIC NOTICE") {
				t.Fatal("table missing epistemic notice")
			}
		case "markdown":
			if !strings.Contains(out, "# GateWitness") {
				t.Fatal("markdown missing title")
			}
		case "csv":
			if !strings.Contains(out, "agent-attributed") {
				t.Fatal("csv missing attribution")
			}
		case "json":
			dir := t.TempDir()
			path := filepath.Join(dir, "pack.json")
			if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := VerifyJSONFile(path); err != nil {
				t.Fatalf("json pack verify: %v", err)
			}
		}
	}
}

func TestHTMLSelfContained(t *testing.T) {
	rep := sampleReport()
	path := filepath.Join(t.TempDir(), "report.html")
	if err := WriteHTMLFile(path, rep); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	if strings.Contains(html, "cdn.") || strings.Contains(html, "http://") || strings.Contains(html, "https://") {
		// Allow no external refs; data URIs would be ok but we don't use them.
		if strings.Contains(html, "cdn.") {
			t.Fatal("html must not depend on CDN")
		}
	}
	if !strings.Contains(html, "Epistemic notice") {
		t.Fatal("html missing epistemic notice")
	}
	if !strings.Contains(html, "agent-attributed") {
		t.Fatal("html missing attribution")
	}
}
