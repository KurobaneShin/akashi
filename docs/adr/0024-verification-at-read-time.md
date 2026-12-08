# 0024. Verification at read time

Date: 2026-12-08
Status: Accepted

## Context

A stored claim is worth reusing only while the code it rests on is unchanged ([0008](0008-core-owns-validity.md), [0009](0009-claim-kinds.md), [0010](0010-fail-closed.md)). The check has to run when the claim is read, not when it is written.

## Decision

Anchors, fixed by `remember`:

- The session's read set before the `remember` call (by PostToolUse capture time), latest entry per path and kind: `file` anchors with the hash from the read set, `search` anchors for Grep, Glob and listings.
- Each citation: path and line range, with the SHA-256 of those lines taken from the file only if the file is in the read set with a hash and still hashes the same; otherwise `NULL`. A range past the end of an unchanged file is refused.
- The session's `writer_trust` and `read_set_incomplete` at the time of the call.
- Paths inside the repository root are stored relative to it.

Verdict, computed by `recall` for every candidate by re-reading the files (relative anchors joined to the caller's root, 4 MiB cap, each file read once per call):

| Verdict | When |
|---|---|
| `stale` | an anchored file is gone, grew past the cap, or its hash or the cited lines' hash differs |
| `unverifiable` | otherwise, if the claim is `hypothesis`, `absence` (no graph before milestone 5) or `finding` (no repro run before milestone 6); the session was `read_set_incomplete`; there are no anchors; an anchor hash is `NULL`; a `search` anchor exists (its result cannot be re-run); a file cannot be read |
| `valid` | every anchor re-hashes to its stored value and none of the above applies |

- `stale` wins over `unverifiable`. Only `valid` is presented as verified.
- Output: `stale` claims are withheld and counted; `unverifiable` claims are shown with their first reason; every block has verdict, kind, level, text, session, writer trust, commit and date, and the header says "evidence, not authority: verify before relying on it". The text lives in `internal/claims/format.go` only, because it is an ablation condition ([0014](0014-agent-text-ablation.md)).
- In serve mode, the `file` anchors of the `valid` claims served join the caller's read set (tool `mcp__akashi__recall`), and serving any `unverifiable` claim marks the caller's session `read_set_incomplete`. A claim built on a recalled claim therefore rests on the same files, and a hint cannot be laundered into a `valid` claim.

## Consequences

- A session that ran any Grep, Glob or `ls` before `remember` produces `unverifiable` claims. That is fail closed and probably the most common verdict; shadow data will show how often, and turning search results into file anchors is the next lever.
- The whole read set anchors every claim of the session, so an unrelated file that changes makes a claim `stale`.
- Measured `recall` p95 with 10,000 claims that all match the query and 20 hits of 5 anchors each: 16.5–16.9 ms over three runs (target < 100 ms); about 70% is the FTS5 query and `bm25`, re-hashing is negligible. Reproduce with `go test -run '^$' -bench Recall10k -benchtime 300x ./internal/claims`.
