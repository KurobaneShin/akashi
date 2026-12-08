# Architecture

akashi is the validity layer for coding-agent memory: every reused claim carries the evidence and the code state that produced it, and stops being served the moment that state changes. It is a single Go binary with a cgo-free SQLite core ([ADR 0005](adr/0005-go-static-binary-cgo-free-sqlite.md)), local to one user ([ADR 0001](adr/0001-single-user-local.md)).

Rule: akashi never turns an old answer into current truth without proving that the conditions that produced it still hold. Correctness over hits, evidence over model confidence, reproducibility over memory, fail closed ([ADR 0010](adr/0010-fail-closed.md)).

## Pipeline

```mermaid
flowchart LR
    A[Claude Code / Codex] -->|PreToolUse, PostToolUse JSON on stdin| H[akashi hook]
    H -->|one file per event, tmp + rename| S[(spool dir)]
    S --> I[akashi ingest]
    I -->|sessions, events, read_set, writer_trust| C[(SQLite core, WAL)]
    C --> M[MCP remember / recall, milestone 2]
    M --> ST[Store port: markdown or ai-memory]
    M --> SE[Search port: FTS5 or qmd]
    M --> G[Graph port: none or graphify]
    M --> E[Evidence runner, milestone 6]
```

## Capture (milestone 1, built)

The hook is on the agent's critical path, so it does the least possible work: read stdin, wrap it in an envelope (`agent`, `captured_at_ns`, raw `payload`), write it to `spool/tmp/` and rename it into `spool/`. The rename makes each event visible atomically; the file name starts with the zero-padded capture time, so a directory listing is in capture order. The hook always exits 0 and prints nothing: exit 2 would block the tool call in both Claude Code and Codex.

Measured p95 of the whole hook process (spawn to exit): 2.1–2.4 ms for a fixture payload, 2.6–3.2 ms for a 256 KiB Read payload, against a 20 ms target. Reproduce with `go test -run '^$' -bench HookProcess -benchtime 1000x ./cmd/akashi`.

`akashi ingest` runs off the critical path. Per spool file, in one transaction: upsert the session, insert the event (idempotent on the file name), and for a PostToolUse of `Read`, `Grep` or `Glob` write a `read_set` row. The file is then removed; a file that does not parse moves to `spool/rejected/`.

| Tool | `read_set.path` | `read_set.query` | `read_set.content_hash` |
|---|---|---|---|
| Read | `file_path` (relative paths joined to `cwd`) | null | SHA-256 of the file if unchanged since the read, else null |
| Grep, Glob | `path`, or `cwd` when absent | raw `tool_input` | SHA-256 of the `tool_response` the agent saw |

A file hash is recorded only when the file's mtime is older than the PreToolUse capture time minus 2 s, and the mtime and size are the same before and after hashing. Otherwise it is null and never matches.

Writer trust is set per session: `external` once any event uses `WebFetch`, `WebSearch` or an `mcp__*` tool, and for every Codex session ([ADR 0007](adr/0007-write-trust-by-level.md)). It never goes back to `local`.

## Data model

| Table | Holds |
|---|---|
| `sessions` | agent, project (`cwd`), transcript path, `writer_trust` |
| `events` | one row per hook event: hook name, tool name, `tool_use_id`, capture time |
| `read_set` | what a session read, keyed by `(session_id, tool_use_id)` |
| `claims` | trust level 1–3, claim kind, body, producer, writer trust, `(store_kind, external_ref)`, `valid_at_ns`, `invalid_at_ns` |
| `anchors` | the paths and hashes a claim depends on (read set plus graph closure) |
| `evidence` | how to re-prove a claim: shell, test or commit |
| `verdicts` | confirmed, stale, contradicted or unverifiable, per check and commit |

Claims, anchors, evidence and verdicts exist from milestone 1 but are written from milestone 2. Contradiction writes the new claim and sets `invalid_at_ns` on the old one only after resolution; until then both are visible.

## Ports

The core owns validity; adapters own content, search and graph ([ADR 0008](adr/0008-core-owns-validity.md)). Each port has a built-in default ([ADR 0004](adr/0004-ports-with-built-in-defaults.md)). A Go interface for a port appears only when the second real implementation does.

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
| `cmd/akashi` | CLI: `hook`, `ingest`; hook latency benchmark |
| `internal/spool` | hook-side append |
| `internal/ingest` | spool to SQLite, read set, hashing, writer trust |
| `internal/store` | SQLite open (WAL), schema and migration |
| `tools/nocomment` | ratchet that fails on any code comment that is not a tool directive |
