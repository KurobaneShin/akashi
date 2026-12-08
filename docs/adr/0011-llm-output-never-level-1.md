# 0011. LLM output is never Level 1

Date: 2026-12-08
Status: Accepted

## Context

LLMs are not deterministic. An exact match on prompt, model and commit does not make a response reproducible. Declared model confidence is not validation.

## Decision

Level 1 (verified artifact) is restricted to deterministic execution: tests, build, lint, a versioned scanner, run by akashi's own runner. Everything an LLM produced starts at Level 3 and can reach Level 2 only through promotion ([0007](0007-write-trust-by-level.md)).

## Consequences

The `claims` table has a check constraint: a Level 1 claim cannot reference an agent session.
