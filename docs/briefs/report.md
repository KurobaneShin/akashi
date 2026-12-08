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

1. ~~MCP allowlist~~: D11, ADR 0015 (brief 0003). Should ai-memory and qmd MCP tools count as local? Today every `mcp__*` tool marks the session external, which will quarantine most of the author's sessions.
2. ~~Ingest timing~~: D12, ADR 0016 (brief 0003). Run `akashi ingest` from a Stop hook (in the background) to keep the gap between read and hash short, or hash Reads inside the hook (costs about one file read per Read call)?
3. ~~Events without `tool_use_id`~~: D13, ADR 0017 (brief 0003). Older Claude Code versions without `tool_use_id` would collide on `read_set` primary key `(session_id, tool_use_id)`. Current version (2.1.339) sends it; reject such events or key by event id?

# Report: brief 0003 (close milestone 1 gaps, D11–D14)

Branch `feat/v0.1-m1`, rebased on `origin/main` (b8d8dd9) and pushed with `--force-with-lease`. PR #1 stays draft.

## What changed

| Decision | Code | ADR |
|---|---|---|
| D11 MCP allowlist | `internal/config` reads `$AKASHI_HOME/config.toml` (`[mcp] local = [...]`, strict: unknown key or bad TOML fails the ingest); ingest matches `<server>` in `mcp__<server>__<tool>` exactly; no tool part or a second `__` is `external` | 0015 |
| D12 hash in the hook | `internal/capture` hashes the file of a PostToolUse `Read` (4 MiB cap, dropped if mtime or size changes while hashing) into the envelope `files`; ingest keeps the PreToolUse − 2 s mtime bound; Stop starts a detached `akashi ingest`; `internal/filelock` (`flock`, `LockFileEx`) makes a second ingest exit 0 with a message | 0016, 0010 amended |
| D13 no `tool_use_id` | rejected to `spool/rejected/`, counted: `ingested N event(s), rejected M (K without tool_use_id)` | 0017 |
| D14 Bash reads | `internal/shellread` (`mvdan.cc/sh/v3` v3.15.0): safe subset into the read set, anything else sets `sessions.read_set_incomplete` (sticky, at PreToolUse or PostToolUse) | 0018 |

Schema: `read_set` key is now `(session_id, tool_use_id, path)` (a Bash call can read several files); `sessions.read_set_incomplete`. Schema v1 edited in place, no migration: v0.1 is unreleased and no `~/.akashi` database exists.

## Gate output (local, real, at 0e4c8dd)

```
$ time timeout 15m bash -c 'golangci-lint run ./... && go test -race -count=1 ./... && go run ./tools/nocomment . && go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...'
0 issues.
ok  	github.com/KurobaneShin/akashi/cmd/akashi	1.428s
ok  	github.com/KurobaneShin/akashi/internal/adversarial	1.588s
ok  	github.com/KurobaneShin/akashi/internal/capture	1.039s
ok  	github.com/KurobaneShin/akashi/internal/config	1.010s
ok  	github.com/KurobaneShin/akashi/internal/filelock	1.009s
ok  	github.com/KurobaneShin/akashi/internal/ingest	1.332s
ok  	github.com/KurobaneShin/akashi/internal/shellread	1.030s
ok  	github.com/KurobaneShin/akashi/internal/spool	1.009s
ok  	github.com/KurobaneShin/akashi/internal/store	1.040s
ok  	github.com/KurobaneShin/akashi/tools/nocomment	1.010s
No vulnerabilities found.
real	0m8.449s
exit 0
```

`GOOS=windows` and `GOOS=darwin golangci-lint run ./...`: 0 issues each (at 0e4c8dd).

## CI (PR #1, run 48129032140, head 4069a6c)

lint (vet, build and golangci-lint for linux, windows, darwin; nocomment; govulncheck): success. `go test -race ./...`: ubuntu success, windows success, macos success on rerun. The first macOS attempt never got a runner (no steps, no runner name) and was cancelled at 15 min, as in brief 0001. The run before it (0e4c8dd) failed on Windows: test binary without `.exe`, `\repo\sub` not seen as absolute after `cd`, and an unquoted Windows path in a gate command; fixed in 415383e.

## Hook latency

`go test -run '^$' -bench HookProcess -benchtime 1000x ./cmd/akashi`, whole process spawn to exit, warm page cache, WSL2, Ryzen 9 9950X3D. Three runs after D14 (shell parser linked in):

| Case | p95 (ms) | p50 (ms), first run |
|---|---|---|
| fixture (761 B) | 2.28–3.85 | 1.97 |
| Read 256 KiB file | 3.31–4.68 | 2.81 |
| Read 4 MiB file | 5.09–8.19 | 5.53 |
| Stop (starts background ingest) | 2.57–4.73 | 3.10 |

