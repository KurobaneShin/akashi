# 0002. Open source, docs before code

Date: 2026-12-08
Status: Accepted

## Context

The design has sharp edges (absence claims, untrusted writers, stale reads) that are easy to get wrong silently. The author's other tools (hiraishin) use the same layout: decisions written down before code.

## Decision

MIT licence. The repository carries `README.md`, `docs/adr/`, `docs/architecture.md`, `docs/plan.md` and `docs/prior-art.md` before the code that depends on them. Repository docs, code, identifiers and commits are in English. The original Portuguese research (`docs/research/2026-12-08-design-grilling.md`) stays as written and is the source these docs were derived from.

## Consequences

Every non-obvious rule has an ADR to point at, so code needs no comments. Changing a decision means a new or superseding ADR, not an edit in place.
