# Brief 0001: bootstrap akashi e marco 1 da v0.1

Fonte de verdade: `docs/research/2026-12-08-design-grilling.md` (decisões D1–D7 na seção 0, portas na 4.3, hooks na 4.4, marcos na 8, testes adversariais na 7). Leia por seção (`grep -n '^## \|^### '`), não inteiro.

## Escopo deste job

1. **Docs no formato do hiraishin** (`~/Projects/hiraishin`, leia só a estrutura de `docs/`), em inglês:
   - `docs/adr/`: um ADR por decisão D1–D7, mais ADRs para: núcleo dono da validade e adapters donos de conteúdo/busca/grafo; tipos de afirmação (local, absence, finding, hypothesis); fail closed; LLM output nunca é Nível 1.
   - `docs/architecture.md`, `docs/plan.md` (marcos 0–8 com check de saída), `docs/prior-art.md`.
   - O arquivo de pesquisa em português fica como está.
2. **Scaffold Go**: `go.mod` com módulo `github.com/KurobaneShin/akashi`, Go estável instalado; golangci-lint rígido sem backlog; ferramenta de ratchet sem comentários no padrão de `~/Projects/shinigami/tools/nocomment`; CI no GitHub Actions com lint, test, govulncheck e build para `GOOS=linux|windows|darwin`; `AGENTS.md` curto (< 10 KB somando `CLAUDE.md`, que só faz `@AGENTS.md`).
3. **Marco 1** (pule o marco 0; ele usa dados locais do autor e roda na sessão principal):
   - Núcleo SQLite (`modernc.org/sqlite`, WAL) com o esquema da seção 4 adaptado: claims, anchors, read_set, evidence, verdicts, writer_trust, valid_at/invalid_at.
   - Binário de hook de captura para Claude Code (PreToolUse/PostToolUse) e Codex que só anexa o evento num spool local; hash e ingestão rodam fora do caminho do agente (`akashi ingest`).
   - Sessão que usou WebFetch, WebSearch ou MCP externo marca `writer_trust=external` (D7).
   - TDD: teste que o read_set extraído de um transcript de fixture bate com os Read/Grep/Glob do transcript; benchmark do hook com p95 < 20 ms medido e reportado.

## Regras

- Código, identificadores, commits e docs do repo em inglês.
- Sem comentários no código (só diretivas de ferramenta). Sem atribuição de IA em commits, PRs ou código.
- Mudanças mínimas; sem abstração especulativa. Só crie interface de porta quando houver duas implementações reais (marco 2 em diante).
- Trabalhe numa branch `feat/v0.1-m1`. Nunca faça push na `main`, nunca marque PR como ready, nunca faça merge. Ao terminar, faça push da branch e abra PR em draft.
- Gate antes de reportar: `golangci-lint run ./... && go test ./... && go run ./tools/nocomment . && govulncheck ./...`.

## Relatório final

O que foi feito por item; saída real do gate; p95 do hook medido e como; o que ficou de fora e por quê; URL do PR draft.
