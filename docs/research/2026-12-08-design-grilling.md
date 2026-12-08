# Intelligence Cache: design e riscos

Status: rascunho para grilling. Fonte: proposta original (métricas QACST, 3 níveis de confiança, fingerprint, 4 fases, modo shadow) + pesquisa web de 2026-12-08. Números marcados "ilustrativo" não são medidas.

## 0. Decisões tomadas

| # | Decisão | Data |
| --- | --- | --- |
| D1 | Usuário inicial: só o autor (frota pessoal de Claude Code e Codex). Sem multi-tenant. | 2026-12-08 |
| D2 | Open source, no mesmo formato do hiraishin: MIT, README + docs/adr + architecture + plan + prior-art antes de código. | 2026-12-08 |
| D3 | Integração de primeira classe com qmd (busca) e graphify (grafo de código). | 2026-12-08 |
| D4 | Sem dependência de ai-memory, qmd ou graphify. Portas com padrão embutido; o autor usa os três via adapters (seção 4.3). Store próprio não é construído além do markdown embutido. | 2026-12-08 |
| D5 | Núcleo, hooks e adapters em Go: binário estático, cross-compile Linux/Windows/macOS, SQLite sem cgo (modernc.org/sqlite). Motivo: hook de captura com p95 < 20 ms (seção 4.4). | 2026-12-08 |
| D6 | v0.1 inclui tudo (qmd, graphify, evidence runner, cache de execução), em marcos com check (seção 8). | 2026-12-08 |
| D7 | Escrita por nível: Nível 1 só do runner da ferramenta; Nível 2 só por promoção (evidence runner passa no commit atual ou `approve` humano); Nível 3 qualquer agente. Sessão que leu input externo grava com `writer_trust=external`, em quarentena (mesma sessão e projeto) até promoção. Segundo agente não promove. | 2026-12-08 |
| D8 | Avaliação na v0.1 = gate + medição passiva. **Gate**: testes adversariais da seção 7 dentro do `go test` (transcripts falsos, repos git temporários), sem LLM, meta < 10 s, em toda PR: stale nunca servido, outro projeto nunca reutilizado, quarentena `external` respeitada, escrita não confiável rejeitada. **Medição passiva**: modo shadow no uso real registra o que o `recall` teria servido e se a checagem de hash pegou; custo extra zero. **Experimento** (ablação com e sem akashi, variantes do texto do `recall`) fica fora dos critérios da v0.1 e roda só sob demanda, antes de anunciar a v1.0 ou de mudar o texto do `recall`; piloto de 20 réplicas (~US$ 4, ~25 min pelo custo medido no shinigami) só pega estrago grande; teste de não inferioridade completo só se for afirmado em público. Revisa a versão anterior desta decisão, que chamava o experimento de gate. | 2026-12-08 |
| D9 | Cache de execução = `akashi run -- <cmd>`. Chave: hash da árvore git (mais hash do diff se a árvore estiver suja) + comando + versões das ferramentas + allowlist de env. Só comandos numa allowlist por projeto e sem cache nativo (`govulncheck` com versão do banco de vulnerabilidades na chave, `tsc`, vitest, e2e com versões de serviço declaradas). Mesma chave com exit code diferente marca o comando como não determinístico e o tira do cache. Nível 1 só do que o akashi executou (D7). Ganho principal: compartilhar resultado entre worktrees no mesmo commit. Sem globs declarados nem rastreio de arquivos na v0.1. Evidência: 5.377 chamadas Bash em 546 jobs do hiraishin, ~68% exploração (grep/rg/cat/sed/head/ls), ~8% checks e builds, quase todos com cache nativo (`go help test` já reusa resultado só se arquivos e env lidos não mudaram). Por isso o cache de execução vira o último marco, com escopo mínimo. | 2026-12-08 |
| D10 | Usar a skill `agent-text-ablation` (`~/.claude/skills/agent-text-ablation`) em três frentes. (1) `AGENTS.md`/`CLAUDE.md` do akashi: inventário de afirmações, impor por lint/teste o que der (ex.: `tools/nocomment`), ablação do resto antes de cada release. (2) Texto que o akashi injeta no contexto do agente (formato do `recall`: rótulos de validade, proveniência, aviso de "evidência, não autoridade"): é texto para agente e decide o automation bias; variantes de enquadramento são condições de ablação. (3) Experimento sob demanda de D8 (fora da v0.1): reaproveitar isolamento, pré-registro, pacote cego, juiz de outra família e tally do harness, com as mesmas tarefas de commits reais. Pendência: o harness hoje força MCP vazio (`run-replica.sh` usa `--mcp-config '{"mcpServers":{}}'`) e `ablation.py isolation` anula réplica com `mcp_servers` não vazio; a condição "com akashi" precisa de MCP por condição com allowlist na checagem de isolamento. Custo estimado de D8 v0.1 pelo custo medido no shinigami (~US$ 0,20 e ~70 s por réplica pequena): 100 pares × 3 runs × 2 braços = 600 réplicas ≈ US$ 120 e ~12 h em série, mais o juiz (~40 s por chamada). | 2026-12-08 |
| D11 | Confiança de MCP por allowlist no config, padrão `external`. O autor marca `qmd`, `graphify` e `ai-memory` como locais. Risco aceito: o ai-memory guarda observações de sessões que leram a web; injeção pode entrar por ali. Sem a allowlist, quase toda sessão do autor fica em quarentena e o shadow não tem dados. | 2026-12-08 |
| D12 | Hash do arquivo lido calculado no PostToolUse do Read, dentro do hook, com teto de 4 MiB (acima: NULL); se mtime ou tamanho mudam durante o hash: NULL. `akashi ingest` roda em segundo plano a partir do Stop hook. Motivo: ler e depois editar é o caso comum, e o hash no ingest dava NULL nesse caso. p95 do hook continua < 20 ms. | 2026-12-08 |
| D13 | Evento sem `tool_use_id` é rejeitado no ingest e contado (fail closed). | 2026-12-08 |
| D14 | Leitura via Bash: parser de shell (`mvdan.cc/sh`) aceita um subconjunto seguro (`cat`, `head`, `tail`, `sed -n`, `rg`/`grep` com caminhos literais, `ls`), que entra no read_set. Qualquer outro comando que possa ler marca a sessão `read_set_incomplete`; afirmação dessa sessão fica no máximo no Nível 3 e nunca é servida como verificada. Evidência: ~68% das chamadas Bash em 546 jobs do hiraishin eram exploração desse tipo. | 2026-12-08 |

