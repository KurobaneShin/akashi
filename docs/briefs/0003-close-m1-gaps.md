# Brief 0003: fechar as lacunas do marco 1 (D11–D14)

Pré-requisito: brief 0002 entregue na branch `feat/v0.1-m1` (PR #1).

Fonte: `docs/research/2026-12-08-design-grilling.md`, seção 0, linhas D11–D14, e as "Open questions" de `docs/briefs/report.md`. Leia por seção.

## 1. Rebase

`git fetch` e rebase de `feat/v0.1-m1` em `origin/main` (agora com D11–D14 e este brief). Force-with-lease só na sua branch.

## 2. Implementação

1. **D11, allowlist de MCP:** config do usuário (siga o que `docs/architecture.md` já define para config; se não houver, `$AKASHI_HOME/config.toml`) com a lista de servidores MCP locais. Padrão vazio: todo `mcp__*` continua `external`. A decisão segue no ingest, a partir do nome cru da tool. Teste: sessão com `mcp__qmd__query` é `local` com a allowlist e `external` sem ela.
2. **D12, hash no hook:** no PostToolUse do Read, o hook calcula o SHA-256 do arquivo; teto de 4 MiB (acima: NULL); se mtime ou tamanho mudam durante o hash: NULL. O Stop hook dispara `akashi ingest` em segundo plano sem bloquear o agente, com trava para dois ingests não rodarem juntos, em Linux, macOS e Windows. Benchmark: p95 do hook com Read de 256 KiB e de 4 MiB, e p95 do Stop hook; meta < 20 ms cada. Atualize o README (config de hooks com Stop) e o ADR 0010.
3. **D13:** evento sem `tool_use_id` é rejeitado no ingest e contado; o total aparece na saída do `ingest`. Teste de comportamento.
4. **D14, leitura via Bash:** use `mvdan.cc/sh` para parsear o comando. Subconjunto aceito: `cat`, `head`, `tail`, `sed -n`, `rg`/`grep` com caminhos literais, `ls`, inclusive em pipelines; caminho relativo resolvido pelo cwd do evento; `cd` com argumento literal é seguido, qualquer outro `cd` torna a sessão incompleta. Arquivo literal: hash como no D12. Diretório em `rg`/`grep`: hash da saída, como o Grep. Qualquer outro comando que possa ler (expansão, variável, subshell, script, comando desconhecido) marca a sessão `read_set_incomplete`. Testes de tabela com casos aceitos e recusados, incluindo os comandos reais mais comuns de `/tmp/claude-1000/s/455330771929/scratchpad/bash_cmds.txt` se o arquivo existir.
5. ADRs novos para D11–D14 (inglês). Atualize `docs/plan.md` e `docs/architecture.md` só onde mudou.
6. Gate adversarial (D8): um teste por decisão acima, sem rede nem LLM. Tempo total do gate adversarial < 10 s, medido.

## Regras

As mesmas dos briefs 0001 e 0002: sem comentários, lint no nível mais estrito sem backlog, sem atribuição de IA, nunca push na `main`, não marque o PR como ready (a sessão principal faz isso depois de verificar). Faça push da branch ao terminar.

## Relatório

Acrescente ao `docs/briefs/report.md`: saída real do gate, p95 medidos (Read 256 KiB, Read 4 MiB, Stop), tempo do gate adversarial, CI do PR, o que ficou de fora e por quê.
