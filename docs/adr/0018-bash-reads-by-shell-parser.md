# 0018. Reads through Bash: a safe subset by shell parser (D14)

Date: 2026-12-08
Status: Accepted

## Context

In 546 hiraishin jobs, about 68% of 5,377 Bash calls were exploration (`grep`, `cat`, `sed -n`, `head`, `ls`). Milestone 1 recorded those as events but not in the read set, so a claim built on them had an incomplete read set that looked complete.

## Decision

- `internal/shellread` parses the command with `mvdan.cc/sh/v3/syntax` and accepts a safe subset: `cat`, `head`, `tail`, `sed -n` with print-only scripts, `rg`/`grep` with literal paths and known flags, and `ls`, including in pipelines and `;`/`&&`/`||` lists. Stdin-only filters (`wc`, `cut`, `sort`, `uniq`, `tr`) without file operands, `echo`, output redirects and literal here-documents are accepted because they read no file.
- Relative paths resolve against the `cwd` of the call's PreToolUse event. Claude Code keeps the shell's directory between calls, and the PostToolUse `cwd` is the directory after the command (captured: `cd sub && cat x.txt` reports `cwd` = `…/sub`, fixture `internal/ingest/testdata/claude-bash-cd-edit`). The hook saves the PreToolUse `cwd` in `spool/bash-cwd/<sha256(session_id, tool_use_id)>` and the PostToolUse hook takes it to hash the right files; ingest reads the `cwd` stored with the PreToolUse event. A Bash PostToolUse without its PreToolUse marks the session incomplete and records no reads. `cd` with one literal argument is followed; any other `cd` makes the session incomplete. A relative path after a `cd` whose failure is not guarded by `&&` (`cd a; cat b`, `cd a || cat b`) is incomplete, because a failed `cd` leaves the old directory. A `cd` anywhere inside an `||` list is incomplete, because it may not run.
- A read operand with a `..` component is incomplete: the kernel resolves `link/..` through the symlink, the parser cannot.
- A literal file operand is hashed in the hook as for `Read` ([0016](0016-hash-reads-in-the-hook.md)). A directory searched by `rg`/`grep`, and any `ls` operand, is recorded with the SHA-256 of the tool response, as for `Grep`.
- Any other command that could read (expansion, variable, subshell, command substitution, glob, script, unknown command or flag) sets `sessions.read_set_incomplete`, which never goes back to 0.
- A claim from an incomplete session is at most Level 3 and is never served as verified (milestone 2).

## Consequences

- The hook links the shell parser; the hook p95 target (< 20 ms) still holds.
- Unknown flags of `rg` and `grep` mark the session incomplete instead of guessing: an unknown flag that takes a value would shift the pattern into the path list.
- `git`, `go`, build tools and scripts read files the parser cannot see, so sessions that run them are incomplete. That is the intended fail-closed result; how many sessions it leaves usable is measured in milestone 7.
