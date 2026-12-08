# 0015. MCP trust by allowlist in the user config (D11)

Date: 2026-12-08
Status: Accepted

## Context

[0007](0007-write-trust-by-level.md) marks a session `external` once it uses any `mcp__*` tool. The author's sessions call qmd, graphify and ai-memory in almost every task, so nearly every session lands in quarantine and shadow mode (milestone 7) would have no data.

## Decision

- `$AKASHI_HOME/config.toml` lists the MCP servers whose tools count as local:

  ```toml
  [mcp]
  local = ["qmd", "graphify", "ai-memory"]
  ```

- The default is an empty list: every `mcp__*` tool stays `external`.
- `akashi ingest` decides from the raw tool name `mcp__<server>__<tool>`, matching `<server>` exactly. A name with no tool part, or with a second `__` (a server named `qmd__evil` would otherwise read as `qmd`), is `external`.
- A config file that does not parse, or has an unknown key, fails the ingest; nothing is recorded with a guessed policy.

## Consequences

- Accepted risk: ai-memory stores observations from sessions that read the web, so injected text can come back through it. Listing ai-memory as local trusts that path.
- The decision is made at ingest time. Writer trust is sticky, so adding a server to the list later does not clear sessions already marked `external`.
- Bash commands that reach the network (`curl`, `gh`) do not mark a session `external`; they mark the read set incomplete ([0018](0018-bash-reads-by-shell-parser.md)).
