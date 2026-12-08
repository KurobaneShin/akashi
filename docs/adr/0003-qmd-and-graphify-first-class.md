# 0003. First-class integration with qmd and graphify

Date: 2026-12-08
Status: Accepted

## Context

Retrieval (qmd: BM25, vectors, rerank, local) and code structure (graphify: `graph.json` with AST-derived edges) already exist and the author uses both. What is missing in the ecosystem is the validity layer: provenance, read set, invalidation and trust per claim.

## Decision

akashi does not build semantic search or a code graph. qmd is a first-class search adapter; graphify is a first-class graph adapter (dependency closure of the read set, verifiable absence claims). Both are reached through their public interfaces (CLI, MCP, files), never by importing their code.

## Consequences

qmd only finds candidates; akashi checks validity before anything reaches an agent. A stale or missing graph degrades to file hashes and makes absence claims non-reusable ([0010](0010-fail-closed.md)). How they plug in without becoming dependencies is [0004](0004-ports-with-built-in-defaults.md).