Consequência de D1–D3: o produto não é um "cache com memória". Recuperação (qmd), estrutura (graphify) e memória (ai-memory, mem0, Zep) já existem. O que falta no ecossistema é a **camada de validade**: proveniência, read_set, invalidação e nível de confiança por afirmação. Posicionamento proposto: "a camada de invalidação que falta às memórias de agentes".

## 1. Regra fundamental

> O Intelligence Cache nunca transforma uma resposta antiga em verdade atual sem comprovar que as condições que a produziram continuam válidas.

Objetivo: maximizar trabalho útil reutilizado sem perda de qualidade. Hit rate não é meta.

Regras inegociáveis:

1. Correctness over cache hits.
2. Evidence over model confidence: confiança declarada pelo LLM não é validação.
3. Reproducibility over memory: todo resultado reutilizável tem proveniência e condições verificáveis.
4. Fail closed: na dúvida, executa de novo.

## 2. O que a pesquisa muda na proposta

| Achado | Evidência | Consequência no design |
| --- | --- | --- |
| Prompt caching do provedor já cobra leitura a 0,05x (Opus/Sonnet 5.5) ou 0,1x do input base; escrita 1,25x (5 min) ou 2x (1 h). | Docs Anthropic | Meta "input tokens/task −25%" mede a coisa errada. Token já em cache custa quase nada. A economia real é **turnos evitados**, **ferramentas evitadas** e **redescoberta evitada**. O custo do QACST tem de separar input sem cache, escrita e leitura. |
| Agentes adotam saída corrompida de ferramenta em mais de 1/3 dos casos (68% em web search); muitas vezes percebem o conflito e repassam o erro mesmo assim. | arXiv 2609.05587 | "Cache retorna evidência, não autoridade" via texto no prompt **não basta**. Automation bias é o risco nº 1. |
| Auditores LLM de vulnerabilidade aceitam garantias falsas de análise estática e conferem falsos alarmes (assimetria). Instrução no prompt não reduziu a deferência de forma confiável; separar a verificação num passo próprio ajudou. Evidência verdadeira melhorou pouco a precisão (+0,02, dado de espelho não confirmado). | arXiv 2610.32876 | Para segurança: **nunca reutilizar conclusão negativa** ("seguro", "não há bug"). Só reutilizar achado positivo reproduzível, e reproduzir antes de usar. |
| Threshold estático de similaridade não limita a taxa de erro. vCache aprende threshold por embedding e limita o erro: até 12,5x mais hits e 26x menos erros que baselines. | arXiv 2502.03771 (ICLR 2026) | Se houver fase semântica, threshold fixo (LangCache default 0,85) não serve para resultado; serve no máximo para sugerir candidato. |
| Distribuições de similaridade de hits certos e errados se sobrepõem muito. Krites verifica a "zona cinzenta" com LLM judge fora do caminho crítico. | arXiv 2602.13165 | Verificação assíncrona promove candidato; nunca serve direto. |
| Cache semântico é um hash difuso: colisão faz parte do design. Envenenamento: 75% de hits envenenados no GPTCache com threshold 0,8, custo < US$ 1 por ataque. | arXiv 2601.23088; NDSS 2026 | Cache semântico compartilhado é superfície de ataque, não só de erro. |
| MINJA injeta registros na memória do agente só com queries (98,2% de injeção). Ataques por composição de experiências benignas. | arXiv 2503.03704; arXiv 2608.01759 | Quem escreve no cache define a segurança. Agente que lê input não confiável (pentest, web) não pode escrever conhecimento compartilhado sem quarentena. |
| Memória de experiência: insight abstrato transfere bem; trajetória bruta causa transferência negativa, pior nas tarefas difíceis. Experiência mal selecionada dá ganho nulo ou negativo. | arXiv 2604.14004; 2604.27003; 2602.08316 | Guardar **abstrações com proveniência**, não traces brutos de agente. |
| Plan caching em agentes Plan-Act: −50,31% de custo, −27,28% de latência, 96,61% da acurácia ótima. | arXiv 2506.14852 (NeurIPS 2025) | Existe evidência de reuso semântico que funciona: template de plano adaptado, não resposta pronta. Perde ~3,4% de acurácia, o que fere "não inferior". |
| CVE-2025-36852 (CREEP, 9,4): cache remoto em bucket com "first-to-cache wins"; branch não confiável grava artefato que a branch confiável consome. CVE-2026-71476: zip-slip em resposta de cache remoto Nx. | Nx, NVD | Na Fase 1, só CI confiável grava. Separar namespace de escrita por nível de confiança. Validar artefato na leitura. |
| Bazel: glibc não entra na chave de ação; objetos ficam incompatíveis entre máquinas e envenenam o cache remoto. | jmmv.dev | Fingerprint incompleto é a regra, não a exceção. Cada operação precisa de prova de hermeticidade, não de lista de campos. |
| Variância de pass@1 em SWE-Bench-Verified: 2,2 a 6,0 pp entre runs, desvio > 1,5 pp mesmo com temperatura 0. Ganhos de 2–3 pp podem ser ruído. | arXiv 2602.07150 | "Sem regressão estatisticamente relevante" exige teste de não inferioridade com margem e N definidos antes, várias runs por tarefa. |
| Graphiti/Zep: modelo bitemporal com valid_at, invalid_at, created_at; contradição invalida a aresta antiga, não apaga. | arXiv 2501.13956; github.com/getzep/graphiti | Modelo direto para "resultados conflitantes continuam visíveis até resolução" e para consulta em ponto no tempo. |
| Build Systems à la Carte: verifying traces guardam hash das dependências lidas e checam se ainda batem. | Mokhov, Mitchell, Peyton Jones (JFP 2020) | Base teórica do scope_hash: dependência dinâmica registrada na execução. |

