# akashi

The missing validity layer for coding-agent memory: every reused claim carries the evidence and the code state that produced it, and stops being served the moment that state changes.

Status: v0.1 milestone 1 (capture). See [docs/plan.md](docs/plan.md), [docs/architecture.md](docs/architecture.md) and [docs/adr](docs/adr/README.md).

## Capture what agents read

```sh
go install github.com/KurobaneShin/akashi/cmd/akashi@latest
```

Claude Code (`~/.claude/settings.json`) and Codex (`~/.codex/hooks.json`) use the same shape; use `akashi hook codex` for Codex:

```json
{
  "hooks": {
    "PreToolUse":  [{"hooks": [{"type": "command", "command": "akashi hook claude"}]}],
    "PostToolUse": [{"hooks": [{"type": "command", "command": "akashi hook claude"}]}],
    "Stop":        [{"hooks": [{"type": "command", "command": "akashi hook claude"}]}]
  }
}
```

The hook appends each tool event to `~/.akashi/spool` (override with `AKASHI_HOME`), with the SHA-256 of any file a `Read` or a safe Bash command read. On `Stop` it starts `akashi ingest` in the background, which moves the spool into `~/.akashi/akashi.db` and records each session's read set and writer trust. Its output goes to `~/.akashi/ingest.log`; `akashi ingest` also runs by hand.

MCP servers whose tools count as local input go in `~/.akashi/config.toml`; every other `mcp__*` tool quarantines the session:

```toml
[mcp]
local = ["qmd", "graphify", "ai-memory"]
```

## Licence

MIT
