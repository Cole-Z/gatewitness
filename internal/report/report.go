// Package report renders GateWitness audit reports in multiple formats.
package report

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"os"
	"strings"
	"time"

	"github.com/Cole-Z/gatewitness/internal/hashchain"
	"github.com/Cole-Z/gatewitness/internal/model"
)

// Format names supported by the CLI.
const (
	FormatTable    = "table"
	FormatMarkdown = "markdown"
	FormatCSV      = "csv"
	FormatJSON     = "json"
)

// Write renders the report to w in the named format.
func Write(w io.Writer, rep *model.AuditReport, format string) error {
	switch strings.ToLower(format) {
	case FormatTable, "text", "":
		return WriteTable(w, rep)
	case FormatMarkdown, "md":
		return WriteMarkdown(w, rep)
	case FormatCSV:
		return WriteCSV(w, rep)
	case FormatJSON:
		return WriteJSON(w, rep)
	default:
		return fmt.Errorf("unknown format %q (want table|markdown|csv|json)", format)
	}
}

// Summarize fills ReportSummary counters.
func Summarize(rep *model.AuditReport) {
	s := model.ReportSummary{TotalMerges: len(rep.Merges)}
	for _, m := range rep.Merges {
		switch m.Attribution {
		case model.AttributionHumanVerified:
			s.HumanVerified++
		case model.AttributionAgentAttributed:
			s.AgentAttributed++
		default:
			s.UnknownAttribution++
		}
		s.AnomalyCount += len(m.Anomalies)
		for _, a := range m.Anomalies {
			if a.Severity == model.SeverityCritical {
				s.CriticalAnomalies++
			}
		}
	}
	rep.Summary = s
}

// WriteTable prints a scannable terminal summary.
func WriteTable(w io.Writer, rep *model.AuditReport) error {
	fmt.Fprintln(w, "GateWitness audit")
	fmt.Fprintln(w, strings.Repeat("═", 72))
	fmt.Fprintf(w, "Repo: %s    Branch: %s    Mode: %s\n", rep.Repo, rep.TargetBranch, rep.SourceMode)
	fmt.Fprintf(w, "Generated: %s    Tool: %s\n", rep.GeneratedAt.UTC().Format(time.RFC3339), rep.ToolVersion)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "EPISTEMIC NOTICE")
	fmt.Fprintln(w, wrap(rep.EpistemicNotice, 72))
	fmt.Fprintln(w)
	fmt.Fprintf(w, "Summary  merges=%d  human-verified=%d  agent-attributed=%d  unknown=%d  anomalies=%d (critical=%d)\n",
		rep.Summary.TotalMerges, rep.Summary.HumanVerified, rep.Summary.AgentAttributed,
		rep.Summary.UnknownAttribution, rep.Summary.AnomalyCount, rep.Summary.CriticalAnomalies)
	fmt.Fprintln(w)
	fmt.Fprintf(w, "%-6s %-22s %-16s %-18s %s\n", "PR", "MERGED", "ATTRIBUTION", "MERGED BY", "TITLE")
	fmt.Fprintln(w, strings.Repeat("─", 72))
	for _, m := range rep.Merges {
		title := m.Title
		if len(title) > 28 {
			title = title[:25] + "…"
		}
		fmt.Fprintf(w, "#%-5d %-22s %-16s %-18s %s\n",
			m.PRNumber,
			m.MergedAt.UTC().Format("2006-01-02 15:04 MST"),
			string(m.Attribution),
			trunc(m.MergedBy, 18),
			title,
		)
		for _, a := range m.Anomalies {
			fmt.Fprintf(w, "       ! [%s] %s — %s\n", a.Severity, a.Title, trunc(a.Detail, 60))
		}
	}
	if len(rep.Gaps) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Verification gaps (not fabricated):")
		for _, g := range rep.Gaps {
			fmt.Fprintf(w, "  - %s: %s (%s)\n", g.Signal, g.Reason, g.Impact)
		}
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Attribution legend: human-verified | agent-attributed | unknown")
	return nil
}

