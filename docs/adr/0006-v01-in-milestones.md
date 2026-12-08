# 0006. v0.1 includes everything, built in checked milestones

Date: 2026-12-08
Status: Accepted

## Context

The value of akashi depends on all parts together (capture, validity check, search, graph, evidence runner, execution cache). Shipping a subset would not show whether reuse pays off; shipping everything at once is a big bang.

## Decision

v0.1 contains qmd, graphify, the evidence runner and the execution cache, built as milestones 0–8 ([plan](../plan.md)). Each milestone has an exit check that passes before the next one starts. Shadow mode (record "would have reused X" without serving it) stays on by default until milestone 8 produces data.

## Consequences

Accepted risk: more surface before knowing whether the basic case pays. Mitigation: shadow by default and exit checks per milestone.
