# 0016. Hash read files in the hook; ingest from the Stop hook (D12)

Date: 2026-12-08
Status: Accepted

Amends [0010](0010-fail-closed.md) (consequences).

## Context

Milestone 1 hashed a read file during `akashi ingest`, and only if the file had not changed since the read. Reading a file and then editing it is the common case, so most hashes came out `NULL` when ingest ran after the session.

## Decision

- On PostToolUse of `Read`, the hook stats and hashes the file (SHA-256) and stores path, hash and mtime in the spool envelope (`files`). The raw payload is unchanged.
- Files over 4 MiB get no hash. One Bash event hashes at most 32 files and 8 MiB in total; a file past either cap is recorded without a hash, so ingest stores `NULL` (amended in brief 0004: `cat f1 … f200` hashed up to 200 × 4 MiB on the agent's path). If the mtime or size changes while hashing, the hash is dropped. Ingest stores `NULL` in both cases.
- Ingest keeps the read bound: the hook's mtime must be older than the PreToolUse capture time minus 2 s, else `NULL`. Without a PreToolUse event the hash is `NULL`.
- The Stop hook (`akashi hook claude|codex` with `hook_event_name: Stop`) starts `akashi ingest` as a detached process and exits. The Stop event is not spooled.
- `akashi ingest` holds an exclusive lock on `$AKASHI_HOME/ingest.lock` (`flock` on Linux and macOS, `LockFileEx` on Windows). A second ingest that finds the lock held prints a line and exits 0. The ingest that holds the lock lists the spool again after each pass and stops only after a pass that finds no event, so events spooled while it ran are not left behind (amended in brief 0004).
- The background ingest appends its output to `$AKASHI_HOME/ingest.log`.

## Consequences

- The hook now parses the payload header and reads the file once. Measured hook p95 over three runs, with the shell parser linked in: 3.3–4.7 ms for a 256 KiB Read, 5.1–8.2 ms for a 4 MiB Read (warm page cache), 2.6–4.7 ms for Stop; the target stays < 20 ms. With the per-event caps, `cat` of 200 files of 1 MiB: p95 7.4–7.5 ms (two runs).
- The `AGENTS.md` rule "parsing and hashing belong to `akashi ingest`" changes: the hook may parse the payload header and hash the files a tool call read; trust, read set and storage stay in ingest.
- Spool events captured before this change carry no `files`; their reads get `NULL`.
- A Stop that finds an ingest running does not queue another one. Only an event spooled between the owner's last empty pass and its unlock waits for the next Stop or a manual `akashi ingest`.
- `ingest.log` grows by one line per Stop and is not rotated.