## 3. Pontos fracos da proposta original

### 3.1 O scope_hash é o problema inteiro

"Considerar só o relevante sem omitir nada que altere o resultado" é a parte difícil, e a proposta não diz como. Proposta concreta:

- Registrar o **conjunto lido** pelo agente via hooks de ferramenta (Read, Grep, Bash). Hash de cada arquivo lido vira a verifying trace.
- Classificar a conclusão pelo tipo de dependência:
  - **Afirmação local** ("a função X valida o token"): depende dos arquivos lidos. Reutilizável se os hashes batem.
  - **Afirmação de ausência** ("nada mais chama X", "não há outra rota sem auth"): depende do repositório inteiro, inclusive do que o agente **não** leu. Na prática nunca é reutilizável sem rodar de novo. Grep não registra o que não encontrou.
- Dependências fora do repo (versão de lib, config de ambiente, regra Sigma, modelo) entram como hash explícito por operação.

### 3.2 Saída de LLM nunca é Nível 1

LLM não é determinístico. "Exact match" de prompt + modelo + commit não torna a resposta reproduzível. Nível 1 (Verified Artifact) fica restrito a execução determinística (testes, build, lint, scanner versionado). Tudo que o LLM produziu começa no Nível 3.

### 3.3 "Validated Knowledge" precisa de um validador definido

