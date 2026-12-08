# 0009. Claim kinds: local, absence, finding, hypothesis

Date: 2026-12-08
Status: Accepted

## Context

What makes a claim reusable depends on what it depends on. "Function X validates the token" depends on the files read. "Nothing else calls X" depends on the whole repository, including what the agent never read; grep does not record what it did not find. Security reviews show LLM auditors accept false guarantees and confirm false alarms.

## Decision

Every claim has one kind:

| Kind | Example | Reuse |
|---|---|---|
| `local` | "X validates the token" | When every anchor hash still matches |
| `absence` | "Nothing else calls X" | Never as a result; only verifiable through a graph from the current commit with AST-origin edges and no relevant dynamic dispatch |
| `finding` | A bug with a repro | Only after the repro runs again on the current commit |
| `hypothesis` | "Probably the JWT middleware" | Only as an unverified hint |

Negative security conclusions ("safe", "no vuln") are never reused as results; at most as "this area was reviewed at commit C by agent A with scope S", to prioritise, never to skip.

## Consequences

The schema enforces the four kinds. Lookup ([architecture](../architecture.md)) branches on kind before serving anything.
