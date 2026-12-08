# 0013. Minimal execution cache: `akashi run` keyed by the whole tree

Date: 2026-12-08
Status: Accepted

## Context

In 546 hiraishin jobs, 5,377 Bash calls were about 68% exploration (`grep`, `rg`, `cat`, `sed`, `head`, `ls`) and about 8% checks and builds. Almost all of those checks already have a native cache: `go test` reuses a result only if the files and environment it read did not change (`go help test`), and the same holds for GOCACHE, golangci-lint and Turborepo. An execution cache that tracks read files or declared globs would duplicate them at high cost.

## Decision

- The execution cache is `akashi run -- <cmd>`.
- Key: hash of the git tree (plus a hash of the diff when the tree is dirty) + command + tool versions + an allowlist of environment variables.
- Only commands on a per-project allowlist and without a native cache are cached, for example `govulncheck` (with the vulnerability database version in the key), `tsc`, vitest, and e2e runs with declared service versions.
- The same key with a different exit code marks the command as non-deterministic and removes it from the cache.
- A cached result is Level 1 only when akashi executed the command itself ([0007](0007-write-trust-by-level.md), [0011](0011-llm-output-never-level-1.md)).
- No declared globs and no file tracking in v0.1.

## Consequences

- Any change in the tree is a miss. The main gain is sharing results across worktrees at the same commit, not reuse across commits.
- The execution cache is the last milestone (8), with the minimal scope above. Exit check: same tree hits; any changed file misses; a diverging exit code marks the command non-deterministic.