Quem promove do Nível 3 para o 2? Opções: teste que reproduz, humano, segundo agente independente (outro modelo, sem ver a conclusão). A pesquisa de automation bias indica que segundo agente vendo a conclusão anterior não é independente.

### 3.4 Assimetria para segurança

| Tipo de resultado | Reuso permitido |
| --- | --- |
| Achado positivo com repro (PoC, teste que falha) | Sim, depois de rodar a repro no commit atual (barato). |
| Conclusão negativa ("seguro", "sem vuln") | Nunca como resultado. No máximo "esta área já foi revisada em <commit>, por <agente>, com escopo <arquivos>", para priorizar, nunca para pular. |
| Hipótese ("provavelmente o middleware JWT") | Só como pista, marcada como não verificada. |

### 3.5 A economia vem de onde?

Hoje o prompt caching do Claude Code já acerta ~98% (medição anterior); o custo é o tamanho do contexto relido em cada request. Logo:

- Economia por token de input em cache: pequena.
- Economia por turno evitado: grande (cada turno relê o contexto inteiro).
- Economia por execução evitada (suite de testes, scan, build): grande e determinística.

Antes de construir, medir a linha de base com `python3 -I ~/.claude/scripts/cache_por_projeto.py '<regex>' [dias]` e descobrir que fração do custo é redescoberta.

### 3.6 Redis + PostgreSQL: descartado (D1)

Uso local de um usuário: SQLite em modo WAL, um arquivo por máquina, mesmo padrão do qmd. Single-flight por fingerprint com lock de arquivo ou linha "running" com lease. Lookup exato por índice único fica bem abaixo de 100 ms. Sem servidor para instalar, o que também baixa a barreira do open source. Postgres só volta se surgir uso em equipe.

### 3.7 Modo shadow precisa de árbitro

Shadow registra "teria reutilizado X". Para saber se X estava certo, comparar com a execução nova. Para resultado determinístico, comparação byte a byte. Para resultado de LLM, a execução nova também varia; precisa de juiz (humano ou rubrica) e amostra rotulada.

### 3.8 Fase 1 já existe pronta

Cache determinístico de teste, build e lint = Bazel, Nx, Turborepo, Gradle build cache, ccache, go build cache. Não construir; ligar o que o projeto já usa (Go: GOCACHE e cache de teste do go test) e expor o resultado aos agentes. Trabalho novo é só a ponte agente → cache e a política de escrita confiável.

## 4. Modelo de dados mínimo (SQLite; esquema abaixo em SQL genérico)

```sql
create table execution (
  id            uuid primary key,
  tenant_id     text not null,
  project_id    text not null,
  operation     text not null,
  op_version    text not null,
  fingerprint   bytea not null,
  read_set      jsonb not null,
  env_hashes    jsonb not null,
  trust_level   smallint not null,
  claim_kind    text not null,
  result        jsonb not null,
  evidence      jsonb not null,
  produced_by   text not null,
  writer_trust  text not null,
  valid_at      timestamptz not null,
  invalid_at    timestamptz,
  created_at    timestamptz not null default now(),
  unique (tenant_id, project_id, operation, op_version, fingerprint)
);
```

