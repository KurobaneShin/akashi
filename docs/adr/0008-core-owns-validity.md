# 0008. The core owns validity; adapters own content, search and graph

Date: 2026-12-08
Status: Accepted

## Context

If validity lived in an adapter (for example in ai-memory's lint or in qmd's index), every adapter would need to reimplement it and a bypassing agent would see stale claims as current.

## Decision

The core, backed by its own SQLite database, always holds: claims, anchors, read set, evidence, verdicts, writer trust and `valid_at`/`invalid_at`. Adapters hold claim text, search indexes and the code graph. The link between them is `(store_kind, external_ref)`, for example `("ai-memory", "decisions/jwt.md")`.

## Consequences

A claim found by an adapter that has no record in the core is never treated as verified (it is Level 3 at most). On invalidation the core tells the adapter through its native signal (ai-memory `memory_feedback stale`, qmd archive and reindex), which reduces the damage of a bypass but does not remove it.
