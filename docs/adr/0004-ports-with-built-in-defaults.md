# 0004. No hard dependency: ports with built-in defaults

Date: 2026-12-08
Status: Accepted

## Context

The author runs ai-memory, qmd and graphify. Other users will not. Requiring any of them would make akashi a plugin of someone else's tool.

## Decision

Each external concern is a port with a built-in default that has no external dependency:

| Port | Question | Built-in default | Author's adapter |
|---|---|---|---|
| Store | Where does the claim text live? | Markdown folder with frontmatter | ai-memory (HTTP/MCP) |
| Search | Which claims are candidates? | SQLite FTS5 | qmd (CLI/MCP) |
| Graph | Who calls whom; is the graph from this commit? | None: file hashes only | graphify (`graph.json`) |
| Capture | What did the agent read and write? | Claude Code and Codex hooks | same |
| Evidence | Does the proof still pass? | Shell or test runner with timeout | same |

Rules: an adapter declares its capabilities and the core uses only those; one conformance suite per port runs against the default and every adapter; a Go interface for a port exists only once it has two real implementations (milestone 2 onwards). No ports for mem0, Zep or pgvector until someone needs them.

## Consequences

With no configuration akashi runs on markdown + FTS5 + no graph. A missing or failing adapter yields a lookup miss, never the last known value ([0010](0010-fail-closed.md)). Milestone 1 has one implementation of everything, so it has no interfaces.
