# akashi

**Memory for coding agents that refuses to lie.**

akashi (証, "proof" in Japanese) is the validity layer for what coding agents remember. Every claim an agent stores carries the files it read and their hashes. Before the claim is served again, akashi checks those files. If any of them changed, the claim is not served as true, and the agent does the work again.

## Why

Coding agents such as Claude Code and Codex rediscover the same facts in every session: they reread the same files and redo the same investigations. Memory tools store what agents learned, but they do not know when a stored claim stopped being true. Reusing such a claim is worse than rediscovering it:

- **Stale.** The code changed after the claim was made. "Token validation is safe" was true at the commit the agent read, not today.
- **Poisoned.** The claim came from a session that read hostile input. Memory injection attacks such as [MINJA](https://arxiv.org/abs/2503.03704) get records into agent memory 98% of the time with queries alone.
- **Over-trusted.** Agents adopt corrupted tool output in more than a third of cases, often after noticing the conflict ([arXiv 2609.05587](https://arxiv.org/pdf/2609.05587)). Telling the model "verify this" in the prompt does not fix it.

akashi has one rule: never turn an old answer into current truth without proving that the conditions that produced it still hold. When in doubt, it fails closed: the agent redoes the work instead of trusting a guess.

## How it works

```
agent session ──hooks──▶ read set: every file the agent read, with its SHA-256 at read time
remember(claim) ───────▶ claim + anchors (the read set and any cited lines)
recall(query) ─────────▶ re-hash every anchor now ─▶ valid        served as evidence
                                                    stale        withheld
                                                    unverifiable served only as a labeled hint
```

1. **Capture.** Claude Code, Codex and Grok Build hooks record each tool call. Files read through `Read`, `Grep`, `Glob` and a safe subset of Bash (`cat`, `head`, `tail`, `sed -n`, `rg`, `grep`, `ls`, read-only `git`, also under `env` and `timeout`, parsed with a real shell parser) are hashed at read time. Any read akashi cannot account for marks the session `read_set_incomplete`, and its claims are never served as verified.
2. **Remember.** An agent stores a claim with a kind: `local` ("function X checks the token"), `absence` ("nothing else calls X"), `finding` (a reproducible bug) or `hypothesis`. Agents write only the lowest trust level. Only a test akashi ran itself, or a human approval, promotes a claim.
3. **Recall.** Every candidate is re-checked against the current files before it is returned. A claim of absence depends on the whole repository, so it is never served as verified until a code graph can prove it.
4. **Quarantine.** A session that used web search, web fetch or an MCP server not on the local allowlist is `external`. Its claims stay visible only to that session until promoted.

## What is different

| | Typical agent memory | akashi |
|---|---|---|
| What a claim depends on | What the agent cited, if anything | Everything the agent read, captured by hooks |
| When staleness is checked | On a schedule, or by asking the model | On every recall, by hash |
| "Nothing else calls X" | Reused like any other fact | Never served as verified without a code graph |
| Claims from sessions that read the web | Mixed in with the rest | Quarantined by origin |
| Store | Its own | Built-in markdown, or your existing tools through adapters (ai-memory, qmd, graphify: planned) |

akashi is not another memory. It decides whether a remembered claim still holds, and it can sit on top of the memory you already use.

## Status

v0.1 is being built in checked milestones ([plan](docs/plan.md)). akashi captures read sets and serves `remember` / `recall` over MCP, in shadow mode by default.

| Milestone | What | State |
|---|---|---|
| 1 | Capture hooks, SQLite core, read set with hashes | Done |
| 2 | `remember` / `recall` over MCP, verification on read, shadow mode, adversarial test gate | Done |
| 3–5 | Adapters: ai-memory, qmd, graphify (dependency closure, verifiable absence) | Planned |
| 6 | Evidence runner: a finding is reused only after its repro passes again | Planned |
| 7 | Shadow-mode metrics from real use | Planned |
| 8 | `akashi run`: share deterministic command results across worktrees | Planned |

Measured on milestone 1 (Ryzen 9 9950X3D, WSL2, warm cache): hook p95 2.3–3.9 ms per tool call, 5.1–8.2 ms when a `Read` hashes a 4 MiB file. The adversarial test gate runs in 1.6 s with `-race`.

Design: [architecture](docs/architecture.md), [decision records](docs/adr/README.md), [plan](docs/plan.md), [prior art](docs/prior-art.md).

## Capture what agents read

```sh
go install github.com/KurobaneShin/akashi/cmd/akashi@latest
```

Claude Code (`~/.claude/settings.json`) and Codex (`~/.codex/hooks.json`) use the same shape; use `akashi hook codex` for Codex:

```json
{
  "hooks": {
    "PreToolUse":  [{"hooks": [{"type": "command", "command": "akashi hook claude"}]}],
    "PostToolUse": [{"hooks": [{"type": "command", "command": "akashi hook claude"}]}],
    "Stop":        [{"hooks": [{"type": "command", "command": "akashi hook claude"}]}]
  }
}
```

The hook appends each tool event to `~/.akashi/spool` (override with `AKASHI_HOME`), with the SHA-256 of any file a `Read` or a safe Bash command read. On `Stop` it starts `akashi ingest` in the background, which moves the spool into `~/.akashi/akashi.db` and records each session's read set and writer trust. Its output goes to `~/.akashi/ingest.log`; `akashi ingest` also runs by hand.

MCP servers whose tools count as local input go in `~/.akashi/config.toml`; every other `mcp__*` tool quarantines the session. Servers whose tools never show file content (job queues, quotas) go in `no_file_content`, so they do not mark the read set incomplete:

```toml
[mcp]
local = ["qmd", "graphify", "ai-memory", "hiraishin"]
no_file_content = ["hiraishin"]
```

`akashi ingest` prints the five most frequent reasons that left a read set incomplete; every event keeps its reason in `events.incomplete_reason`. Grok Build, which runs the same hooks, is recognized from its payload and recorded as agent `grok`.

## Remember and recall over MCP

`akashi mcp` is an MCP server on stdio with two tools. Register it under the name `akashi`: ingest treats `mcp__akashi__*` as akashi's own tools, and any other name as an unknown MCP server that quarantines the session.

Claude Code:

```sh
claude mcp add --scope user akashi -- akashi mcp
```

Codex (`~/.codex/config.toml`):

```toml
[mcp_servers.akashi]
command = "akashi"
args = ["mcp"]
```

- `remember` stores a level 3 claim (`claim_kind`: `local`, `absence`, `finding`, `hypothesis`; `text`; optional `citations` with `path`, `start_line`, `end_line`). Its anchors are the files the session read before the call, with their hashes. It needs the capture hooks above, and it finds the calling session through the `claudecode/toolUseId` request field that Claude Code sends. A client that does not send it (Codex is not checked yet) gets `remember` refused; `recall` still works, without the caller's quarantined claims.
- `recall` searches the claims of the current repository and re-hashes every anchor before answering: `valid`, `stale` (withheld) or `unverifiable` (served as a labeled hint, with the reason).

akashi starts in shadow mode: `recall` checks and logs what it would serve in the `recall_log` table and answers with one line saying it is in shadow mode. To serve results, set in `~/.akashi/config.toml`:

```toml
mode = "serve"
```

Claims are markdown files with frontmatter in `~/.akashi/claims/`; the SQLite database indexes them (FTS5) and holds their anchors.

## Licence

MIT
