# Prior art

Surveyed 2026-12-08 from public repositories, docs and papers. Nothing was installed or run.

## Memory with staleness

| Project | Idea worth copying | Limit |
|---|---|---|
| GitHub Copilot memory | `file:line` citations; the agent checks them before use and rewrites the corrected version. A/B: merge rate 83% → 90%, positive review 75% → 77%, p < 0.00001 | Closed; relies on the agent checking |
| ai-memory (MIT, Rust) | `source_files` {path, commit} (up to 16), `code_stale` lint, `trust_class`, `supersedes`, `memory_feedback` stale/wrong; markdown wiki in git + derived SQLite | Staleness found by lint, not on read; no read set; no claim kind |
| memory-stale (MIT, Python) | Symbol fingerprint via tree-sitter; follows calls up to 3 hops; stale claims leave injection; Claude Code, Codex, Antigravity hooks; MCP | Lexical search; cross-file only Python/JS/TS; 100 author-labelled cases (86%); hook ~1.1 s |
| AIDimag (MIT, npm, SQLite) | Executable evidence: shell check, test or commit; git hooks re-verify on pull/checkout/rebase | 8-case benchmark |
| stalebrain (MIT) | Verdicts CONFIRMED / STALE / CONTRADICTED / UNVERIFIABLE; claim kinds | On-demand audit of CLAUDE.md/AGENTS.md only |
| sverklo (MIT, TS) | `valid_from_sha` / `valid_until_sha`; update writes a new row | `[STALE]` by time without access |
| anchored-memory (MIT) | Symbol anchor | Python only; experimental |
| Graphiti / Zep | Bitemporal edges (`valid_at`, `invalid_at`, `created_at`); contradiction invalidates, never deletes | Graph memory, no code-state validity |

Gap none of them covers: the read set (what the agent read, not only what it cites), absence claims, closure through the code graph, deterministic execution cache, and choice of store, search and graph by adapter.

More systems: https://neoneye.github.io/agent-memory-atlas/

## Findings that shaped the design

| Finding | Source | Consequence |
|---|---|---|
| Agents adopt corrupted tool output in over 1/3 of cases (68% on web search), often noticing the conflict | arXiv 2609.05587 | "Evidence, not authority" in the prompt is not enough; untrusted writers are quarantined |
| LLM vulnerability auditors accept false static-analysis guarantees; prompt instructions did not reliably reduce deference | arXiv 2610.32876 | Negative security conclusions are never reused |
| Static similarity thresholds do not bound error; vCache learns per-embedding thresholds | arXiv 2502.03771 | Semantic similarity can suggest candidates, never serve results |
| Semantic cache poisoning: 75% poisoned hits on GPTCache at 0.8 threshold, under US$1 per attack | arXiv 2601.23088; NDSS 2026 | No shared semantic cache |
| MINJA injects memory records through queries alone (98.2%) | arXiv 2503.03704; 2608.01759 | Write trust by level ([ADR 0007](adr/0007-write-trust-by-level.md)) |
| Abstract insights transfer; raw trajectories transfer negatively | arXiv 2604.14004; 2604.27003; 2602.08316 | Store abstractions with provenance, not raw traces |
| Plan caching: −50.31% cost, −27.28% latency, 96.61% of optimal accuracy | arXiv 2506.14852 | Reuse can work, but the accuracy loss violates non-inferiority |
| CREEP (CVE-2025-36852): untrusted branch writes a remote cache a trusted branch reads | Nx, NVD | Separate write namespaces per trust level; validate on read |
| Bazel: glibc is not in the action key and poisons remote caches | jmmv.dev | Fingerprints are incomplete by default; each operation needs a hermeticity argument |
| pass@1 on SWE-Bench-Verified varies 2.2–6.0 pp between runs | arXiv 2602.07150 | Non-inferiority test with pre-registered margin and N |
| Verifying traces: store hashes of dependencies read, check they still match | Mokhov, Mitchell, Peyton Jones, JFP 2020 | Theoretical basis for the read set |

## Sources

- https://github.com/tobi/qmd
- https://blog.github.com/ai-and-ml/github-copilot/building-an-agentic-memory-system-for-github-copilot/
- https://github.com/akitaonrails/ai-memory/blob/main/docs/ARCHITECTURE.md
- https://github.com/fagnermourafeitosa/memory-stale
- https://aidimag.com/
- https://github.com/stalebrainlabs/stalebrain
- https://sverklo.com/blog/bi-temporal-memory-for-ai-agents/
- https://github.com/HT0710/anchored-memory
- https://arxiv.org/abs/2501.13956 and https://github.com/getzep/graphiti
- https://arxiv.org/abs/2502.03771
- https://arxiv.org/abs/2601.23088
- https://www.ndss-symposium.org/wp-content/uploads/2026-f2812-paper.pdf
- https://arxiv.org/abs/2503.03704
- https://arxiv.org/abs/2608.01759
- https://arxiv.org/abs/2506.14852
- https://arxiv.org/pdf/2609.05587
- https://arxiv.org/pdf/2610.32876
- https://arxiv.org/html/2604.14004
- https://arxiv.org/abs/2604.27003
- https://arxiv.org/html/2602.08316
- https://arxiv.org/abs/2602.07150
- https://www.microsoft.com/en-us/research/uploads/prod/2020/04/build-systems-jfp.pdf
- https://nx.dev/blog/cve-2025-36852-critical-cache-poisoning-vulnerability-creep
- https://nvd.nist.gov/vuln/detail/CVE-2026-71476
- https://jmmv.dev/2025/09/bazel-remote-caching.html
