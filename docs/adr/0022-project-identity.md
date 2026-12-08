# 0022. Project identity: normalized `origin` remote, else the repository root

Date: 2026-12-08
Status: Accepted

## Context

`recall` must never return a claim from another project (D8, scenario "similar question, other project"), while worktrees and clones of one repository should share claims.

## Decision

- The project of a call is resolved from its working directory: `git rev-parse --show-toplevel` gives the root; `git config --get remote.origin.url`, normalized, is the identity. Without an `origin` remote the identity is the root path; outside git it is the directory.
- Normalization: drop scheme, user info, port, query and fragment; lower-case the host; drop a trailing `/` and `.git`; scp syntax `git@host:owner/repo` becomes `host/owner/repo`. Path case is kept.
- `remember` uses the working directory of the call's PreToolUse event; `recall` the same, or the server's working directory when the caller is unknown. The server caches the identity per directory.
- Claims are filtered by identity in the SQL that selects candidates.

## Consequences

- Only `origin` counts. A repository without `origin` but with another remote is identified by its path.
- Two checkouts with one remote share claims; their anchors are checked against the reader's own files ([0024](0024-verification-at-read-time.md)), so a checkout that differs gets `stale`, and a remote set to another project's URL gets only claims whose files hash the same in the reader's checkout.
- Each identity lookup runs git twice or three times (a few ms), once per directory per server process.
