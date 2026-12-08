# 0021. A claim is a markdown file; SQLite is its index

Date: 2026-12-08
Status: Accepted

## Context

The built-in Store is a markdown folder and the built-in Search is SQLite FTS5 ([0004](0004-ports-with-built-in-defaults.md), research section 4.3). The port interfaces wait for milestone 3, when the ai-memory adapter is the second implementation.

## Decision

- `remember` writes `$AKASHI_HOME/claims/<id>.md` (temporary file, then rename) and then, in one transaction, the `claims` row, its `anchors` and the FTS5 row in `claim_text` (`porter unicode61`). If the transaction fails, the file is removed.
- Frontmatter, with strings in double quotes:

```yaml
---
id: "c18ef5d7c41e6da5894a798d6"
trust_level: 3
claim_kind: local
project: "github.com/owner/repo"
commit: "<HEAD at remember time>"
session: "<session id>"
produced_by: "claude"
writer_trust: local
read_set_incomplete: false
valid_at: 2026-12-08T19:19:24.607101422Z
invalid_at: null
anchors:
  - kind: file
    path: "sub/x.txt"
    sha256: e49c81e2…
  - kind: citation
    path: "sub/x.txt"
    lines: 1-2
    sha256: e49c81e2…
---

<claim text>
```

- `path` is relative to the repository root when the file is inside it, absolute otherwise ([0024](0024-verification-at-read-time.md)). `sha256: null` is an unknown hash ([0010](0010-fail-closed.md)).
- The id is `c` + 16 hex digits of the creation time in ns + 8 random hex digits, so file names sort by time.
- `claims.store_kind` is `markdown` and `external_ref` the file name.
- `recall` reads only SQLite. The FTS5 query is the query's letters-and-digits words, each quoted, joined by `OR`, ranked by `bm25`; project, quarantine and `invalid_at` filters run in the same SQL statement, before the limit (default 5, at most 20).

## Consequences

- The markdown files are readable and versionable but nothing re-indexes them yet; editing one by hand does not change SQLite.
- Schema v1 is edited in place (no released database); a development database from before this change must be deleted.
