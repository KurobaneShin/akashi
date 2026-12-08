# Brief 0004: marco 2 (remember, recall, store markdown + FTS5)

Base: branch `feat/v0.1-m2` criada de `origin/feat/v0.1-m1` (PR #1). Se o PR #1 já tiver sido mergeado, crie de `origin/main`.

Fontes: `docs/plan.md` (marco 2), `docs/architecture.md`, ADRs 0001–0018, e `docs/research/2026-12-08-design-grilling.md` seções 3.4, 4, 4.3, 5 e 7. Leia por seção.

## Escopo

1. **`akashi mcp`** (stdio) com duas tools. Antes de desenhar a interface, pesquise como `modelcontextprotocol/go-sdk` e `github/github-mcp-server` definem tools, schemas e erros, e cite no ADR.
   - `remember`: grava uma afirmação com `claim_kind` (`local`, `absence`, `finding`, `hypothesis`), texto, citações (`path` + faixa de linhas) e a sessão de origem. O read_set da sessão vira as âncoras. Agente só grava Nível 3 (D7). `writer_trust` vem da sessão (D11).
   - `recall`: busca por FTS5 e, para cada candidato, confere as âncoras **na hora da leitura**: re-hash dos arquivos do read_set e das citações. Veredito por afirmação: `valid`, `stale` (algum hash mudou ou arquivo sumiu), `unverifiable` (hash NULL, sessão `read_set_incomplete`, `absence` sem grafo, `hypothesis`). Só `valid` sai como verificada.
2. **Store embutido**: um markdown por afirmação com frontmatter (id, trust_level, claim_kind, project, commit, âncoras com hash, writer_trust, valid_at, invalid_at) e o SQLite como índice + FTS5. Sem interface de porta ainda: ela nasce no marco 3, quando o adapter ai-memory for a segunda implementação.
3. **Isolamento**: `recall` só devolve afirmações do mesmo projeto (identidade do repo: remote normalizado, senão caminho). Afirmação `external` só volta para a mesma sessão e o mesmo projeto até promoção (D7).
4. **Modo shadow por padrão** (seção 8 da pesquisa): `mode = "shadow"` no config. Em shadow, `recall` grava o que serviria e os vereditos numa tabela `recall_log` e devolve vazio com uma linha dizendo que está em shadow. `mode = "serve"` devolve o resultado.
5. **Formato do que o `recall` devolve**: curto, uma afirmação por bloco, com veredito, proveniência (sessão, commit, data, quem escreveu) e a frase "evidence, not authority: verify before relying on it". O texto fica num único lugar do código, porque será condição de ablação (D10).
6. **Gate adversarial** (D8), sem rede nem LLM, um teste por regra: arquivo do read_set mudou → `stale`, nunca `valid`; outro projeto → nunca devolvido; `external` de outra sessão → nunca devolvido; agente tentando gravar Nível 1 ou 2 → recusado; sessão `read_set_incomplete` → nunca `valid`; `absence` → nunca `valid`; shadow → nada servido. Mutação que derruba cada teste, como no brief 0003.
7. **Desempenho**: p95 do `recall` com 10.000 afirmações e 20 hits re-hasheados < 100 ms (meta do KPI de lookup). Meça e registre.
8. ADRs para as escolhas novas (formato do markdown, identidade do projeto, shadow, verificação na leitura). README: como ligar o MCP no Claude Code e no Codex.

## Regras

- As mesmas dos briefs anteriores: sem comentários, lint no nível mais estrito sem backlog, sem atribuição de IA, nunca push na `main`, nunca marque PR como ready, nunca faça merge.
- **Não espere CI.** Faça push da branch, abra PR em draft com base `feat/v0.1-m1` (ou `main`, se o #1 já estiver mergeado), anote ID e URL do run no relatório e termine.
- Gate antes de reportar: `timeout 15m bash -c 'golangci-lint run ./... && go test -race ./... && go run ./tools/nocomment . && go run golang.org/x/vuln/cmd/govulncheck@v1.10.0 ./...'`.

## Relatório

Saída real do gate, p95 do `recall`, tempo do gate adversarial, tabela teste → mutação, o que ficou de fora e por quê, URL do PR e ID do run de CI.
