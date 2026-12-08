# akashi

The missing validity layer for coding-agent memory: every reused claim carries the evidence and the code state that produced it, and stops being served the moment that state changes.

Status: v0.1 milestone 2 (capture, `remember` / `recall`, shadow mode). See [docs/plan.md](docs/plan.md), [docs/architecture.md](docs/architecture.md) and [docs/adr](docs/adr/README.md).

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

## Remember and recall over MCP

`akashi mcp` is an MCP server on stdio with two tools. Register it under the name `akashi`: ingest treats `mcp__akashi__*` as akashi's own tools, and any other name as an unknown MCP server that quarantines the session.

Claude Code:

```sh
claude mcp add --scope user akashi -- akashi mcp
```

Codex (`~/.codex/config.toml`):

```toml
[mcp_servers.akashi]
command = "akashi"
args = ["mcp"]
```

- `remember` stores a level 3 claim (`claim_kind`: `local`, `absence`, `finding`, `hypothesis`; `text`; optional `citations` with `path`, `start_line`, `end_line`). Its anchors are the files the session read before the call, with their hashes. It needs the capture hooks above, and it finds the calling session through the `claudecode/toolUseId` request field that Claude Code sends. A client that does not send it (Codex is not checked yet) gets `remember` refused; `recall` still works, without the caller's quarantined claims.
- `recall` searches the claims of the current repository and re-hashes every anchor before answering: `valid`, `stale` (withheld) or `unverifiable` (served as a labeled hint, with the reason).

akashi starts in shadow mode: `recall` checks and logs what it would serve in the `recall_log` table and answers with one line saying it is in shadow mode. To serve results, set in `~/.akashi/config.toml`:

```toml
mode = "serve"
```

Claims are markdown files with frontmatter in `~/.akashi/claims/`; the SQLite database indexes them (FTS5) and holds their anchors.

## Licence

MIT
