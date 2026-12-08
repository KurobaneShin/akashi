# Brief 0002: decisões D8–D10 e correções de lint

Pré-requisito: brief 0001 entregue (marco 1 na branch `feat/v0.1-m1`, PR em draft).

Fonte: `docs/research/2026-12-08-design-grilling.md`, seção 0 (D8, D9, D10) e seção 8 (marcos). Leia por seção.

## 1. Rebase

Rebase de `feat/v0.1-m1` em `origin/main` (que agora tem D8–D10 e este brief). Sem force push em `main`; force-with-lease só na sua branch.

## 2. Docs

- ADRs novos para D8, D9 e D10 (inglês, mesmo formato dos ADRs existentes).
- `docs/plan.md`: marco 7 = shadow (medição passiva) + painel; marco 8 = cache de execução mínimo (D9); o gate adversarial cresce a cada marco a partir do marco 2. O experimento com LLM não é critério de nenhum marco da v0.1.

## 3. Lint e gate (regra do autor: lint no nível mais estrito, sem backlog)

1. `depguard`: o pacote do núcleo não importa nenhum adapter; um adapter não importa outro. Crie as regras para os pacotes que já existem e uma para `internal/adapter/**` mesmo que ainda vazio.
2. Remova a exclusão por caminho de `gosec` (G204, G304, G703) em `_test.go`; use `//nolint:gosec // <motivo>` na linha, para o `nolintlint` exigir a explicação.
3. `go test -race ./...` no CI e no gate local.
4. Gate do `AGENTS.md` igual ao do CI: `timeout 15m bash -c 'golangci-lint run ./... && go test -race ./... && go run ./tools/nocomment . && go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...'`.
5. Fixe `version:` na `golangci-lint-action` com a mesma versão usada localmente.

## 4. Gate adversarial

Testes de comportamento, no `go test`, sem rede nem LLM, para os cenários da seção 7 que o marco 1 já permite (ex.: sessão com WebFetch/WebSearch/MCP externo grava `writer_trust=external`; read_set de transcript de fixture). Meça e reporte o tempo total do pacote; meta < 10 s.

## Regras

As mesmas do brief 0001 (sem comentários, sem atribuição de IA, nunca push na `main`, PR continua draft).

## Relatório final

Saída real do gate, tempo do gate adversarial, diff do `.golangci.yml`, o que ficou de fora e por quê.
