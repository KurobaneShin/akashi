# 0001. Single user, local only

Date: 2026-12-08
Status: Accepted

## Context

The first user is the author: a personal fleet of Claude Code and Codex sessions on a few machines. A team product would need tenancy, auth and a server before the core idea (a validity layer for agent memory) is proven.

## Decision

akashi serves one user. No multi-tenancy, no server, no account. One SQLite database per machine. `tenant_id` from the original schema becomes an optional machine or user tag; `project` stays mandatory.

## Consequences

Install is one binary. Sharing knowledge across machines or people is out of scope until there is real demand; if it comes, it needs a new ADR (shared store, write namespaces per trust level, see [0007](0007-write-trust-by-level.md)).
