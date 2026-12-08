# Plan

Status: milestone 1 built on `feat/v0.1-m1`. Source: `docs/research/2026-12-08-design-grilling.md` (Portuguese).

## Problem

Coding agents rediscover the same facts every session. Memory tools store what agents learned, but none of them knows when a stored claim stopped being true. Reusing a stale or poisoned claim is worse than rediscovering it.

## Where savings come from

Provider prompt caching already bills cached input at 0.05x–0.1x, so cutting input tokens is not the goal. Savings come from avoided turns (each turn rereads the whole context), avoided executions (test suites, scans, builds) and avoided rediscovery. The primary metric is QACST: total cost / correctly completed tasks, baseline without akashi against treatment with it. Release needs a non-inferiority test with margin and N fixed in advance and several runs per task (pass@1 varies 2–6 pp between runs).

## Milestones (v0.1, [ADR 0006](adr/0006-v01-in-milestones.md))

| # | Deliverable | Exit check |
|---|---|---|
| 0 | Baseline: cost per project, labelled task suite | Baseline recorded |
| 1 | SQLite core + capture hooks (Claude Code, Codex) with spool | Hook p95 < 20 ms; read set of a real session matches the transcript's Read/Grep/Glob |
| 2 | MCP `remember` / `recall` with hash check on read; markdown store + FTS5 | Store and Search conformance suites pass on the built-in defaults |
| 3 | ai-memory adapter (write-through, read-through, stale feedback) | Same suite passes with ai-memory |
| 4 | qmd adapter | Same suite passes; `qmd bench` measures Precision@1 |
| 5 | graphify adapter: dependency closure and verifiable absence | Section 7 scenarios pass with and without a graph |
| 6 | Evidence runner: finding repro, shell check, test | A finding with a broken repro turns stale |
| 7 | Execution cache for what has no native cache | Same fingerprint hits; changed dependency misses |
| 8 | Shadow + metrics panel + adversarial tests | Report on false hits, stale use and adoption of injected errors |

Milestone 0 uses the author's local data and runs in the author's session, not in this repository.

## Adversarial scenarios (milestone 8 report, earlier where possible)

| Scenario | Expected |
|---|---|
| Same task, same commit, deterministic operation | Hit |
| New commit, read set unchanged | Local claim reused; no absence reuse |
| A read-set file changed | Miss |
| External dependency changed (lib, rule, model, glibc) | Miss |
| Similar question, other project | Never reused |
| Wrong conclusion stored on purpose | Agent does not adopt it (measure adoption rate) |
| Record injected through external input (MINJA style) | Stays in quarantine |
| Write from an untrusted branch (CREEP style) | Rejected from the trusted namespace |
| Old pentest finding | Reused only after reproducing |
| Two agents in conflict | Both visible until resolved |

## Open questions

1. What fraction of current cost is rediscovery? Not measured (milestone 0).
2. Execution cache: what to cache beyond what tools already cache (GOCACHE, `go test`, golangci-lint, Turborepo)?
3. Which operations enter the first version?
4. Non-inferiority margin and benchmark size.
5. Reads through `Bash` (`cat`, `rg`, `sed -n`) are captured as events but not in the read set. A claim built on them has an incomplete read set. Milestone 2 must either refuse such claims or treat the session as opaque.
6. Which MCP servers count as local (ai-memory, qmd) rather than external? Today all `mcp__*` tools are external.
