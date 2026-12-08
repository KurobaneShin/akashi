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

A read file is hashed in the hook, right after the read ([0016](0016-hash-reads-in-the-hook.md)). The hash is `NULL` when the file is over 4 MiB, when its mtime or size changes while being hashed, when no PreToolUse event bounds the read, or when the file's mtime is not older than the PreToolUse capture time minus a 2 s slack (coarse filesystem clocks). Editing a file after the read no longer loses its hash; a file that changed around the read never gets one.

An event without `tool_use_id` is rejected and counted ([0017](0017-reject-events-without-tool-use-id.md)). A Bash command akashi cannot prove read-only within its safe subset marks the session's read set incomplete ([0018](0018-bash-reads-by-shell-parser.md)).