// WriteMarkdown writes a Markdown evidence report.
func WriteMarkdown(w io.Writer, rep *model.AuditReport) error {
	fmt.Fprintln(w, "# GateWitness Audit Report")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "- **Repo:** `%s`\n", rep.Repo)
	fmt.Fprintf(w, "- **Branch:** `%s`\n", rep.TargetBranch)
	fmt.Fprintf(w, "- **Mode:** %s\n", rep.SourceMode)
	fmt.Fprintf(w, "- **Generated:** %s\n", rep.GeneratedAt.UTC().Format(time.RFC3339))
	fmt.Fprintf(w, "- **Tool:** %s\n", rep.ToolVersion)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "## Epistemic notice")
	fmt.Fprintln(w)
	fmt.Fprintln(w, ">")
	fmt.Fprintln(w, ">", rep.EpistemicNotice)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "## Summary")
	fmt.Fprintln(w)
	fmt.Fprintf(w, "| Metric | Count |\n| --- | ---: |\n")
	fmt.Fprintf(w, "| Merges | %d |\n", rep.Summary.TotalMerges)
	fmt.Fprintf(w, "| Human-verified | %d |\n", rep.Summary.HumanVerified)
	fmt.Fprintf(w, "| Agent-attributed | %d |\n", rep.Summary.AgentAttributed)
	fmt.Fprintf(w, "| Unknown | %d |\n", rep.Summary.UnknownAttribution)
	fmt.Fprintf(w, "| Anomalies | %d |\n", rep.Summary.AnomalyCount)
	fmt.Fprintf(w, "| Critical anomalies | %d |\n", rep.Summary.CriticalAnomalies)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "## Merges")
	for _, m := range rep.Merges {
		fmt.Fprintln(w)
		fmt.Fprintf(w, "### PR #%d — %s\n", m.PRNumber, m.Title)
		fmt.Fprintln(w)
		fmt.Fprintf(w, "- Merged at: `%s` by `%s`\n", m.MergedAt.UTC().Format(time.RFC3339), m.MergedBy)
		fmt.Fprintf(w, "- Attribution: **%s** — %s\n", m.Attribution, m.AttributionNote)
		fmt.Fprintf(w, "- Approvals: %d\n", len(m.Approvals))
		if len(m.Anomalies) == 0 {
			fmt.Fprintln(w, "- Anomalies: none")
		} else {
			fmt.Fprintln(w, "- Anomalies:")
			for _, a := range m.Anomalies {
				fmt.Fprintf(w, "  - `[%s]` **%s**: %s\n", a.Severity, a.Title, a.Detail)
			}
		}
	}
	if len(rep.Gaps) > 0 {
		fmt.Fprintln(w)
		fmt.Fprintln(w, "## Verification gaps")
		fmt.Fprintln(w)
		for _, g := range rep.Gaps {
			fmt.Fprintf(w, "- `%s`: %s — _%s_\n", g.Signal, g.Reason, g.Impact)
		}
	}
	return nil
}

// WriteCSV writes one row per merge (plus anomaly rollup).
func WriteCSV(w io.Writer, rep *model.AuditReport) error {
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"repo", "pr", "title", "merged_at", "merged_by", "author",
		"attribution", "attribution_note", "approvals", "anomaly_count",
		"critical_anomalies", "anomaly_codes",
	})
	for _, m := range rep.Merges {
		crit := 0
		var codes []string
		for _, a := range m.Anomalies {
			codes = append(codes, string(a.Code))
			if a.Severity == model.SeverityCritical {
				crit++
			}
		}
		_ = cw.Write([]string{
			rep.Repo,
			fmt.Sprintf("%d", m.PRNumber),
			m.Title,
			m.MergedAt.UTC().Format(time.RFC3339),
			m.MergedBy,
			m.Author,
			string(m.Attribution),
			m.AttributionNote,
			fmt.Sprintf("%d", len(m.Approvals)),
			fmt.Sprintf("%d", len(m.Anomalies)),
			fmt.Sprintf("%d", crit),
			strings.Join(codes, "|"),
		})
	}
	cw.Flush()
	return cw.Error()
}

