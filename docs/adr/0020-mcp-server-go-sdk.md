# 0020. `akashi mcp`: two tools on the official Go SDK; the caller comes from `claudecode/toolUseId`

Date: 2026-12-08
Status: Accepted

## Context

Milestone 2 exposes `remember` and `recall` to agents over MCP. An MCP tool call carries no session id, but `remember` must tie a claim to the session that read the files, and `recall` must know the session to show it its own quarantined claims ([0007](0007-write-trust-by-level.md)).

Research before the design:

- `modelcontextprotocol/go-sdk` (v1.9.1): `mcp.AddTool[In, Out]` infers the input schema from the `In` struct with `google/jsonschema-go`; a field without `omitempty`/`omitzero` is required, the `jsonschema` tag is its description, and the SDK validates arguments against the schema before the handler runs. A handler that returns a Go error produces a `CallToolResult` with `isError: true`, which the model sees; only a `*jsonrpc.Error` becomes a protocol error. `req.Params.Meta` exposes the request `_meta`. Dependencies are pure Go (`jsonschema-go`, `segmentio/encoding`, `yosida95/uritemplate`, `golang.org/x/oauth2`).
- `github/github-mcp-server` uses the same SDK (v1.9.0), marks read-only tools with `ReadOnlyHint`, and returns user-level failures as tool results with `isError`, not as protocol errors.
- The MCP spec separates protocol errors (unknown tool, malformed request) from tool execution errors reported in the result with `isError: true`.
- Captured from Claude Code 2.1.339 in a headless session: `tools/call` carries `_meta: {"claudecode/toolUseId": "toolu_…"}`, equal to the `tool_use_id` of the PreToolUse hook event for `mcp__akashi__remember`, which is spooled before the call reaches the server. The server's environment has `CLAUDE_CODE_SESSION_ID`, but it is inherited by nested sessions and does not change on `/clear`, so it is not used.

## Decision

- `akashi mcp` serves stdio with `modelcontextprotocol/go-sdk`. Tools: `remember` (`claim_kind`, `text`, optional `citations`, optional `trust_level`) and `recall` (`query`, optional `limit`, `ReadOnlyHint`).
- Domain failures (wrong level, unknown kind, unknown caller, empty query) are Go errors, so the model gets `isError: true` with the message.
- The caller is the PreToolUse event whose `tool_use_id` equals `_meta["claudecode/toolUseId"]`. Before looking it up, the server runs `akashi ingest` in process under the ingest lock (waiting up to 5 s for a running ingest), so the event and the session's read set are in SQLite.
- Without that field, or when no single event matches, `remember` is refused and `recall` runs without a session: no quarantined claims, project from the server's working directory.
- The server must be registered as `akashi`. Ingest classifies `mcp__akashi__remember` and `mcp__akashi__recall` as tools that show no file content and keeps them local ([0019](0019-every-tool-classified.md)); what `recall` shows is accounted for by the server itself ([0024](0024-verification-at-read-time.md)).

## Consequences

- `claudecode/toolUseId` is undocumented. If Claude Code drops it, `remember` fails closed with a message naming the hook.
- Codex is not checked; without the field, Codex can recall but not remember.
- Each call pays an ingest pass over the spool written since the last Stop.

## Sources

- https://github.com/modelcontextprotocol/go-sdk/blob/v1.9.1/README.md
- https://github.com/modelcontextprotocol/go-sdk/blob/v1.9.1/mcp/server.go
- https://github.com/modelcontextprotocol/go-sdk/blob/v1.9.1/mcp/protocol.go
- https://github.com/google/jsonschema-go/blob/v0.4.3/jsonschema/infer.go
- https://github.com/github/github-mcp-server/blob/main/pkg/utils/result.go
- https://github.com/github/github-mcp-server/blob/main/pkg/github/issues.go
- https://github.com/github/github-mcp-server/blob/main/pkg/inventory/server_tool.go
- https://modelcontextprotocol.io/specification/2025-06-18/server/tools#error-handling
- https://github.com/nimbalyst/nimbalyst/issues/1915 (third-party log of `claudecode/toolUseId`)
