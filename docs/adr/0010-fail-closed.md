# 0010. Fail closed

Date: 2026-12-08
Status: Accepted

## Context

The fundamental rule: akashi never turns an old answer into current truth without proving that the conditions that produced it still hold. A false hit costs a wrong change; a miss costs one rerun.

## Decision

When in doubt, akashi reports a miss and the agent does the work again. Concretely:

- An unknown hash is stored as `NULL` and never matches.
- A missing or failing adapter yields a miss, never the last known value.
- A graph not built from the current commit falls back to file hashes, and absence claims become non-reusable.
- A spool event that cannot be parsed is moved to `spool/rejected/`, never half-ingested.

## Consequences

Milestone 1 hashes a file read only when the file's mtime is older than the PreToolUse capture time minus a 2 s slack (coarse filesystem clocks). If the file changed after the read, if no PreToolUse event bounds the read, or if the file changes while being hashed, the hash is `NULL`. Running `akashi ingest` late therefore loses hashes for files edited since; it never records a wrong one.
