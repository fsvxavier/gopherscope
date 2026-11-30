# DER-02 — Entidades do relatório

**Projeto GopherScope** · v0.1 (proposta) · 2026-11-22

Entidades do `Report` e suas relações. Convenções em DER-01. Diagrama em `Arch/Diagramas/er/er-01-report.md`.

## 1. `Report`

O que é e para que serve: a raiz do resultado de uma sessão; é o que a página mostra e o que os exportadores recebem.

| Campo | Tipo | Descrição |
|---|---|---|
| `schema_version` | int | versão do esquema (DER-01 §1.7) |
| `session` | `Session` | metadados da execução (§2) |
| `summary` | objeto | contagem de problemas por severidade; maior severidade |
| `findings` | lista de `Finding` | problemas, já ordenados (§3) |
| `suppressed` | lista de `Finding` | problemas silenciados por configuração, com a justificativa em `suppress_reason` e a regra em `suppress_rule` de cada item (nota de 2026-11-29, BE-F4-002) |
| `profiles` | lista de `ProfileSummary` | um por perfil coletado (§4) |
| `not_evaluated` | lista | detectores que não rodaram, com o motivo |
| `warnings` | lista de texto | avisos da sessão (aquecimento, símbolos ausentes, leitura parcial) |
| `thresholds` | objeto | limiares em vigor (ADR-0013) |

## 2. `Session`

O que é e para que serve: descreve como, quando e onde a coleta foi feita, para o relatório ser reproduzível e comparável.

| Campo | Tipo | Descrição |
|---|---|---|
| `id` | texto | identificador (DER-01 §1.6) |
| `state` | enum | `pending`, `collecting`, `analyzing`, `done`, `failed`, `canceled` (RFC-0002 §6) |
| `recipe` | texto | nome da receita (PRJ-04 §4) |
| `trigger` | enum | `manual`, `auto`, `cli` |
| `actor` | texto | quem iniciou, quando o autorizador informa |
| `started_at`, `finished_at` | instante | |
| `service` | texto | nome do serviço (opção ou módulo principal) |
| `instance` | texto | nome da máquina ou do pod, e PID |
| `go_version` | texto | versão do Go que construiu o binário |
| `main_module` | texto | caminho e versão do módulo principal |
| `gomaxprocs`, `num_cpu` | int | |
| `uptime_ns` | int | tempo de vida do processo no início da sessão |
| `warmup` | bool | RFC-0003 §5 R11 |
| `steps` | lista de `Step` | um por perfil pedido: `kind`, `duration_ns`, `bytes`, `skipped` (motivo) |
| `rates` | objeto | taxa de `block`, fração de `mutex` e `MemProfileRate` em vigor na janela |
| `error` | texto | quando `failed` |

## 3. `Finding`

O que é e para que serve: um problema encontrado; a unidade que a pessoa lê, exporta e acompanha.

| Campo | Tipo | Descrição |
|---|---|---|
| `code` | texto | código do catálogo (PRJ-04 §3) |
| `subtype` | texto | refinamento opcional (ex.: `growslice`) |
| `severity` | enum | PRJ-04 §2 |
| `confidence` | enum | PRJ-04 §2 |
| `location` | `Location` | onde está o problema (§4) |
| `attribution` | enum | `user` ou `nearest` (ADR-0005). Exceção: `cpu.gc_pressure` usa `user` com `location` vazio, porque o problema é do processo (RFC-0004 §10.1, 2026-11-26). Nota de 2026-11-27 (BE-F3-007): `rt.gc_latency` sem `allocs` e `rt.sched_latency` sem quadro de usuário também saem com `user` e `location` vazio; o enum não tem `process` (RFC-0008 §10.1, 2026-11-27) |
| `profile` | texto | perfil de onde veio a evidência principal |
| `evidence` | lista de `Evidence` | o que disparou a regra |
| `stack` | lista de `Frame` | pilha representativa, da folha ao quadro do usuário, no máximo 12 quadros |
| `title`, `why`, `fix` | texto | texto humanizado no idioma pedido: modelo do catálogo preenchido com a evidência (RFC-0015 §3.1, §4) |
| `runbook` | texto | identificador do guia em `Arch/Runbooks/Backend/` |
| `compare` | enum | `new`, `worse`, `better`, `resolved`; só em comparação (RFC-0010 §5 R8) |
| `exemplars` | lista de `Exemplar` | traces que mais contribuíram para o problema; só em perfis que carregam rótulo de pprof (RFC-0014 §5 R10, R11) |
| `suppress_reason` | texto, opcional | justificativa do silenciamento; só nos itens de `suppressed` (PRJ-03 FR-028). Ausente nos achados ativos |
| `suppress_rule` | texto, opcional | regra que silenciou o problema, `regra <n>: <código> <prefixo>`; só nos itens de `suppressed` |

