# 0025. Each event records why it leaves the read set incomplete; schema v2 migrates v1

Date: 2026-12-08
Status: Accepted

Amends [0019](0019-every-tool-classified.md).

## Context

On the first real database (10 sessions, about 1 h 20 min of use), 9 sessions were `read_set_incomplete` and nothing recorded why, so the next rule to add could not be chosen from data. That database also had main's schema v1, while the milestone 2 branch had edited v1 in place; installing it would have left the database without `claim_text` and `recall_log`.

## Decision

- `events.incomplete_reason` is `''` when the event keeps the read set complete, else a short stable category: `unclassified tool <name>`, `mcp server <name> may show file content`, `bash: <parser reason>` (for example `bash: unsupported command python3`), `bash: PostToolUse without PreToolUse`, `repl: code may read outside tool calls: <match>`, `recall served an unverifiable claim`.
- `sessions.read_set_incomplete` stays as the summary flag. `akashi ingest` prints the five most frequent reasons of the run.
- Schema changes now go through `pragma user_version` migrations. v2 adds `incomplete_reason`, allows `agent = 'grok'` (rebuilding `sessions` with foreign keys off, then `foreign_key_check`), keeps every capture row, and marks every event of a v1 session that was already incomplete with `incomplete before schema v2`. From main's v1 it also replaces the old, empty claims tables; if they hold rows it refuses and leaves the file untouched.

## Consequences

- Priorities come from `select incomplete_reason, count(*) from events group by 1`.
- A v1 database is never edited in place again; the next change is v3.
