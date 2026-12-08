# Report: brief 0001 (bootstrap v0.1, milestone 1)

Branch: `feat/v0.1-m1`. Date: 2026-12-08.

## Progress

- [x] Docs: 11 ADRs (`docs/adr/0001`–`0011`), `architecture.md`, `plan.md`, `prior-art.md`, README
- [x] Go scaffold: `go.mod` (Go 1.27.4), `.golangci.yml` (shinigami rules minus its depguard project rules), `tools/nocomment`, CI, `AGENTS.md` + `CLAUDE.md` (1349 bytes together)
- [x] Milestone 1: SQLite core, capture hook, `akashi ingest`, writer trust, read-set test on a real session, hook benchmark
- [x] Gate, push, draft PR: https://github.com/KurobaneShin/akashi/pull/1

## Milestone 1 exit check

1. Read set of a real session matches the transcript. A real headless Claude Code session (`claude -p --model haiku`, US$ 0.003) ran in a temporary project with the hook installed through `--settings` and user settings off (`--setting-sources local`). It used Glob, Grep and two Reads. Its 8 spool events and a minimised transcript (only `tool_use` and `tool_result` blocks; account fields and API blobs dropped, `/home/<user>` rewritten) are the fixture in `internal/ingest/testdata/claude-session`. `TestReadSetMatchesTranscriptReadGrepGlob` ingests the spool and compares `read_set` to the transcript's successful Read/Grep/Glob calls by `tool_use_id`. Mutation check: dropping `Glob` from the read-set switch makes the test fail.
2. Hook p95 < 20 ms. `go test -run '^$' -bench HookProcess -benchtime 1000x -count 3 ./cmd/akashi` builds the binary and measures spawn-to-exit of `akashi hook claude` with the payload on stdin, 1000 runs per sample, on this machine (WSL2, 32 threads, warm cache):

| Payload | p50 | p95 | max |
|---|---|---|---|
| Largest fixture event (761 B) | 1.73–1.80 ms | 2.10–2.42 ms | 2.96–3.37 ms |
| Synthetic Read, 256 KiB | 2.15–2.42 ms | 2.64–3.23 ms | 3.62–4.98 ms |

The harness does not include the `sh -c` that Claude Code and Codex wrap around the command; that cost is the agent's, not akashi's.

End to end: `akashi ingest` on the real session's spool recorded 4 read-set rows; the Read hash of `src/auth.go` equals `sha256sum` of the file; the session is `local`; `journal_mode` is `wal`.

## Gate output

```
$ golangci-lint run ./... && go test -count=1 ./... && go run ./tools/nocomment . && govulncheck ./...
0 issues.
ok  	github.com/KurobaneShin/akashi/cmd/akashi	0.002s [no tests to run]
ok  	github.com/KurobaneShin/akashi/internal/ingest	0.017s
ok  	github.com/KurobaneShin/akashi/internal/spool	0.002s
ok  	github.com/KurobaneShin/akashi/internal/store	0.005s
ok  	github.com/KurobaneShin/akashi/tools/nocomment	0.002s
No vulnerabilities found.
```

Also run locally: `GOOS=linux|windows|darwin` × `amd64|arm64` `CGO_ENABLED=0 go build ./...` and `GOOS=<each> golangci-lint run ./...`: all clean. CI on PR #1 (run 48106685727): lint, test on ubuntu, windows and macos all pass. The first macOS attempt was cancelled after 15 min without a runner; the re-run passed.

## Decisions

- One file per spool event, written to `spool/tmp/` then renamed. No lock, no partial reads by ingest, safe for parallel tool calls on Linux, macOS and Windows.
- The hook always exits 0 and prints nothing, including on error (error goes to stderr). Exit 2 blocks the tool call in both Claude Code and Codex.
- File hash bound to the read: hashed only if mtime < PreToolUse capture time − 2 s and mtime/size are stable across the hash; else NULL (ADR 0010). Consequence: `akashi ingest` run after the agent edits a file it read gives NULL for that read.
- Grep/Glob read-set hash = SHA-256 of the `tool_response` the agent saw; `query` keeps the raw `tool_input` so milestone 2 can re-run the search and compare.
- Writer trust: `external` on `WebFetch`, `WebSearch` or any `mcp__*` tool; every Codex session is `external` because Codex hosted web search does not fire hooks (Codex hooks docs and schema: https://learn.chatgpt.com/docs/hooks, https://github.com/openai/codex/tree/main/codex-rs/hooks/schema/generated). Policy is decided at ingest from raw tool names, so it can change without recapture.
- SQLite driver linked into the same binary as the hook: p95 stays ~2–3 ms, so no separate hook binary.
- Schema check: a Level 1 claim cannot reference an agent session (ADR 0011).
- Lint exceptions: `gosec` G304 on two lines with `//nolint` + reason (reading the agent's files is the feature; the spool path comes from akashi's own listing); `gosec` G204/G304/G703 excluded in `_test.go`.
- CI tests on ubuntu, windows and macos (shinigami tests ubuntu and windows only).

## Left out, and why

- Milestone 0: brief says it uses the author's local data and runs in the main session.
- Codex fixture from a real session: `codex` is not installed on this machine. The Codex path is covered by the payload schema (same fields as Claude Code) and a synthetic test; a real Codex session still needs a check.
- Reads through `Bash` (`cat`, `rg`, `sed -n`): recorded as events, not in the read set. Parsing shell is not reliable; milestone 2 must refuse or flag claims from sessions with Bash reads.
- Failed tool calls (`PostToolUseFailure`) are not in the read set; the hook config in the README does not subscribe to them.
- Claims, anchors, evidence and verdicts tables exist but nothing writes them until milestone 2.

## Open questions

1. MCP allowlist: should ai-memory and qmd MCP tools count as local? Today every `mcp__*` tool marks the session external, which will quarantine most of the author's sessions.
2. Ingest timing: run `akashi ingest` from a Stop hook (in the background) to keep the gap between read and hash short, or hash Reads inside the hook (costs about one file read per Read call)?
3. Older Claude Code versions without `tool_use_id` would collide on `read_set` primary key `(session_id, tool_use_id)`. Current version (2.1.339) sends it; reject such events or key by event id?