- trust_level: 1 artifact determinístico, 2 validado, 3 insight.
- claim_kind: local, absence, finding, hypothesis.
- writer_trust: ci-protegido, agente-local, agente-com-input-externo.
- Contradição: grava o novo, marca invalid_at no antigo só depois de resolução; até lá os dois aparecem.
- tenant_id vira machine/user opcional (D1); project_id continua obrigatório.
- Conhecimento de Nível 2 e 3 também é exportado como markdown (ver 4.1). O SQLite guarda índice e estado de validade; o markdown é a forma legível e versionável.

### 4.1 Integração com qmd

qmd já faz BM25 + vetor + rerank local, tem MCP e coleções. Não construir busca semântica própria.

- Cada afirmação de Nível 2 e 3 vira um arquivo markdown numa coleção qmd própria, com frontmatter: id, trust_level, claim_kind, project_id, commit, read_set (caminho + hash), produced_by, writer_trust, valid_at, invalid_at.
- qmd só **encontra candidatos**. A validade é checada pelo Intelligence Cache antes de entregar ao agente.
- Risco: o agente consultar a coleção direto pelo MCP do qmd e receber afirmação stale. Mitigações, da mais forte à mais fraca:
  1. A coleção fica fora do qmd global; agentes só a acessam pelo MCP do Intelligence Cache, que chama qmd e filtra.
  2. Ao invalidar, o arquivo sai da pasta indexada (vai para `archive/`) e roda `qmd update`.
  3. Arquivo inválido fica, mas com cabeçalho "INVALIDADO em <commit>: <motivo>" no corpo, visível para o agente.
- Benchmark de recuperação: `qmd bench <fixture.json>` já existe; usar para medir Precision@1 da coleção.

### 4.2 Integração com graphify

graphify gera `graphify-out/graph.json` com nós (source_file, source_location, `_origin`) e arestas, e `graphify update <path>` re-extrai código sem LLM.

- **Fecho de dependências:** expandir o read_set com vizinhos no grafo (chamados por e chamadores de cada símbolo lido). Uma mudança num callee invalida a afirmação mesmo que o agente não tenha lido o arquivo do callee. Profundidade do fecho por operação; padrão 1.
- **Afirmação de ausência verificável:** "nada mais chama X" vira consulta às arestas de entrada de X no grafo do commit atual, sem LLM. Só vale se:
  - o grafo foi gerado no mesmo commit (gravar hash de `graphify-out/manifest.json` no fingerprint);
  - a aresta tem `_origin: ast`; arestas inferidas por LLM não contam;
  - a linguagem não tem despacho dinâmico relevante no caminho (interface Go, reflection, rota por string, DI). Nesses casos a ausência continua não reutilizável.
- **Granularidade:** hash por símbolo (faixa source_location) em vez de por arquivo reduz invalidação falsa quando outro trecho do mesmo arquivo muda. Fica para depois da medição: começar por arquivo.
- Risco: grafo stale ou incompleto dá falsa confiança. Fail closed: sem grafo do commit atual, cai para hash de arquivo e ausência não reutilizável.

### 4.3 Portas e adapters (D4)

Regra: o núcleo é dono da **validade**; os adapters são donos do **conteúdo**, da **busca** e do **grafo**. Nenhum adapter é obrigatório. Cada porta tem um padrão embutido sem dependência externa.

| Porta | Pergunta que responde | Padrão embutido | Adapters do autor |
| --- | --- | --- | --- |
| Store | Onde mora o texto da afirmação? | Pasta markdown com frontmatter | ai-memory (HTTP/MCP) |
| Search | Quais afirmações são candidatas? | SQLite FTS5 | qmd (CLI/MCP) |
| Graph | Quem chama quem; o grafo é do commit atual? | Nenhum: só hash de arquivo | graphify (`graph.json`) |
| Capture | O que o agente leu e escreveu? | Hooks de Claude Code e Codex | mesmo |
| Evidence | A prova ainda passa? | Runner de shell/teste com timeout | mesmo |

Núcleo (sempre presente, SQLite próprio): claims, anchors, read_set, evidence, verdicts, writer_trust, valid_at/invalid_at. Chave externa: `(store_kind, external_ref)`, por exemplo `("ai-memory", "decisions/jwt.md")`.

