# 0026. REPL, Poll and subagents are containers: their I/O arrives as hooked calls

Date: 2026-12-08
Status: Accepted

Amends [0019](0019-every-tool-classified.md).

## Context

In Claude Code's Code Mode (`CLAUDE_CODE_EXPERIMENTAL_CODE_MODE=1`), the agent runs JavaScript in a `REPL` tool and waits on it with `Poll`. On the first real database these two were 160 of 562 events, and each one marked the session incomplete. Headless `claude -p` does not offer `REPL`, so the check ran in an interactive session (Claude Code 2.1.339, Sonnet) driven through tmux; its 38 hook events are the fixture `internal/ingest/testdata/claude-repl`.

## Decision

Observed, one REPL call using every global that touches a file, a shell or a tool:

| Global | Hook event in the same session |
|---|---|
| `` $`cmd` `` | `Bash` with the command |
| `file(p).text()`, `.json()`, `.lines()` | `Read` |
| `file(p).slice(a, b)` | `Read` with `offset` and `limit` |
| `file(p).exists()` | `Read` with `limit: 1` |
| `write(p, s)` | `Write` |
| `edit(p, [[old, new]])` | `Read`, then `Edit` |
| `tools.Read`, `tools.Bash`, `tools.Glob`, `tools.Grep`, `tools.mcp__*` | the same tool |
| `tools.Agent` | `Agent`; the subagent's own calls carry the parent `session_id` plus `agent_id` |

- `REPL`, `Agent` and `Task` are containers: they read nothing themselves, and the calls inside them enter the read set as their own events. `Poll` shows no file content.
- REPL code is scanned for I/O that would bypass the hook: `fetch(`, `require(`, `import(`, `eval(`, `Function(`, `process.`, `Bun.`, `Deno.`, `Reflect.`, `globalThis[`, `constructor`. A match marks the event incomplete with the reason `repl: code may read outside tool calls: <match>`. None of 105 real REPL calls matched.

## Consequences

- The scan is a denylist over the code text, so it catches a cooperative agent's direct use, not deliberate obfuscation. The completeness guarantee assumes the agent does not hide I/O from its own harness; the same assumption already holds for Bash commands that read through files the agent wrote.
- A subagent's reads join the parent session's read set, so a claim may depend on files only the subagent saw. That is more conservative (more anchors that can go stale), never less.
- Other `file()` methods or globals that appear later are unknown until a new probe classifies them.
