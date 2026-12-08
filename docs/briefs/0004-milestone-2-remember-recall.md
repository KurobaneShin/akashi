# Brief 0004: marco 2 (remember, recall, store markdown + FTS5)

Base: branch `feat/v0.1-m2` criada de `origin/feat/v0.1-m1` (PR #1). Se o PR #1 já tiver sido mergeado, crie de `origin/main`.

Fontes: `docs/plan.md` (marco 2), `docs/architecture.md`, ADRs 0001–0018, e `docs/research/2026-12-08-design-grilling.md` seções 3.4, 4, 4.3, 5 e 7. Leia por seção.

## Parte A: correções do code review do PR #1 (na `feat/v0.1-m1`, antes do marco 2)

Para cada item: teste de comportamento que falha antes e passa depois; commit por item; push na `feat/v0.1-m1`.

1. **(importante) DSN do SQLite** — `internal/store/store.go:21` monta `"file:" + path + "?..."` por concatenação. Path com `#` abre outro arquivo (reproduzido: `a#b/akashi.db` cria `a` no diretório pai); `%41` falha com "unable to open database file (14)". Monte com `url.URL{Scheme: "file", Path: filepath.ToSlash(path), RawQuery: ...}` e teste com `#`, `%`, `?` e espaço no caminho, inclusive caminho Windows.
2. **(importante) Tools que mostram conteúdo e não entram no read_set** — `internal/ingest/readset.go:46` devolve `nil, false, nil` para tudo fora de Read/Grep/Glob/Bash. Edit/Write (o resultado mostra conteúdo), NotebookRead e MCP local (qmd, graphify, ai-memory) leem arquivos sem marcar a sessão. Fail closed: tool desconhecida ou que mostra conteúdo sem caminho verificável marca `read_set_incomplete`; registre explicitamente as que tiverem caminho. Atualize ADR 0018 ou crie um novo.
3. **(importante) Hash de Grep/Glob/Bash-diretório sobre o JSON cru** — `readset.go:74` e `:92` hasheiam o `tool_response` inteiro, que tem campos voláteis (`durationMs` no fixture). Hash de uma projeção canônica (`filenames`, `content`, `numFiles`; para Bash, a saída) sem campos de tempo. Teste: mesma busca com `durationMs` diferente dá o mesmo hash.
4. **(menor) Ingest pulado não reprocessa** — `cmd/akashi/main.go:132`: com a trava ocupada, o ingest novo sai e eventos que chegaram depois da listagem ficam no spool até outro Stop. O dono da trava re-lista o spool e repete até uma passada sem eventos antes de soltar a trava.
5. **(menor) Chave do read_set colide** — `readset.go:99`: `cat a && ls a` grava as duas leituras com a mesma chave e a listagem sobrescreve o hash do arquivo. Inclua o tipo da leitura na chave ou preserve a entrada de arquivo.
6. **(menor) Hook sem teto de arquivos por evento** — `internal/capture/capture.go:56`: `cat f1 … f200` hasheia até 200 × 4 MiB no caminho do agente. Teto de arquivos e de bytes por evento (o resto vai NULL, fail closed) e um caso multi-arquivo no benchmark do hook; p95 continua < 20 ms.
7. **(menor, verificar) cwd do Bash** — `readset.go:83`: caminho relativo e `cd` são resolvidos pelo cwd do PostToolUse. Se o payload trouxer o cwd depois do `cd`, `cd sub && cat x` vira `sub/sub/x`. Capture um evento real de Bash com `cd` (sessão headless barata, como no brief 0001), use o cwd do PreToolUse do mesmo `tool_use_id` se for o caso, e guarde o fixture.
8. **gosec em testes** — a correção 2 do brief 0002 não foi aplicada: `.golangci.yml` ainda exclui `gosec` G204/G304/G703 por caminho em `_test.go`. Remova a exclusão e use `//nolint:gosec // <motivo>` linha a linha.

Ao terminar a Parte A: gate verde, push, atualize a descrição do PR #1 com o que mudou. Não espere o CI.

## Parte B: marco 2

### Escopo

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