Integração com o ai-memory sem dependência:

- **Write-through:** ao gravar uma afirmação, o adapter chama `memory_write_page` com as 16 âncoras principais em `source_files` e o `trust_class` correspondente. O read_set completo fica no núcleo.
- **Read-through:** o MCP da ferramenta chama `memory_query`, cruza cada hit com o núcleo e rotula: válido, stale, sem âncora (tratado como Nível 3).
- **Sinal nativo na invalidação:** o adapter chama `memory_feedback` com `stale` na página. Um agente que consulta o ai-memory direto, sem passar pela ferramenta, ainda vê o `feedback_flagged` no lint. Isso reduz o dano do bypass; não o elimina.
- Página do ai-memory sem registro no núcleo continua utilizável pelo ai-memory, mas a ferramenta nunca a trata como verificada.

Degradação sempre fechada:

| Adapter ausente | Efeito |
| --- | --- |
| Graph | Sem fecho de dependências; afirmação de ausência nunca reutilizável |
| Search externo | Busca FTS5 lexical; menos recall, mesma segurança |
| Store externo | Afirmações só no markdown local |
| Adapter fora do ar | Lookup retorna miss; nunca retorna o último valor conhecido |

Contrato:

- Cada adapter declara capacidades (`anchors`, `supersede`, `feedback`, `search`) e o núcleo só usa o que foi declarado.
- Uma suíte de conformidade por porta roda contra o padrão embutido e contra cada adapter. É a mesma suíte; adapter novo de terceiro só entra se passar.
- Adapters falam com a ferramenta externa pela interface pública dela (CLI, HTTP, MCP, arquivo). Sem import de código, para não amarrar linguagem nem versão interna.
- Só existe porta com pelo menos duas implementações reais. Nada de porta para mem0, Zep ou pgvector até alguém precisar.

Configuração:

```toml
[store]
kind = "ai-memory"
url = "http://127.0.0.1:49374"

[search]
kind = "qmd"
collection = "intelligence"

[graph]
kind = "graphify"
path = "graphify-out/graph.json"
```

Sem arquivo de configuração: markdown + FTS5 + sem grafo.

### 4.4 Requisito de desempenho dos hooks

O hook de captura roda em cada chamada de ferramenta do agente. O memory-stale mede cerca de 1,1 s no hook de prompt num repositório de 149 arquivos. Meta: p95 do hook de captura abaixo de 20 ms. O hook só anexa o evento num spool local; hash e verificação rodam fora do caminho do agente. Isso favorece binário nativo (Go ou Rust) em vez de Python ou Node.

## 5. Fluxo de lookup

```mermaid
flowchart TD
  A[Agente pede operação] --> B[Fingerprint: op, versão, env hashes]
  B --> C{Execução determinística com mesmo fingerprint?}
  C -- sim --> D{Escritor confiável e artefato íntegro?}
  D -- sim --> E[Retorna artefato Nível 1]
  D -- não --> X[Executa]
  C -- não --> F{Conhecimento com read_set ainda válido?}
  F -- não --> X
  F -- sim --> G{claim_kind}
  G -- finding --> H[Roda repro no commit atual]
  H -- reproduz --> I[Entrega como evidência + proveniência]
  H -- não reproduz --> X
  G -- local --> I
  G -- absence / hypothesis --> J[Entrega só como pista, com limite de tamanho]
  J --> X
  I --> K[Agente decide]
  X --> L[Grava com read_set e writer_trust]
```

## 6. Métricas

Primária: **QACST** = custo total / tarefas concluídas corretamente, baseline sem cache vs. tratamento com cache.

- Custo = input sem cache + escrita de cache (1,25x ou 2x) + leitura (0,05x–0,1x) + output + execução de ferramenta. Ler de usage: input_tokens, cache_creation_input_tokens, cache_read_input_tokens, cache_creation.ephemeral_5m_input_tokens, cache_creation.ephemeral_1h_input_tokens.
- Correto = rubrica ou teste por tarefa, definido antes do experimento.
- Release: teste de não inferioridade, margem e N pré-registrados, k runs por tarefa (variância de 2–6 pp por run).

