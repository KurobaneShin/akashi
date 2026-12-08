# 0027. Bash: unwrap `env`, `timeout` and assignments; read-only `git` as a search

Date: 2026-12-08
Status: Accepted

Amends [0018](0018-bash-reads-by-shell-parser.md).

## Context

In 5,377 agent Bash commands, the largest refusals after parse errors were non-literal words, environment assignments (333), `git` (347) and `timeout` (230). All three usually wrap or are commands that read nothing outside the repository the agent already works in.

## Decision

- `X=Y cmd`, `env [-i] [X=Y ...] cmd` and `timeout [-s SIG] [-k DUR] [--preserve-status] [--foreground] [-v] DURATION cmd` are unwrapped, nested in any order, and the inner command is analyzed as before. Assignment names are an allowlist (`LC_*`, `LANG`, `LANGUAGE`, `TZ`, `NO_COLOR`, `CLICOLOR`, `CLICOLOR_FORCE`, `FORCE_COLOR`, `TERM`, `COLUMNS`, `LINES`, `GREP_COLOR`, `GREP_COLORS`, and `PAGER`/`GIT_PAGER` only as `cat` or empty), values must be literal, and `cd` under a wrapper is refused.
- `git` with literal arguments, global options `-C dir`, `--no-pager` and `-c` for `color.*` or `core.quotepath` only:
  - `status`, `diff`, `log`, `show`, `grep`, `ls-files`, `rev-parse`, `blame` enter the read set as a search of the repository directory (kind `search`, hash of the canonical output, the command as query). Flags that run programs or read outside the repository (`--ext-diff`, `--textconv`, `--no-index`, `--output`, `-O`, `grep -f`, `blame --contents`, `-S`, `--ignore-revs-file`, `ls-files -X`, `--exclude-from`) are refused; long flags match by prefix, as git accepts abbreviations.
  - `add`, `commit`, `push`, `checkout`, `switch`, `restore`, `reset`, `fetch`, `pull`, `merge`, `rebase`, `cherry-pick`, `revert`, `rm`, `mv` show no file content: no read, not incomplete. `-p`, `--patch`, `-i`, `--interactive` are refused on them (they print hunks), except `-p` (prune) on `fetch`, `pull` and `push`.
  - Any other subcommand or global option marks the event incomplete.
- `git show <rev>:<path>` is recorded like the other readers, as a search. A separate immutable-revision kind was left out: in the sample, 4 of 32 such commands name a commit hash; the rest name `HEAD`, a branch or `HEAD~1`, which move.

## Consequences

- On the sample, acceptance rose from 932 (17.3%) to 1,124 (20.9%) commands (`go run ./tools/bashsample <file>`).
- Claims anchored on a git read are `unverifiable` ([0024](0024-verification-at-read-time.md)), like other searches; the session stays complete.
- Writer subcommands run repository hooks (`pre-commit`, `pre-push`) whose output can quote file content the read set does not see. This follows the brief's decision that writers read nothing; a repository with content-printing hooks weakens it.
