# 0012. v0.1 evaluation is a test gate plus passive measurement

Date: 2026-12-08
Status: Accepted

## Context

An earlier draft of this decision made an A/B experiment with an LLM (runs with and without akashi, non-inferiority test on QACST) the release gate for v0.1. Measured on the shinigami harness, a small replica costs about US$ 0.20 and 70 s. A full experiment (100 task pairs × 3 runs × 2 arms = 600 replicas) costs about US$ 120 and 12 h in series, plus the judge (about 40 s per call). A 20-replica pilot (about US$ 4, 25 min) only detects large harm. That cost does not fit every PR, and the main risks of v0.1 (stale reuse, cross-project reuse, poisoned writes) are deterministic properties that tests can check without a model.

## Decision

Evaluation in v0.1 has two parts. Neither needs an LLM.

- **Gate.** The adversarial scenarios of the plan run inside `go test`, with fake transcripts and temporary git repositories, no network and no LLM, in under 10 s, on every PR. They assert that a stale claim is never served, another project's claim is never reused, the `external` quarantine holds and an untrusted write is rejected. The gate starts at milestone 2 and grows with each milestone.
- **Passive measurement.** Shadow mode in real use records what `recall` would have served and whether the hash check caught a change. It adds no model calls.

The **experiment** (ablation with and without akashi, variants of the `recall` text) is not an exit criterion of any v0.1 milestone. It runs on demand only: before announcing v1.0, or before changing the `recall` text. A full non-inferiority test runs only if non-inferiority is claimed in public.

## Consequences

- Milestone 7 is shadow plus the metrics panel; its exit check is a report on false hits and stale use from real use. Shadow stays on by default ([0006](0006-v01-in-milestones.md)) until that report exists.
- Adoption of an injected wrong claim (plan scenario "wrong conclusion stored on purpose") needs an agent and is measured only by the on-demand experiment.
- The experiment reuses the agent-text-ablation harness ([0014](0014-agent-text-ablation.md)).