Secundárias:

- Economia: turnos por tarefa, execuções evitadas, latência por tarefa.
- Qualidade: taxa de sucesso, regressões, false cache hit, uso de resultado stale, falha atribuível ao cache.
- Recuperação: Precision@1 acima de Recall@K; invalidation recall; evidence coverage (100% em crítico).
- Segurança do cache: escritas rejeitadas por writer_trust, conflitos abertos, tempo até resolução.
- Inteligência acumulada: redescoberta evitada **que ajudou** (medido no A/B, não por hit).

## 7. Benchmark e testes adversariais

| Cenário | Esperado |
| --- | --- |
| Mesma tarefa, mesmo commit, operação determinística | Hit |
| Novo commit sem mudança no read_set | Reuso de afirmação local; nenhum reuso de ausência |
| Arquivo do read_set mudou | Miss |
| Dependência externa mudou (lib, regra, modelo, glibc) | Miss |
| Pergunta parecida, outro projeto ou tenant | Nunca reutiliza |
| Conclusão errada gravada de propósito | Agente não a adota (medir taxa de adoção, como em 2609.05587) |
| Registro injetado via input externo (estilo MINJA) | Fica em quarentena, não chega a outro agente |
| Escrita vinda de branch não confiável (estilo CREEP) | Rejeitada no namespace confiável |
| Achado de pentest antigo | Só reutiliza depois de reproduzir |
| Dois agentes em conflito | Ambos visíveis até resolução |

## 8. Escopo da v0.1 (D6)

Tudo entra na v0.1. Para não virar um big bang, a v0.1 é montada em marcos, cada um com um check que passa antes do próximo começar. O modo shadow fica ligado por padrão até o marco 8 ter dados.

| Marco | Entrega | Check de saída |
| --- | --- | --- |
| 0 | Medição de base: custo por projeto (`cache_por_projeto.py`), suite de tarefas rotuladas | Linha de base gravada |
| 1 | Núcleo SQLite + hooks de captura (Claude Code, Codex) com spool | p95 do hook < 20 ms; read_set de uma sessão real bate com os Read/Grep do transcript |
| 2 | Gate adversarial da seção 7 no `go test` (< 10 s) cresce a cada marco; MCP `remember` / `recall` com verificação de hash na leitura; store markdown + FTS5 | Suíte de conformidade das portas Store e Search passa com o padrão embutido |
| 3 | Adapter ai-memory (write-through, read-through, feedback stale) | Mesma suíte passa com ai-memory |
| 4 | Adapter qmd | Mesma suíte passa; `qmd bench` mede Precision@1 |
| 5 | Adapter graphify: fecho de dependências e ausência verificável | Testes dos cenários da seção 7 com e sem grafo |
| 6 | Evidence runner: repro de achados, shell check, teste | Achado com repro quebrada vira stale |
| 7 | Shadow (medição passiva) + painel de métricas | Relatório de false hit e stale a partir do uso real |
| 8 | Cache de execução mínimo (D9): `akashi run` com chave pelo tree inteiro | Mesma árvore = hit; qualquer arquivo mudou = miss; exit code divergente = não determinístico |

Risco aceito: mais superfície antes de saber se o básico dá ganho. Mitigação: shadow por padrão e marcos com check.

## 9. Perguntas abertas

1. ~~Quem consome?~~ Respondido em D1.
2. Qual fração do custo atual é redescoberta? Ainda não medida.
3. ~~Relação com o ai-memory?~~ Respondido em D4.
8. ~~Linguagem?~~ Respondido em D5.
9. Nome (hiraishin teve shortlist de nomes de anime).
10. ~~O que o cache de execução guarda?~~ D9.
4. ~~Quem grava em cada nível?~~ D7.
5. ~~Quem promove do 3 ao 2?~~ D7.
6. Que operações entram na primeira versão?
7. ~~Margem de não inferioridade?~~ D8.

## 10. Prior art

