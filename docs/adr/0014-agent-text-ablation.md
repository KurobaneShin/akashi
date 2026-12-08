# 0014. Text for agents is checked with the agent-text-ablation harness

Date: 2026-12-08
Status: Accepted

## Context

Two kinds of akashi text are read by agents: the repository's own `AGENTS.md`/`CLAUDE.md`, and the text that `recall` injects into an agent's context (validity labels, provenance, the "evidence, not authority" notice). The second decides how much the agent trusts a stored claim, and automation bias is the main risk: agents adopt corrupted tool output in over a third of cases even when they notice the conflict (arXiv 2609.05587). The author already has a harness for this: the `agent-text-ablation` skill, with isolation, pre-registration, blind packaging, a judge from another model family and a tally.

## Decision

Use the agent-text-ablation harness in three places:

1. `AGENTS.md` and `CLAUDE.md`: inventory their claims, enforce by lint or test what can be enforced (for example `tools/nocomment`, depguard rules), and ablate the rest before each release.
2. `recall` output format: framing variants are ablation conditions.
3. The on-demand experiment of [0012](0012-evaluation-gate-and-passive-measurement.md): reuse the harness's isolation, pre-registration, blind package, cross-family judge and tally, with tasks from real commits.

## Consequences

- The harness forces an empty MCP config (`run-replica.sh` passes `--mcp-config '{"mcpServers":{}}'`), and its isolation check voids a replica with non-empty `mcp_servers`. The "with akashi" arm needs a per-condition MCP config and an allowlist in that check before (3) can run.
- Rules that move from `AGENTS.md` into lint or tests stop costing context on every request.