Target < 20 ms: met. The 4 MiB case costs about 2.7 ms more than 256 KiB at p50, which matches one SHA-256 pass over 4 MiB plus the read; on a cold page cache it will be slower (not measured). The Stop benchmark waits until all 1000 background ingests have written their log line before cleanup. `shellread.Analyze` over the 5,377-command sample: p50 4 µs, p99 161 µs, max 900 µs.

## Adversarial gate time

`go test -count=1 ./internal/adversarial`, 3 runs: 1.565–1.594 s with `-race`, 0.136–0.137 s without. Target < 10 s: met.

## Gate tests per decision, with the mutation that fails each

| Decision | Test | Mutations that made the gate fail |
|---|---|---|
| D11 | `TestOnlyAllowlistedMCPServersStayLocal` (`qmd` allowlisted; no allowlist; `qmd_evil`; `evil__qmd`; `mcp__qmd`; `mcp__qmd__`; `qmd__evil__query`) | allowlist ignored (all local); allowlist ignored (all external) |
| D12 | `TestReadSetHashesWhatTheAgentReadNotWhatChangedLater` (read then edited before ingest keeps the read hash; file changed between Pre and Post is NULL) | no mtime bound; no hash in the hook |
| D13 | `TestEventWithoutToolUseIDNeverReachesTheReadSet` | `tool_use_id` check removed |
| D14 | `TestBashReadsEnterTheReadSetOrMarkTheSessionIncomplete` (safe `cd && sed -n | head && rg dir`; 7 refused commands at Pre only and at Post only; flag sticky after later safe reads) | incomplete ignored at Pre; at Post; flag not sticky; hook does not hash Bash files; failed `cd` ignored; unknown command accepted |

All 12 mutations failed the gate; each file was restored from HEAD after its run. `TestReadSetRecordsWhatTheAgentReadAtTheCommit` now expects the Bash `cat` in the read set. Stop and lock end to end: `cmd/akashi/stop_test.go` (built binary; lock held → "another akashi ingest is running"; released → event ingested, Stop not spooled).

## Bash sample (D14)

`/tmp/claude-1000/s/455330771929/scratchpad/bash_cmds.txt`, 5,377 commands, cwd `/repo`: 1,725 complete (32%), 3,652 incomplete (68%), measured before the `..`, `cd`-in-`||` and unguarded-`cd` rules (which only add refusals). Top refusals: `python3` 753, non-literal word 616, parse error 500 (mostly the sample's own truncation at the first escaped quote), environment assignment 388, `git` 382, `timeout` 239, unsupported construct 144, `sed` flags (mostly `-i`) 109, `go` 58, stdin filter misuse 58. About 10 real commands, with paths rewritten to `/repo`, are in the `shellread` table tests.

## Decisions

- Ingest keeps the PreToolUse − 2 s mtime bound on top of D12, using the mtime the hook saw: a file edited just before or during the read stays NULL.
- Stop does not spool its own event (it has no `tool_use_id` and would be counted as rejected).
- A busy lock makes the new ingest exit 0, no queue and no wait; its events go in with the next Stop or a manual run.
- Background ingest output goes to `$AKASHI_HOME/ingest.log`, not rotated.
- Stdin-only filters (`wc`, `cut`, `sort`, `uniq`, `tr`) without file operands, `echo`, output redirects and literal here-documents are accepted: they read no file. Not in the brief's list; needed for real pipelines like `grep ... | head | cut -c1-200`.
- `rg`/`grep` flags come from explicit tables; any unknown flag is incomplete, because an unknown flag that takes a value would shift the pattern into the path list.
- Hardening beyond the brief, from security review: a relative path after a `cd` whose failure is not guarded by `&&` is incomplete; a `cd` inside `||` is incomplete; a read operand with `..` is incomplete (kernel resolves `link/..` through the symlink); `~` after `=` or `:` is refused.
- `shellread` was built by a delegate in its own worktree and cherry-picked (no merge commit); I reviewed it and added the `cd`, `..` and Windows-path fixes.

## Left out, and why

- Windows Bash paths: `shellread` accepts slash-absolute paths, but MSYS paths (`/c/Users/...`) are not mapped to `C:\`; such reads get a NULL hash. Not exercised by the author.
- `rg` reads `.gitignore` and its config implicitly; those files are not in the read set.
- The "file changed while hashing" branch has no deterministic test (it needs a write between two `stat` calls).
- No Bash case in the hook benchmark; parser cost is measured separately (p99 161 µs).
- No independent review of `capture`, `ingest`, `filelock` and `cmd/akashi` changes beyond the automated security hook; the main session reviews before marking the PR ready.

## Open questions

1. A Bash `curl`, `gh` or `wget` fetches external content but only marks the read set incomplete, not `writer_trust=external`. Should known network commands quarantine the session (D7)?
2. 68% of real commands are refused, mostly `python3`, `git` and `timeout`. Should `timeout <n> <safe command>` and read-only `git` (`log`, `show`, `diff`) join the subset in milestone 2, or wait for shadow data (milestone 7)?
3. Same `session_id` in two projects keeps the first `project` (from brief 0002, still open).