// WriteJSON writes a hash-chained evidence pack.
func WriteJSON(w io.Writer, rep *model.AuditReport) error {
	_, data, err := hashchain.SealReport(rep)
	if err != nil {
		return err
	}
	_, err = w.Write(data)
	if err != nil {
		return err
	}
	if len(data) == 0 || data[len(data)-1] != '\n' {
		_, err = io.WriteString(w, "\n")
	}
	return err
}

// WriteHTMLFile writes a self-contained static HTML timeline report.
func WriteHTMLFile(path string, rep *model.AuditReport) error {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"en\"><head><meta charset=\"utf-8\">")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">")
	b.WriteString("<title>GateWitness — ")
	b.WriteString(html.EscapeString(rep.Repo))
	b.WriteString("</title><style>")
	b.WriteString(htmlCSS)
	b.WriteString("</style></head><body>")
	b.WriteString(`<header><div class="brand">GateWitness</div>`)
	b.WriteString(`<p class="sub">Local evidence reconstruction for GitHub merge gates</p></header>`)
	b.WriteString(`<section class="meta">`)
	fmt.Fprintf(&b, `<div><span>Repo</span><strong>%s</strong></div>`, html.EscapeString(rep.Repo))
	fmt.Fprintf(&b, `<div><span>Branch</span><strong>%s</strong></div>`, html.EscapeString(rep.TargetBranch))
	fmt.Fprintf(&b, `<div><span>Mode</span><strong>%s</strong></div>`, html.EscapeString(rep.SourceMode))
	fmt.Fprintf(&b, `<div><span>Generated</span><strong>%s</strong></div>`, rep.GeneratedAt.UTC().Format(time.RFC3339))
	b.WriteString(`</section>`)
	b.WriteString(`<section class="notice"><h2>Epistemic notice</h2><p>`)
	b.WriteString(html.EscapeString(rep.EpistemicNotice))
	b.WriteString(`</p></section>`)
	b.WriteString(`<section class="summary"><h2>Summary</h2><div class="cards">`)
	b.WriteString(cardHTML("Merges", rep.Summary.TotalMerges, ""))
	b.WriteString(cardHTML("Human-verified", rep.Summary.HumanVerified, "ok"))
	b.WriteString(cardHTML("Agent-attributed", rep.Summary.AgentAttributed, "bad"))
	b.WriteString(cardHTML("Unknown", rep.Summary.UnknownAttribution, "warn"))
	b.WriteString(cardHTML("Critical anomalies", rep.Summary.CriticalAnomalies, "bad"))
	b.WriteString(`</div></section>`)
	b.WriteString(`<section class="timeline"><h2>Merge timeline</h2>`)
	for _, m := range rep.Merges {
		attrClass := "unknown"
		switch m.Attribution {
		case model.AttributionHumanVerified:
			attrClass = "ok"
		case model.AttributionAgentAttributed:
			attrClass = "bad"
		}
		b.WriteString(`<article class="merge">`)
		fmt.Fprintf(&b, `<div class="when">%s</div>`, m.MergedAt.UTC().Format("2006-01-02 15:04 UTC"))
		fmt.Fprintf(&b, `<h3>PR #%d — %s</h3>`, m.PRNumber, html.EscapeString(m.Title))
		fmt.Fprintf(&b, `<p class="attr %s">Attribution: %s</p>`, attrClass, html.EscapeString(string(m.Attribution)))
		fmt.Fprintf(&b, `<p class="note">%s</p>`, html.EscapeString(m.AttributionNote))
		fmt.Fprintf(&b, `<p>Author <code>%s</code> · Merged by <code>%s</code> · Approvals %d</p>`,
			html.EscapeString(m.Author), html.EscapeString(m.MergedBy), len(m.Approvals))
		if len(m.Anomalies) > 0 {
			b.WriteString(`<ul class="anoms">`)
			for _, a := range m.Anomalies {
				fmt.Fprintf(&b, `<li class="%s"><strong>%s</strong> — %s</li>`,
					html.EscapeString(string(a.Severity)),
					html.EscapeString(a.Title),
					html.EscapeString(a.Detail))
			}
			b.WriteString(`</ul>`)
		}
		b.WriteString(`</article>`)
	}
	b.WriteString(`</section>`)
	if len(rep.Gaps) > 0 {
		b.WriteString(`<section class="gaps"><h2>Verification gaps</h2><ul>`)
		for _, g := range rep.Gaps {
			fmt.Fprintf(&b, `<li><code>%s</code>: %s <em>(%s)</em></li>`,
				html.EscapeString(g.Signal), html.EscapeString(g.Reason), html.EscapeString(g.Impact))
		}
		b.WriteString(`</ul></section>`)
	}
	b.WriteString(`<footer>Generated by GateWitness · zero external CDN dependencies · hash-chained JSON available via --format json</footer>`)
	b.WriteString(`</body></html>`)
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func cardHTML(label string, n int, class string) string {
	return fmt.Sprintf(`<div class="card %s"><div class="n">%d</div><div class="l">%s</div></div>`, class, n, html.EscapeString(label))
}

