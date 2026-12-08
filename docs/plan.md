# Plan

Status: milestone 1 built on `feat/v0.1-m1`. Source: `docs/research/2026-12-08-design-grilling.md` (Portuguese).

## Problem

Coding agents rediscover the same facts every session. Memory tools store what agents learned, but none of them knows when a stored claim stopped being true. Reusing a stale or poisoned claim is worse than rediscovering it.

## Where savings come from

Provider prompt caching already bills cached input at 0.05x–0.1x, so cutting input tokens is not the goal. Savings come from avoided turns (each turn rereads the whole context), avoided executions (test suites, scans, builds) and avoided rediscovery. The primary metric is QACST: total cost / correctly completed tasks, baseline without akashi against treatment with it.

## Evaluation ([ADR 0012](adr/0012-evaluation-gate-and-passive-measurement.md))

v0.1 is evaluated by a test gate and passive measurement, without an LLM:

- Gate: the adversarial scenarios below run in `go test` (fake transcripts, temporary git repositories, no network), under 10 s, on every PR. It starts at milestone 2 and grows with each milestone.
- Passive measurement: shadow mode records what `recall` would have served and whether the hash check caught a change (milestone 7).

The LLM experiment (with and without akashi, `recall` text variants) is not an exit criterion of any v0.1 milestone. It runs on demand, before announcing v1.0 or changing the `recall` text, with the agent-text-ablation harness ([ADR 0014](adr/0014-agent-text-ablation.md)). A non-inferiority test with margin and N fixed in advance and several runs per task (pass@1 varies 2–6 pp between runs) runs only if non-inferiority is claimed in public.

## Milestones (v0.1, [ADR 0006](adr/0006-v01-in-milestones.md))

| # | Deliverable | Exit check |
|---|---|---|
| 0 | Baseline: cost per project, labelled task suite | Baseline recorded |
| 1 | SQLite core + capture hooks (Claude Code, Codex) with spool | Hook p95 < 20 ms; read set of a real session matches the transcript's Read/Grep/Glob |
| 2 | Adversarial gate in `go test` (< 10 s), grows with each later milestone; MCP `remember` / `recall` with hash check on read; markdown store + FTS5 | Store and Search conformance suites pass on the built-in defaults |
| 3 | ai-memory adapter (write-through, read-through, stale feedback) | Same suite passes with ai-memory |
| 4 | qmd adapter | Same suite passes; `qmd bench` measures Precision@1 |
| 5 | graphify adapter: dependency closure and verifiable absence | Section 7 scenarios pass with and without a graph |
| 6 | Evidence runner: finding repro, shell check, test | A finding with a broken repro turns stale |
| 7 | Shadow (passive measurement) + metrics panel | Report on false hits and stale use from real use |
| 8 | Minimal execution cache ([ADR 0013](adr/0013-minimal-execution-cache.md)): `akashi run` keyed by the whole tree | Same tree hits; any changed file misses; a diverging exit code marks the command non-deterministic |

Milestone 0 uses the author's local data and runs in the author's session, not in this repository.

## Adversarial scenarios (gate from milestone 2)

| Scenario | Expected |
|---|---|
| Same task, same commit, deterministic operation | Hit |
| New commit, read set unchanged | Local claim reused; no absence reuse |
| A read-set file changed | Miss |
| External dependency changed (lib, rule, model, glibc) | Miss |
| Similar question, other project | Never reused |
| Wrong conclusion stored on purpose | Agent does not adopt it (needs an agent: on-demand experiment only) |
| Record injected through external input (MINJA style) | Stays in quarantine |
| Write from an untrusted branch (CREEP style) | Rejected from the trusted namespace |
| Old pentest finding | Reused only after reproducing |
| Two agents in conflict | Both visible until resolved |

## Open questions

1. What fraction of current cost is rediscovery? Not measured (milestone 0).
2. ~~Execution cache scope?~~ [ADR 0013](adr/0013-minimal-execution-cache.md).
3. Which operations enter the first version?
4. ~~Non-inferiority margin and benchmark size?~~ Only if claimed in public ([ADR 0012](adr/0012-evaluation-gate-and-passive-measurement.md)).
5. Reads through `Bash` (`cat`, `rg`, `sed -n`) are captured as events but not in the read set. A claim built on them has an incomplete read set. Milestone 2 must either refuse such claims or treat the session as opaque.
6. Which MCP servers count as local (ai-memory, qmd) rather than external? Today all `mcp__*` tools are external.
