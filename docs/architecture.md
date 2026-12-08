# Architecture

akashi is the validity layer for coding-agent memory: every reused claim carries the evidence and the code state that produced it, and stops being served the moment that state changes. It is a single Go binary with a cgo-free SQLite core ([ADR 0005](adr/0005-go-static-binary-cgo-free-sqlite.md)), local to one user ([ADR 0001](adr/0001-single-user-local.md)).

Rule: akashi never turns an old answer into current truth without proving that the conditions that produced it still hold. Correctness over hits, evidence over model confidence, reproducibility over memory, fail closed ([ADR 0010](adr/0010-fail-closed.md)).

## Pipeline

```mermaid
flowchart LR
    A[Claude Code / Codex] -->|PreToolUse, PostToolUse JSON on stdin| H[akashi hook]
    H -->|one file per event + file hashes, tmp + rename| S[(spool dir)]
    A -->|Stop| H
    H -.->|detached, one at a time| I[akashi ingest]
    S --> I
    I -->|sessions, events, read_set, writer_trust| C[(SQLite core, WAL)]
    C --> M[MCP remember / recall, milestone 2]
    M --> ST[Store port: markdown or ai-memory]
    M --> SE[Search port: FTS5 or qmd]
    M --> G[Graph port: none or graphify]
    M --> E[Evidence runner, milestone 6]
```

## Capture (milestone 1, built)

The hook is on the agent's critical path, so it does the least possible work: read stdin, wrap it in an envelope (`agent`, `captured_at_ns`, `files`, raw `payload`), write it to `spool/tmp/` and rename it into `spool/`. The rename makes each event visible atomically; the file name starts with the zero-padded capture time, so a directory listing is in capture order. The hook always exits 0 and prints nothing: exit 2 would block the tool call in both Claude Code and Codex.

On PostToolUse of `Read` and `NotebookRead`, and of a `Bash` command in the safe subset ([ADR 0018](adr/0018-bash-reads-by-shell-parser.md)), the hook hashes each file the call read and puts path, SHA-256 and mtime in `files` ([ADR 0016](adr/0016-hash-reads-in-the-hook.md)). Files over 4 MiB, files past 32 or past 8 MiB in one Bash event, and files whose mtime or size changes while being hashed get no hash. On PreToolUse of `Bash` the hook saves the `cwd` in `spool/bash-cwd/`; the PostToolUse hook resolves the command's paths from it, because the PostToolUse `cwd` is the directory after the command. On `Stop` the hook starts `akashi ingest` as a detached process and spools nothing.

Measured p95 of the whole hook process (spawn to exit), warm page cache, three runs: 2.3–3.9 ms for a fixture payload, 3.3–4.7 ms for a 256 KiB Read, 5.1–8.2 ms for a 4 MiB Read, 2.6–4.7 ms for Stop, and 7.4–7.5 ms (two runs) for `cat` of 200 files of 1 MiB, against a 20 ms target. Reproduce with `go test -run '^$' -bench HookProcess -benchtime 1000x ./cmd/akashi`.

`akashi ingest` runs off the critical path, holding `$AKASHI_HOME/ingest.lock` so two ingests never run together; it lists the spool again until a pass finds no event. Per spool file, in one transaction: upsert the session, insert the event with its `cwd` (idempotent on the file name), and write the `read_set` rows or the `read_set_incomplete` flag that the tool's class sets ([ADR 0019](adr/0019-every-tool-classified.md)). The file is then removed. A file that does not parse, or an event without `tool_use_id` ([ADR 0017](adr/0017-reject-events-without-tool-use-id.md)), moves to `spool/rejected/` and is counted.

| Tool | `read_set.path` | `read_set.query` | `read_set.content_hash` |
|---|---|---|---|
| Read | `file_path` (relative paths joined to `cwd`) | null | hook's SHA-256 of the file, if bounded by the read |
| NotebookRead | `notebook_path` | null | as Read |
| Grep, Glob | `path`, or `cwd` when absent | raw `tool_input` | SHA-256 of `filenames`, `content`, `numFiles` of the `tool_response` |
| Bash, file operand of `cat`, `head`, `tail`, `sed -n`, `rg`, `grep` | operand (relative to the PreToolUse `cwd`, following literal `cd`) | null | hook's SHA-256 of the file, if bounded by the read |
| Bash, directory searched by `rg`/`grep`, `ls` operand | operand | raw `tool_input` | SHA-256 of `stdout` and `stderr` |
| Write | `file_path` | null | SHA-256 of `tool_input.content` |
| Edit | `file_path` | null | SHA-256 of `originalFile` after the replacement, or null |
| MultiEdit, NotebookEdit | the path | null | null |

`read_set.kind` is `file` (query null) or `search`, and is part of the key. Any tool not listed here, in the "shows no file content" class of ADR 0019, among the containers of [ADR 0026](adr/0026-containers-of-hooked-calls.md) (`REPL`, `Agent`, `Task`), or on a server in `[mcp] no_file_content` ([ADR 0028](adr/0028-mcp-servers-without-file-content.md)) sets `read_set_incomplete`. Read-only `git` enters as a search of the repository ([ADR 0027](adr/0027-bash-wrappers-and-read-only-git.md)). Grok Build tools are mapped onto these classes first ([ADR 0029](adr/0029-grok-build-events.md)).

