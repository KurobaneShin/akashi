# 0019. Every tool is classified; an unknown tool marks the read set incomplete

Date: 2026-12-08
Status: Accepted

Amends [0018](0018-bash-reads-by-shell-parser.md).

## Context

Milestone 1 wrote read-set rows for `Read`, `Grep`, `Glob` and `Bash` and ignored every other tool. `Edit` and `Write` show or set file content, `NotebookRead` reads a file, and local MCP servers (qmd, graphify, ai-memory) return file content without a path the core can check. A session that learned through them looked complete.

## Decision

Each tool name falls in exactly one class. The class decides what ingest records on PostToolUse.

| Class | Tools | Read set | Session |
|---|---|---|---|
| Reads a file | `Read`, `NotebookRead` | path, hash from the hook ([0016](0016-hash-reads-in-the-hook.md)) | unchanged |
| Searches | `Grep`, `Glob` | search root, hash of the canonical result | unchanged |
| Shell | `Bash` | per [0018](0018-bash-reads-by-shell-parser.md) | incomplete outside the safe subset |
| Writes a file | `Write` | path, SHA-256 of `tool_input.content` | unchanged |
| Edits a file | `Edit` | path, SHA-256 of `originalFile` with `oldString` replaced by `newString` (all occurrences only with `replaceAll`) | unchanged |
| Edits without a usable result | `MultiEdit`, `NotebookEdit` | path, `NULL` hash | unchanged |
| Shows no file content | `TodoWrite`, `ExitPlanMode`, `AskUserQuestion`, `KillShell`, `ToolSearch` | nothing | unchanged |
| Anything else | every `mcp__*` tool (local or not), `Task`, `Agent`, `Skill`, `BashOutput`, `WebFetch`, `WebSearch`, unknown names | nothing | `read_set_incomplete` |

- The `Edit` hash is `NULL` when `originalFile` is missing, `oldString` is empty or absent, or it occurs more than once without `replaceAll`.
- The `Write` and `Edit` hashes are what the agent believes the file holds after the call. `recall` re-hashes the file on disk, so a wrong belief can only give `stale`, never `valid`.
- A search hash covers `filenames`, `content` and `numFiles` of the tool response; a Bash listing hash covers `stdout` and `stderr`. Timing fields such as `durationMs` are left out, so the same search seen twice has one hash. A response without these fields gets `NULL`.
- `read_set` rows carry `kind` (`file` or `search`) in the primary key, so `cat a && ls a` keeps both rows.

## Consequences

- New tools fail closed: they mark the session incomplete until someone classifies them here.
- Sessions that use subagents, skills or any MCP server are incomplete, so their claims are never served as `valid`. Shadow-mode data (milestone 2) will show how many; if a subagent's own tool calls reach the hook with the parent session id (not yet checked), `Task` can move to "shows no file content".
- Codex tool names (`apply_patch`, `shell`) are unknown, so Codex sessions are incomplete; they are already `external` ([0007](0007-write-trust-by-level.md)).
