# 0023. Shadow mode is the default

Date: 2026-12-08
Status: Accepted

## Context

Research section 8 keeps shadow mode on by default until there is data from real use; D8 makes passive measurement part of the v0.1 evaluation.

## Decision

- `$AKASHI_HOME/config.toml` has `mode = "shadow"` (default, also when the file is missing) or `mode = "serve"`. Any other value is a config error.
- In both modes `recall` runs the search and the read-time check, and writes one `recall_log` row per candidate (claim id, verdict, reason) or one row with no claim when nothing matched, with mode, session, project and query.
- In shadow mode `recall` answers with one line: "akashi recall is in shadow mode: nothing is served. Search the code yourself." It does not add anything to the caller's read set.
- `remember` behaves the same in both modes.

## Consequences

- Milestone 7 reads `recall_log` to measure what would have been served and how often the hash check caught a stale claim.
- The `recall` tool description says results are leads, so the shadow line does not contradict it.
