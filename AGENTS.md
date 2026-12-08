# akashi

Validity layer for coding-agent memory. Go, single binary, cgo-free SQLite.

## Docs

- `docs/plan.md`: milestones and exit checks. `docs/architecture.md`: pipeline and data model.
- `docs/adr/`: decisions; an ADR wins over other docs.
- `docs/research/2026-12-08-design-grilling.md`: original research in Portuguese. Read by section (`grep -n '^## \|^### '`), not whole.
- `docs/briefs/`: job briefs and `report.md`.
- Docs, code, identifiers and commits in English.

## Rules

- No code comments. Allowed: tool directives (`//go:`, `//nolint:<linter> // <reason>`), generated files. The why goes in names, tests, commits or ADRs. `tools/nocomment` enforces it.
- Strict lint with no backlog. Exceptions only as `//nolint:<linter> // <reason>`.
- Fail closed (ADR 0010): unknown hash is NULL, never a guess.
- The capture hook stays minimal: stdin to spool, exit 0, no stdout. It may hash the files a tool call read (ADR 0016); trust, read set and storage belong to `akashi ingest`.
- A port interface exists only with two real implementations (ADR 0004).
- No AI attribution in commits, PRs, issues or code.

## Gate

`timeout 15m bash -c 'golangci-lint run ./... && go test -race ./... && go run ./tools/nocomment . && go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...'`

CI repeats lint, vet and build for `GOOS=linux|windows|darwin`. Hook latency: `go test -run '^$' -bench HookProcess -benchtime 1000x ./cmd/akashi` (p95 must stay < 20 ms).