`Evidence`:

| Campo | Tipo | Descrição |
|---|---|---|
| `metric` | texto | o que foi medido (ex.: `flat_share`, `inuse_growth`, `waiters`) |
| `value`, `unit` | número, texto | valor medido |
| `threshold` | número | limiar que foi cruzado |
| `window_ns` | int | janela a que o valor se refere, quando há |
| `note` | texto | observação (ex.: "linha do Unlock") |

`Exemplar` — o que é e para que serve: o identificador de um trace ou de um span que aparece nas amostras do problema, para a pessoa abrir a requisição no backend de observabilidade (ADR-0016).

| Campo | Tipo | Descrição |
|---|---|---|
| `label` | texto | chave do rótulo de pprof de onde veio (`trace_id` ou `span_id` por padrão) |
| `value` | texto | o identificador, como está no perfil |
| `share` | número | fração das amostras do local que carregam esse identificador, de 0 a 1 |
| `samples` | int | quantidade de amostras do local com esse identificador |

## 4. `Location`, `Frame` e `ProfileSummary`

`Location` — o que é e para que serve: o ponto do código que a pessoa deve abrir.

| Campo | Tipo | Descrição |
|---|---|---|
| `function` | texto | nome completo da função |
| `package` | texto | caminho de importação |
| `file` | texto | arquivo, relativo ao módulo (RFC-0003 §5 R5) |
| `line` | int | linha; `0` quando o perfil não traz |

`Frame` — o que é e para que serve: uma posição da pilha, com a origem que permite destacar o código do usuário.

| Campo | Tipo | Descrição |
|---|---|---|
| `function`, `file`, `line` | | como em `Location` |
| `origin` | enum | `user`, `dependency`, `stdlib`, `runtime` (RFC-0003 §5 R2) |
| `inlined` | bool | veio de inlining |

`ProfileSummary` — o que é e para que serve: o resumo de um perfil para as tabelas de topo e o flame graph.

| Campo | Tipo | Descrição |
|---|---|---|
| `kind` | texto | tipo de perfil (PRJ-04 §1) |
| `sample_types` | lista | nome e unidade de cada valor |
| `totals` | objeto | total por valor |
| `samples`, `stacks` | int | amostras e pilhas distintas |
| `user_attributed_ratio` | fração | amostras com quadro do usuário (RFC-0003 §8). Nota de 2026-11-26 (BE-F0-005): a fração é do valor, ponderada pelo valor e limitada a [0,1], atribuída a quadro do usuário; baixa indica prefixo errado. Ver RFC-0003 §10.1 |
| `top_flat`, `top_cum` | lista | vinte primeiras funções por valor padrão |
| `is_delta` | bool | resultado de diferença entre retratos |
| `flame` | árvore | árvore agregada do tipo de amostra padrão para o flame graph (RFC-0010 §5 R4): `function`, `file`, `line`, `origin`, `value` e `children`, com `origin` de `user`, `dependency`, `stdlib` ou `runtime` e o nó `…` para a pilha cortada em 64 quadros. Ausente quando o perfil não tem amostra. Nota de 2026-11-28 (BE-F3-004): campo opcional, por isso `schema_version` não sobe (DER-01 §1.7) |

## 5. Colunas do CSV de problemas