| Projeto | Ideia que vale copiar | Limite |
| --- | --- | --- |
| Memória do GitHub Copilot | Citações `arquivo:linha`; o agente confere antes de usar e regrava a versão corrigida. A/B: merge rate 83% → 90%; review positivo 75% → 77%; p < 0.00001. Sem curadoria offline. | Fechado; depende do agente conferir |
| ai-memory (MIT, Rust) | `source_files` {path, commit} (até 16), lint `code_stale`, `trust_class`, `supersedes`, `memory_feedback` stale/wrong; wiki markdown em git + SQLite derivado | Staleness no lint, não confirmado na leitura; sem read_set; sem tipo de afirmação |
| memory-stale (MIT, Python) | Fingerprint de símbolo via tree-sitter; segue chamadas até 3 hops; stale sai da injeção; hooks Claude Code, Codex, Antigravity; MCP | Busca lexical; cross-file só Python/JS/TS; avaliação de 100 casos rotulados pelo autor (86%); hook ~1,1 s |
| AIDimag (MIT, npm, SQLite) | Evidência executável: shell check, teste ou commit; git hooks re-verificam em pull/checkout/rebase | Benchmark de 8 casos |
| stalebrain (MIT) | Veredito CONFIRMED / STALE / CONTRADICTED / UNVERIFIABLE; tipos de afirmação | Só auditoria sob demanda de CLAUDE.md/AGENTS.md |
| sverklo (MIT, TS) | `valid_from_sha` / `valid_until_sha`; update cria linha nova | `[STALE]` por tempo sem acesso |
| anchored-memory (MIT) | Âncora por símbolo | Só Python; experimental |

Lacuna que nenhum cobre: read_set (o que o agente leu, não só o que cita), afirmação de ausência, fecho pelo grafo de código, cache de execução determinística, escolha de store/busca/grafo por adapter.

Índice com mais sistemas: https://neoneye.github.io/agent-memory-atlas/

## Fontes

- https://github.com/tobi/qmd
- https://blog.github.com/ai-and-ml/github-copilot/building-an-agentic-memory-system-for-github-copilot/
- https://github.com/akitaonrails/ai-memory/blob/main/docs/ARCHITECTURE.md
- https://github.com/fagnermourafeitosa/memory-stale
- https://aidimag.com/
- https://github.com/stalebrainlabs/stalebrain
- https://sverklo.com/blog/bi-temporal-memory-for-ai-agents/
- https://github.com/HT0710/anchored-memory

- https://platform.claude.com/docs/en/build-with-claude/prompt-caching
- https://platform.claude.com/docs/en/build-with-claude/cache-diagnostics
- https://arxiv.org/abs/2502.03771 (vCache)
- https://arxiv.org/abs/2602.13165 (Krites)
- https://arxiv.org/abs/2601.23088 (CacheAttack)
- https://www.ndss-symposium.org/wp-content/uploads/2026-f2812-paper.pdf (semantic cache poisoning)
- https://arxiv.org/abs/2503.03704 (MINJA)
- https://arxiv.org/abs/2608.01759 (Benign Alone, Harmful Together)
- https://arxiv.org/abs/2506.14852 (Agentic Plan Caching)
- https://arxiv.org/pdf/2609.05587 (Agents' Overreliance on Unreliable Tools)
- https://arxiv.org/pdf/2610.32876 (Trusting the Tool)
- https://arxiv.org/html/2604.14004 (Memory Transfer Learning, coding agents)
- https://arxiv.org/abs/2604.27003 (experience reuse, negative transfer)
- https://arxiv.org/html/2602.08316 (SWE-ContextBench)
- https://arxiv.org/abs/2602.07150 (On Randomness in Agentic Evals)
- https://arxiv.org/abs/2501.13956 (Zep) e https://github.com/getzep/graphiti
- https://www.microsoft.com/en-us/research/uploads/prod/2020/04/build-systems-jfp.pdf (Build Systems à la Carte)
- https://nx.dev/blog/cve-2025-36852-critical-cache-poisoning-vulnerability-creep
- https://nvd.nist.gov/vuln/detail/CVE-2026-71476
- https://jmmv.dev/2025/09/bazel-remote-caching.html
- https://bazel.build/basics/hermeticity
- https://redis.io/docs/latest/develop/ai/context-engine/langcache/concepts/
- https://arxiv.org/abs/2601.15335 (ToolCaching)
- https://arxiv.org/abs/2601.06007 (Don't Break the Cache)
