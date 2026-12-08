# 0028. `[mcp] no_file_content`: servers whose tools show no file content

Date: 2026-12-08
Status: Accepted

Amends [0019](0019-every-tool-classified.md).

## Context

Every MCP tool marked the read set incomplete, even on allowlisted local servers, because qmd, graphify and ai-memory return file content without a path the core can check. Some local servers never show file content: hiraishin's tools return quotas and job states.

## Decision

- `$AKASHI_HOME/config.toml` takes `[mcp] no_file_content = ["hiraishin"]`. A tool of a listed server shows no file content: no read set row, not incomplete.
- A server that is not listed keeps the default: incomplete, reason `mcp server <name> may show file content`.
- The list is independent of `[mcp] local` ([0015](0015-mcp-trust-allowlist.md)): `local` decides writer trust, `no_file_content` decides completeness.

## Consequences

- The user vouches for each listed server; listing a server that does return file content makes sessions look complete when they are not.
- An older binary rejects the new key (unknown keys fail config loading), so the key goes into the config only after this build is installed.