A file hash is kept only when the mtime the hook saw is older than the PreToolUse capture time minus 2 s. Otherwise it is null and never matches.

Writer trust is set per session: `external` once any event uses `WebFetch`, `WebSearch` or an `mcp__*` tool whose server is not in `[mcp] local` of `$AKASHI_HOME/config.toml` ([ADR 0015](adr/0015-mcp-trust-allowlist.md)), and for every Codex session ([ADR 0007](adr/0007-write-trust-by-level.md)). A Bash command outside the safe subset, a Bash PostToolUse without its PreToolUse, or an unclassified tool sets `read_set_incomplete`, and the event records the reason. Neither flag ever goes back.

## Data model

| Table | Holds |
|---|---|
| `sessions` | agent, project (`cwd`), transcript path, `writer_trust`, `read_set_incomplete` |
| `events` | one row per hook event: hook name, tool name, `tool_use_id`, `cwd`, capture time, `incomplete_reason` ([ADR 0025](adr/0025-incompleteness-reason-per-event.md)) |
| `read_set` | what a session read, keyed by `(session_id, tool_use_id, path, kind)` |
| `claims` | project identity, session, trust level 1–3, claim kind, body, producer, writer trust, and `read_set_incomplete` over the events captured before `remember` ([ADR 0030](adr/0030-claim-completeness-up-to-remember.md)), commit, `(store_kind, external_ref)`, `valid_at_ns`, `invalid_at_ns` |
| `anchors` | what a claim depends on: `file`, `search` or `citation` (with line range), path (relative to the repository root when inside it), hash |
| `claim_text` | FTS5 index of claim bodies (`porter unicode61`) |
| `recall_log` | every `recall`: mode, session, project, query, and per candidate its verdict and reason |
| `evidence` | how to re-prove a claim: shell, test or commit |
| `verdicts` | confirmed, stale, contradicted or unverifiable, per check and commit |

Claims and anchors are written from milestone 2; evidence and verdicts from milestone 6. Contradiction writes the new claim and sets `invalid_at_ns` on the old one only after resolution; until then both are visible.

## Ports

The core owns validity; adapters own content, search and graph ([ADR 0008](adr/0008-core-owns-validity.md)). Each port has a built-in default ([ADR 0004](adr/0004-ports-with-built-in-defaults.md)). A Go interface for a port appears only when the second real implementation does.

## Remember and recall (milestone 2, built)

`akashi mcp` serves `remember` and `recall` on stdio ([ADR 0020](adr/0020-mcp-server-go-sdk.md)). Each call takes the caller from `_meta["claudecode/toolUseId"]`: the server runs an ingest pass under the lock and looks up that PreToolUse event, which gives session, `cwd` and the read set so far.

- `remember` refuses levels 1 and 2, resolves the project ([ADR 0022](adr/0022-project-identity.md)), takes the read set before the call plus cited lines as anchors, writes `claims/<id>.md` and indexes it ([ADR 0021](adr/0021-markdown-claims-sqlite-index.md)).
- `recall` selects candidates with FTS5 inside the project, without other sessions' `external` claims, re-hashes every anchor against the caller's checkout and gives each claim `valid`, `stale` or `unverifiable` ([ADR 0024](adr/0024-verification-at-read-time.md)). It logs to `recall_log`; in shadow mode, the default, it serves nothing ([ADR 0023](adr/0023-shadow-mode-by-default.md)). In serve mode, stale claims are withheld, and the files of served valid claims join the caller's read set.

Measured `recall` p95 with 10,000 matching claims and 20 hits re-hashed: 16.5–16.9 ms (target < 100 ms).

## Lookup (milestone 2 onwards)

```mermaid
flowchart TD
  A[Agent asks] --> B[Fingerprint: operation, version, env hashes]
  B --> C{Deterministic execution with same fingerprint?}
  C -- yes --> D{Trusted writer and intact artifact?}
  D -- yes --> E[Return Level 1 artifact]
  D -- no --> X[Run]
  C -- no --> F{Claim with read set still valid?}
  F -- no --> X
  F -- yes --> G{claim_kind}
  G -- finding --> H[Run repro on current commit]
  H -- reproduces --> I[Serve as evidence + provenance]
  H -- does not --> X
  G -- local --> I
  G -- absence / hypothesis --> J[Hint only, size-limited]
  J --> X
  I --> K[Agent decides]
  X --> L[Record with read set and writer trust]
```

## Layout

| Path | Contents |
|---|---|
| `cmd/akashi` | CLI: `hook`, `ingest`, `mcp`, background ingest on Stop; hook latency benchmark |
| `internal/spool` | hook-side append |
| `internal/capture` | hook-side payload header and file hashing |
| `internal/shellread` | which files a Bash command reads, or why that is unknown |
| `internal/config` | `$AKASHI_HOME/config.toml` |
| `internal/filelock` | ingest lock (`flock`, `LockFileEx`) |
| `internal/ingest` | spool to SQLite, read set, writer trust |
| `internal/project` | project identity from the `origin` remote or the repository root |
| `internal/claims` | remember, recall, read-time verification, markdown claims, the `recall` text |
| `internal/mcpserver` | MCP tools over `internal/claims`, caller lookup, inline ingest |
| `internal/adversarial` | adversarial gate (test-only) |
| `internal/store` | SQLite open (WAL), schema and migration |
| `tools/nocomment` | ratchet that fails on any code comment that is not a tool directive |
