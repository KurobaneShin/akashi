# 0017. Reject events without `tool_use_id` (D13)

Date: 2026-12-08
Status: Accepted

## Context

`read_set` is keyed by `(session_id, tool_use_id, path)`, and the PreToolUse event that bounds a read is found by `tool_use_id`. An event without it would collide with other reads of the same session or match the wrong PreToolUse. Claude Code 2.1.339 and Codex send it; older versions may not.

## Decision

`akashi ingest` rejects an event without `tool_use_id`: the spool file moves to `spool/rejected/`, nothing is recorded, and the event is counted. The ingest output reports the count: `ingested N event(s), rejected M (K without tool_use_id)`.

## Consequences

An agent version that drops `tool_use_id` produces no read set at all, and the count makes that visible instead of silently merging reads.