const htmlCSS = `
:root{--bg:#f6f3ee;--ink:#1c1917;--muted:#57534e;--line:#d6d3d1;--ok:#166534;--bad:#9f1239;--warn:#a16207;--card:#fff}
*{box-sizing:border-box}body{margin:0;font:16px/1.5 "Iowan Old Style","Palatino Linotype",Palatino,Georgia,serif;background:radial-gradient(1200px 600px at 10% -10%,#e7e5e4,transparent),var(--bg);color:var(--ink)}
header{padding:2.5rem 1.5rem 1rem;max-width:920px;margin:0 auto}.brand{font-size:2.4rem;letter-spacing:.02em;font-weight:700}
.sub{color:var(--muted);margin:.25rem 0 0}section{max-width:920px;margin:0 auto;padding:1rem 1.5rem}
.meta{display:grid;grid-template-columns:repeat(auto-fit,minmax(160px,1fr));gap:.75rem}
.meta span{display:block;color:var(--muted);font-size:.75rem;text-transform:uppercase;letter-spacing:.08em}
.notice{background:var(--card);border:1px solid var(--line);padding:1rem 1.25rem}
.cards{display:grid;grid-template-columns:repeat(auto-fit,minmax(120px,1fr));gap:.75rem}
.card{background:var(--card);border:1px solid var(--line);padding:1rem}.card .n{font-size:1.8rem;font-weight:700}.card .l{color:var(--muted);font-size:.85rem}
.card.ok .n{color:var(--ok)}.card.bad .n{color:var(--bad)}.card.warn .n{color:var(--warn)}
.merge{background:var(--card);border:1px solid var(--line);padding:1.1rem 1.25rem;margin:0 0 1rem;border-left:4px solid var(--line)}
.merge .when{color:var(--muted);font-size:.85rem}.attr{font-weight:700}.attr.ok{color:var(--ok)}.attr.bad{color:var(--bad)}.attr.unknown{color:var(--warn)}
.anoms{padding-left:1.1rem}.anoms .critical{color:var(--bad)}.anoms .warning{color:var(--warn)}
.gaps ul{padding-left:1.1rem}footer{max-width:920px;margin:2rem auto;padding:1rem 1.5rem 3rem;color:var(--muted);font-size:.85rem}
code{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,monospace;font-size:.9em}
`

func wrap(s string, width int) string {
	words := strings.Fields(s)
	if len(words) == 0 {
		return s
	}
	var lines []string
	var line string
	for _, w := range words {
		if line == "" {
			line = w
			continue
		}
		if len(line)+1+len(w) > width {
			lines = append(lines, line)
			line = w
			continue
		}
		line += " " + w
	}
	if line != "" {
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}

// VerifyJSONFile verifies a hash-chained evidence pack on disk.
func VerifyJSONFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return hashchain.VerifyPack(data)
}

// UnmarshalReport extracts the inner report from a sealed pack or raw report.
func UnmarshalReport(data []byte) (*model.AuditReport, error) {
	var pack hashchain.Pack
	if err := json.Unmarshal(data, &pack); err == nil && len(pack.Report) > 0 {
		var rep model.AuditReport
		if err := json.Unmarshal(pack.Report, &rep); err != nil {
			return nil, err
		}
		return &rep, nil
	}
	var rep model.AuditReport
	if err := json.Unmarshal(data, &rep); err != nil {
		return nil, err
	}
	return &rep, nil
}
