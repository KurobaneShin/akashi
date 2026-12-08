# 0029. Grok Build events: detected by payload, mapped onto the existing classes

Date: 2026-12-08
Status: Accepted

## Context

Grok Build runs the hooks of `~/.claude/settings.json`, so its events arrive as agent `claude`, with other tool names and MCP tools named `<server>__<tool>` without `mcp__`. Its transcripts are in `~/.grok/sessions/`. A real headless session (grok 1.0.106) is the fixture `internal/ingest/testdata/grok-session`.

## Decision

- A payload is Grok's when it has `workspaceRoot` and `hookEventName`, camelCase fields Claude Code never sends (Grok also sends the snake_case ones). The session records `agent = 'grok'`; writer trust follows the same rules as Claude.
- The hook and the ingest share one mapping (`capture.GrokTool`), so the hook hashes what Grok reads:

| Grok | Class |
|---|---|
| `read_file` (`target_file`) | `Read` (`file_path`) |
| `write` | `Write` |
| `search_replace` | `Edit` |
| `list_dir` (`target_directory`) | `Glob` (`path`) |
| `grep` | `Grep` |
| `run_terminal_command` | `Bash` |
| `todo_write`, `exit_plan_mode`, `ask_user_question`, `kill_command_or_subagent`, `search_tool` | shows no file content |
| `web_fetch` | `WebFetch` (external) |
| `<server>__<tool>` with `tool_input: {tool_name, tool_input}` | `mcp__<server>__<tool>` with the inner input |

- Other Grok tools (`spawn_subagent`, `get_command_or_subagent_output`, `monitor`, `use_tool`, `workflow`, image tools) stay unclassified, so they mark the session incomplete.

## Consequences

- Grok's `search_replace` and terminal responses have other shapes than Claude's, so the Edit hash and the Bash listing hash are `NULL` (fail closed); file reads through `read_file` and `cat` are hashed by the hook.
- Grok subagents (`spawn_subagent`) were not probed; until they are, they mark the session incomplete.
