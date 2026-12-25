# Contributing to GateWitness

Thanks for helping harden change-management evidence for agentic workflows.

## Development

Requirements: Go 1.22+.

```bash
git clone https://github.com/Cole-Z/gatewitness.git
cd gatewitness
go test -race ./...
go vet ./...
go build -o bin/gatewitness ./cmd/gatewitness
./bin/gatewitness demo
```

Optional local lint (also run in CI):

```bash
go install honnef.co/go/tools/cmd/staticcheck@latest
staticcheck ./...
```

## Project layout

- `cmd/gatewitness` — CLI entrypoint
- `internal/github` — read-only GitHub / fixture ingestion
- `internal/agent` — Claude Code & Codex session parsers
- `internal/correlate` — attribution (human-verified / agent-attributed / unknown)
- `internal/anomaly` — gate anomaly rules
- `internal/hookproof` — forward-looking `gh` recorder / shim
- `internal/report` — table / markdown / CSV / hash-chained JSON / HTML
- `examples/fixture` — offline demo dataset

## Epistemic honesty

Do not add logic that treats missing agent transcripts as human approvals.
Attribution must remain one of:

- `human-verified`
- `agent-attributed`
- `unknown`

## Pull requests

- Keep the dependency footprint small (prefer the Go standard library).
- Add or update tests for parsers, correlation edge cases, anomaly rules, hash-chain verification, and output formats.
- Run `gatewitness demo` and confirm terminal + JSON + HTML outputs still look right.
- Never commit secrets or live GitHub tokens; use fixtures for demos.

## Reporting issues

Include the GateWitness version, whether you used `--fixture` or live mode, and which attribution/anomaly findings look wrong — plus a redacted fixture when possible.