Uma linha por `Finding`, nesta ordem, com cabeçalho. A ordem e os nomes são contrato (PRJ-03/FR-050).

| Nº | Coluna | Origem |
|---|---|---|
| 1 | `session_id` | `session.id` |
| 2 | `service` | `session.service` |
| 3 | `finished_at` | `session.finished_at` |
| 4 | `code` | `finding.code` |
| 5 | `subtype` | `finding.subtype` |
| 6 | `severity` | `finding.severity` |
| 7 | `confidence` | `finding.confidence` |
| 8 | `function` | `location.function` |
| 9 | `file` | `location.file` |
| 10 | `line` | `location.line` |
| 11 | `attribution` | `finding.attribution` |
| 12 | `profile` | `finding.profile` |
| 13 | `metric` | primeira evidência |
| 14 | `value` | primeira evidência |
| 15 | `unit` | primeira evidência |
| 16 | `threshold` | primeira evidência |
| 17 | `title` | texto no idioma pedido |
| 18 | `fix` | texto no idioma pedido |

> **Nota (2026-11-27, fix/finding-location, revisão do PR #61 achado B3):** a coluna `fix` (18), e o campo `fix` do `Finding` (§3), terminam com a frase de local do achado no idioma pedido ("Local: {função} ({arquivo}:{linha})."), montada depois do catálogo (RFC-0015 §10.1, 2026-11-27). Nome, posição e tipo não mudam; quem lia o texto como conteúdo livre não é afetado. Sem `Location`, o texto é o de antes.

## 6. Objetos auxiliares

> **Nota (2026-11-26, BE-F0-003, revisão do PR #4 achado B3):** os objetos abaixo aparecem em §1, §2 e §4 só como "objeto" ou "lista". Esta seção fixa os nomes dos campos como implementados em `report`. A partir daqui eles são contrato: mudar um nome exige subir `schema_version` (DER-01).

| Objeto | Campo | Tipo | Descrição |
|---|---|---|---|
| `Summary` (`Report.summary`) | `counts` | mapa texto → int | quantidade de problemas por severidade (`critical`, `high`, `medium`, `low`, `info`) |
| | `max_severity` | enum | maior severidade presente; ausente quando não há problema |
| `Rates` (`Session.rates`) | `block_rate_ns` | int | taxa de `block` em vigor na janela (`runtime.SetBlockProfileRate`) |
| | `mutex_fraction` | int | fração de `mutex` em vigor na janela (`runtime.SetMutexProfileFraction`) |
| | `mem_profile_rate_bytes` | int | `runtime.MemProfileRate` em vigor |
| `NotEvaluated` (`Report.not_evaluated[]`) | `code` | texto | código do detector que não rodou (PRJ-04 §3) |
| | `reason` | texto | motivo (perfil ausente, símbolo ausente, opção) |
| `SampleType` (`ProfileSummary.sample_types[]`) | `name`, `unit` | texto | tipo de valor do perfil, como no pprof (`cpu`/`nanoseconds`, `inuse_space`/`bytes`) |
| `FuncStat` (linhas das tabelas de topo de `ProfileSummary`) | `function` | texto | nome completo da função |
| | `value` | int | valor da função no tipo de valor escolhido (flat ou cum, conforme a tabela) |
| | `origin` | texto | origem do quadro da função (`user`, `dependency`, `stdlib`, `runtime`); ausente quando o perfil não foi atribuído. Campo opcional (RFC-0010 §10.1, BE-F2-005) |
- **2026-11-27 (fix/process-findings-hint), evidência nova de `cpu.gc_pressure`.** Uma métrica nova, sem renomear campo: `alloc_space_top_share` (`unit` ratio, fração do `alloc_space` total da fonte), uma por sítio do limiar `cpu.gc_pressure_hint_top`, com a nota `função arquivo:linha`. `alloc_space_top` segue em bytes. `gc_share` ganha `note` quando a sessão não tem `allocs` nem `alloc_space` no heap. O local continua vazio. Nenhum campo é renomeado. Ver RFC-0004 §10.1 da mesma data.
