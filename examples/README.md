# Examples

## Offline fixture demo

`fixture/` is a realistic synthetic dataset for `gatewitness demo`:

- `github/demo.json` — four merged PRs into `main` (human, agent-approved, post-merge check, stale approval)
- `sessions/claude/` — Claude Code JSONL containing `gh pr review --approve` / `gh pr merge` for PR #102
- `sessions/codex/` — Codex JSONL with non-gate activity (should not attribute PR #103)
- `hookproof/hookproof.jsonl` — hash-chained HookProof records for interactive approve/merge of PR #101

Regenerate the HookProof chain after changing hash logic:

```bash
go run scripts/gen_demo_hookproof.go
```
