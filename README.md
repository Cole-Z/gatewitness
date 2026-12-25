# GateWitness

**Local, read-only evidence for who really approved a GitHub merge — human, agent, or unknown.**

When coding agents run with a developer's `gh` credentials, GitHub records approvals as the human's own (see *Who Approved This?*, arXiv [2610.28683](https://arxiv.org/abs/2610.28683)). SOC 2 **CC8.1** change-management audits cannot tell from GitHub's API alone whether a person or an agent session approved a merge, or whether gates were bypassed (stale approvals, checks finishing after merge, unprotected branches, protection toggles).

GateWitness reconstructs that evidence on your machine. Zero SaaS. Zero cost. Offline demo included.

```bash
go install github.com/Cole-Z/gatewitness/cmd/gatewitness@latest
# or: go build -o bin/gatewitness ./cmd/gatewitness

gatewitness demo
```

## Quickstart (5 seconds, no token)

```bash
git clone https://github.com/Cole-Z/gatewitness.git
cd gatewitness
go run ./cmd/gatewitness demo
```

The bundled fixture simulates four merges into `main`:

| PR  | Story                         | Attribution         | Notable finding                          |
| --- | ----------------------------- | ------------------- | ---------------------------------------- |
| 101 | Normal human approve + merge  | `human-verified`    | HookProof TTY / shell parent chain       |
| 102 | Agent approved via `gh`       | `agent-attributed`  | Claude Code session matched              |
| 103 | Human-looking, CI late        | `unknown`           | Check finished **after** merge           |
| 104 | Hotfix                       | `unknown`           | Stale approval + missing required check  |

> **Epistemic rule:** Agent transcripts can be missing or deleted. Attribution is always one of:
> - `human-verified` — HookProof / explicit non-agent evidence
> - `agent-attributed` — matched local Claude Code or Codex session
> - `unknown` — no local log matched (**not** “clean/human”)

## What it does

1. **Ingests GitHub evidence (read-only)** — merged PRs, reviews/approvals, check runs / commit statuses, branch protection (and org audit log when permitted) via `gh` or the REST API (`GITHUB_TOKEN` / `gh auth token`). Optional endpoints that return 403/404 are recorded as verification gaps — never fabricated.
2. **Correlates local agent sessions** — parses Claude Code (`~/.claude/projects/**/*.jsonl`) and Codex (`~/.codex/sessions/**/*.jsonl`) for `gh pr review --approve`, `gh pr merge`, and REST/GraphQL review/merge calls.
3. **Flags gate anomalies** — agent-via-human-account, self-approval, single-actor approve+merge, stale approvals, failed/missing/post-merge checks, unprotected branches, protection changes near the merge window.
4. **Emits auditor-friendly packs** — terminal table, Markdown, CSV, hash-chained JSON (SHA-256 + manifest), and self-contained static HTML (no CDN).
5. **HookProof recorder** — optional `gh` shim / `gatewitness record` that logs TTY, parent process chain, and agent env markers into a local hash-chained JSONL log for forward-looking confidence.

## Live audit

```bash
export GITHUB_TOKEN=...   # or: gh auth login
gatewitness audit --repo owner/name --branch main
gatewitness audit --repo owner/name --format json --out evidence.json
gatewitness audit --repo owner/name --html report.html
gatewitness verify evidence.json
```

Offline / CI-friendly:

```bash
gatewitness audit --fixture examples/fixture/github/demo.json \
  --claude-root examples/fixture/sessions/claude \
  --codex-root examples/fixture/sessions/codex \
  --hookproof examples/fixture/hookproof/hookproof.jsonl
```

## HookProof (forward-looking)

```bash
# One-shot wrap
gatewitness record --log ~/.gatewitness/hookproof.jsonl -- gh pr review 42 --approve

# Or install a PATH shim
gatewitness shim install --dir ~/.gatewitness/bin
export GATEWITNESS_REAL_GH="$(command -v gh)"
export PATH="$HOME/.gatewitness/bin:$PATH"
gh pr review 42 --approve   # recorded, then passed through
```

`gatewitness audit` automatically ingests HookProof records when present and can upgrade attribution to `human-verified` (interactive shell, no agent env) or `agent-attributed` (agent env / parent chain markers).

## CLI

```
gatewitness audit [flags]
  --repo owner/name          GitHub repository (live mode)
  --branch main              Target branch (default main)
  --fixture / --input PATH   Offline fixture JSON
  --format table|markdown|csv|json
  --html PATH                Self-contained HTML timeline
  --out PATH                 Write primary format to file
  --since RFC3339            Lower bound for merged_at
  --limit N                  Max merged PRs (live)
  --claude-root PATH         Claude Code session root(s), comma-separated
  --codex-root PATH          Codex session root(s), comma-separated
  --hookproof PATH           HookProof JSONL path
  --skip-sessions            Do not scan local agent logs
  --window duration          Correlation window (default 2h)

gatewitness demo [--format ...] [--html PATH]
gatewitness record [--log PATH] -- gh ...
gatewitness shim install [--dir PATH]
gatewitness verify evidence.json
gatewitness version
```

Env overrides: `GATEWITNESS_REPO`, `GATEWITNESS_BRANCH`, `GATEWITNESS_CLAUDE_ROOT`, `GATEWITNESS_CODEX_ROOT`, `GATEWITNESS_HOOKPROOF`, `GITHUB_TOKEN` / `GH_TOKEN`, `GATEWITNESS_REAL_GH`.

## Sample demo output

```
Summary  merges=4  human-verified=1  agent-attributed=1  unknown=2  anomalies=… (critical=…)

PR     MERGED                 ATTRIBUTION      MERGED BY          TITLE
#101   2026-03-10 15:12 UTC   human-verified   sam-lead           Add idempotency keys…
#102   2026-03-12 18:25 UTC   agent-attributed jordan-dev         Bump rate-limiter…
       ! [critical] Agent-submitted approval via human account
#103   …                      unknown          sam-lead           Fix webhook signature…
       ! [critical] Check finished after merge
#104   …                      unknown          casey-dev          Hotfix: nil map…
       ! [critical] Stale approval
```

## SOC 2 CC8.1 relevance

CC8.1 expects authorized, reviewed changes. GitHub's approval actor field answers “which account?”, not “which session?”. GateWitness gives GRC / security teams a **local evidence pack** that:

- separates `human-verified` vs `agent-attributed` vs `unknown`
- surfaces gate bypass patterns auditors actually ask about
- produces integrity-verifiable JSON (`gatewitness verify`) suitable for workpapers

It does **not** replace branch protection, CODEOWNERS, or identity systems — it makes their blind spots visible.

## Threat model & limitations

- **Transcript tamper / deletion:** Local session logs are not a trusted computing base. Missing logs ⇒ `unknown`, never silent “human”. Prefer HookProof for forward-looking assurance.
- **Token scope:** Org audit logs and some ruleset APIs often return 403; GateWitness records the gap instead of inventing protection events.
- **Correlation windows:** Matches use repo + PR + time window heuristics; clock skew and bulk agent activity can produce false positives/negatives — treat findings as investigative leads.
- **Read-only:** GateWitness never approves, merges, or changes protection.
- **Not a legal determination:** Output is evidence reconstruction for humans, not an automated compliance certification.

## Install from source

```bash
git clone https://github.com/Cole-Z/gatewitness.git
cd gatewitness
go test -race ./...
go build -o bin/gatewitness ./cmd/gatewitness
```

## License

MIT — see [LICENSE](LICENSE). Contributions welcome — see [CONTRIBUTING.md](CONTRIBUTING.md).
