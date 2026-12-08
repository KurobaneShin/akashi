# Architecture Decision Records

| ADR | Title | Status |
|---|---|---|
| [0001](0001-single-user-local.md) | Single user, local only (D1) | Accepted |
| [0002](0002-open-source-docs-first.md) | Open source, docs before code (D2) | Accepted |
| [0003](0003-qmd-and-graphify-first-class.md) | First-class integration with qmd and graphify (D3) | Accepted |
| [0004](0004-ports-with-built-in-defaults.md) | No hard dependency: ports with built-in defaults (D4) | Accepted |
| [0005](0005-go-static-binary-cgo-free-sqlite.md) | Go static binary with cgo-free SQLite (D5) | Accepted |
| [0006](0006-v01-in-milestones.md) | v0.1 includes everything, built in checked milestones (D6) | Accepted |
| [0007](0007-write-trust-by-level.md) | Write trust by level; external input is quarantined (D7) | Accepted |
| [0008](0008-core-owns-validity.md) | The core owns validity; adapters own content, search and graph | Accepted |
| [0009](0009-claim-kinds.md) | Claim kinds: local, absence, finding, hypothesis | Accepted |
| [0010](0010-fail-closed.md) | Fail closed | Accepted |
| [0011](0011-llm-output-never-level-1.md) | LLM output is never Level 1 | Accepted |
| [0012](0012-evaluation-gate-and-passive-measurement.md) | v0.1 evaluation is a test gate plus passive measurement (D8) | Accepted |
| [0013](0013-minimal-execution-cache.md) | Minimal execution cache: `akashi run` keyed by the whole tree (D9) | Accepted |
| [0014](0014-agent-text-ablation.md) | Text for agents is checked with the agent-text-ablation harness (D10) | Accepted |
| [0015](0015-mcp-trust-allowlist.md) | MCP trust by allowlist in the user config (D11) | Accepted |
| [0016](0016-hash-reads-in-the-hook.md) | Hash read files in the hook; ingest from the Stop hook (D12) | Accepted |
| [0017](0017-reject-events-without-tool-use-id.md) | Reject events without `tool_use_id` (D13) | Accepted |
| [0018](0018-bash-reads-by-shell-parser.md) | Reads through Bash: a safe subset by shell parser (D14) | Accepted |
| [0019](0019-every-tool-classified.md) | Every tool is classified; an unknown tool marks the read set incomplete | Accepted |
| [0020](0020-mcp-server-go-sdk.md) | `akashi mcp`: two tools on the official Go SDK; the caller comes from `claudecode/toolUseId` | Accepted |
| [0021](0021-markdown-claims-sqlite-index.md) | A claim is a markdown file; SQLite is its index | Accepted |
| [0022](0022-project-identity.md) | Project identity: normalized `origin` remote, else the repository root | Accepted |
| [0023](0023-shadow-mode-by-default.md) | Shadow mode is the default | Accepted |
| [0024](0024-verification-at-read-time.md) | Verification at read time | Accepted |
| [0025](0025-incompleteness-reason-per-event.md) | Each event records why it leaves the read set incomplete; schema v2 migrates v1 | Accepted |
| [0026](0026-containers-of-hooked-calls.md) | REPL, Poll and subagents are containers: their I/O arrives as hooked calls | Accepted |
| [0027](0027-bash-wrappers-and-read-only-git.md) | Bash: unwrap `env`, `timeout` and assignments; read-only `git` as a search | Accepted |
| [0028](0028-mcp-servers-without-file-content.md) | `[mcp] no_file_content`: servers whose tools show no file content | Accepted |
| [0029](0029-grok-build-events.md) | Grok Build events: detected by payload, mapped onto the existing classes | Accepted |
| [0030](0030-claim-completeness-up-to-remember.md) | A claim's completeness covers the events captured before its `remember` | Accepted |
