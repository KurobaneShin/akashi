# 0007. Write trust by level; external input is quarantined

Date: 2026-12-08
Status: Accepted

## Context

Whoever writes the cache defines its security. MINJA injects memory records through queries alone (98.2% success); agents adopt corrupted tool output in over a third of cases (68% for web search). CREEP (CVE-2025-36852) shows an untrusted branch poisoning a trusted cache.

## Decision

- Level 1 (deterministic artifact) is written only by the tool's own runner ([0011](0011-llm-output-never-level-1.md)).
- Level 2 (validated) is reached only by promotion: the evidence runner passes on the current commit, or a human runs `approve`. A second agent does not promote.
- Level 3 (insight) can be written by any agent.
- A session that read external input (WebFetch, WebSearch, an external MCP tool) writes with `writer_trust=external`. Its claims stay in quarantine, visible only to the same session and project, until promoted.

## Consequences

Milestone 1 records `writer_trust` per session at ingest. Two fail-closed choices follow from what hooks can see:

- Every `mcp__*` tool counts as external until an allowlist exists; the raw tool names are kept, so the policy can change later without recapture.
- Codex hosted web search does not fire hooks, so every Codex session is `external` until akashi reads the Codex transcript to prove otherwise.

The schema rejects a Level 1 claim that is tied to an agent session.
