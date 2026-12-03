# Code Review — PR #82

**PR:** [docs: ADR-0026, RFC-0017 e fase F5 (dashboards Grafana)](https://github.com/fsvxavier/gopherscope/pull/82)
**Merge:** `docs/F5-dashboards` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-29 21:59:19

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 5       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 5 | —                             |

Total de achados confirmados: **9**.

---

## 🟠 Alto (1)

### [A1] R14 regra 1 manda o gerador falhar com Metric não literal, mas o código dos detectores já usa constantes  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** conferência do R14 contra detector/**
- **Área:** `Arch/RFC/RFC-0014-integracao-opentelemetry.md:162 (R14 regra 1) · Arch/Plano/Backend/Tarefas/F5/BE-F5-002.md:20,35 · detector/conc/mutex.go:116,118,124,151 · detector/conc/chanblock.go:124`

**📋 Descrição**

R14 regra 1 gera a lista fechada dos literais `Metric:` de `report.Evidence` e diz que um `Metric` que não é literal faz o gerador falhar. Em detector/** (arquivos que não são de teste) há 6 usos com identificador (`valueDelay`, `valueContentions`, `runtimeLockField`; `valueDelay = "delay"` em detector/conc/mutex.go:31). O gerador especificado falharia no primeiro `go generate`, e `TestNonLiteralMetricFails` da BE-F5-002 cristaliza esse comportamento.

**💥 Impacto**

BE-F5-002 não fecha como escrita: ou o implementador troca as constantes dos detectores por literais (mudança fora de `Arquivos:`), ou inventa a resolução de constante por conta própria. Os códigos conc.mutex_contention, conc.channel_block e afins ficariam fora do painel M3.

**🔁 Como reproduzir**

grep -rn 'Metric: *[a-zA-Z]' detector --include=*.go --exclude=*_test.go | grep -v 'Metric: *"'  -> 6 linhas.

**✅ Exemplo de correção**

```
R14 regra 1: 'o gerador resolve literal e identificador que seja constante string do mesmo pacote (go/ast; const de nível de pacote); qualquer outra forma (variável, chamada, campo) falha'. BE-F5-002: o passo do gerador e TestNonLiteralMetricFails passam a usar esse critério; testdata com os dois casos (constante resolvida, variável recusada).
```

**🧪 Testes de regressão**

TestGeneratedListUpToDate com a saída contendo 'delay' e 'contentions' de conc; TestNonLiteralMetricFails com variável e chamada.

**🔎 Validação**

Contagem feita no worktree: 6 ocorrências não literais, 58 ocorrências de `Metric:` no total.

---

## 🟡 Médio (5)

### [A2] R14 grava limiar para toda métrica, mas parte das evidências não tem limiar; T14 ao vivo exige série threshold em todo M3  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** conferência do R14 e do T14 contra detector/rt/parallel.go
- **Área:** `Arch/RFC/RFC-0014-integracao-opentelemetry.md:162 · Arch/RFC/RFC-0017-dashboards-grafana-e-stack-local.md:171,269 · detector/rt/parallel.go:90-92`

**📋 Descrição**

`Evidence.Threshold` é float64 sem marca de ausência (report/finding.go:167). Evidências como `idle_share` (parallel.go:90) e `delay` não têm limiar. R14 não diz o que gravar nesse caso: gravar `threshold`=0 mostra um limiar falso no M3; omitir contradiz o T14 de RFC-0017 ('cada M3 tem as séries value e threshold').

**💥 Impacto**

Painel M3 com linha de limiar em zero para evidências sem limiar, ou BE-F5-008 vermelha por regra que o RFC não define.

**🔁 Como reproduzir**

Sessão com conc.low_parallelism: a evidência idle_share sai com Threshold 0; R14 manda gravar o par value/threshold.

**✅ Exemplo de correção**

```
R14: acrescentar regra 5, 'Threshold igual a 0 não é gravado (nenhuma série threshold para o par)'; ou a lista fechada marca por par se há limiar. T14 de RFC-0017: 'cada M3 de par com limiar tem value e threshold; os demais, só value'. BE-F5-007 gera a consulta de threshold só para pares com limiar.
```

**🧪 Testes de regressão**

T13 com evidência sem limiar: um ponto value, nenhum threshold.

**🔎 Validação**

Leitura de report/finding.go e detector/rt/parallel.go.

---

### [A3] R14 regra 2 escolhe o maior Value, mas há evidências em que o pior caso é o menor valor  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** conferência do R14 contra os detectores
- **Área:** `Arch/RFC/RFC-0014-integracao-opentelemetry.md:162 (regra 2) · detector/rt/parallel.go:91 (utilization)`

**📋 Descrição**

`utilization` dispara abaixo do limiar (servidor ocioso). Com vários problemas do mesmo código e da mesma métrica, 'maior Value' registra o menos grave. A direção da regra do detector não está na lista fechada.

**💥 Impacto**

Valor do gauge enganoso nos casos de limiar inferior; hoje raro (um problema por código por sessão após a fusão de RFC-0003 R9), mas a regra é escrita como geral.

**🔁 Como reproduzir**

Duas sessões de problema do mesmo código com utilization 0,1 e 0,4: o gauge grava 0,4.

**✅ Exemplo de correção**

```
R14 regra 2: 'o valor do problema mais distante do limiar na direção da regra; sem direção conhecida, o primeiro na ordem do relatório', ou registrar que após a fusão há um problema por (código, métrica) e remover a regra do maior.
```

**🧪 Testes de regressão**

T13 com métrica de limiar inferior.

**🔎 Validação**

Leitura do detector; a fusão de RFC-0003 §5 R9 não foi relida inteira (ver não conferido).

---

### [M1] Painel M3 usa unidade percentunit para ratio, mas DER-01 define ratio como fração float sem teto  ·  🟡 Médio · P2

- **Estado:** Latente
- **Origem:** RFC-0017 R3 contra DER-01 §1
- **Área:** `Arch/RFC/RFC-0017-dashboards-grafana-e-stack-local.md:171 · Arch/DER/DER-01*.md:11,13`

**📋 Descrição**

DER-01 só diz que ratio é float64 com até quatro casas. M3 mapeia `.ratio` para `percentunit`, que supõe 0 a 1. Razões como wait_ratio ou fatores acima de 1 aparecem como porcentagem acima de 100%, sem erro.

**💥 Impacto**

Leitura errada no painel; sem quebra funcional.

**🔁 Como reproduzir**

Evidência ratio com valor 1,8 no M3.

**✅ Exemplo de correção**

```
BE-F5-002 confere a lista gerada e registra, por métrica de unidade ratio, se vai de 0 a 1; M3 usa `percentunit` só nelas e `none` nas demais (unidade por par, não por gauge).
```

**🧪 Testes de regressão**

T4 de RFC-0017 confere a unidade do painel por par da lista.

**🔎 Validação**

Leitura de DER-01 §1 itens 3 e 5.

---

### [M2] Modo -demo: o item [não verificado] da deadlock já se resolve no RFC-0006; a exceção de goroutine não é necessária e o limiar 0 exige nota no RFC-0006 §10.1  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** foco do owner: exceção ADR-0006 e AGENTS §3
- **Área:** `Arch/RFC/RFC-0017-dashboards-grafana-e-stack-local.md:186,187 · Arch/Plano/Backend/Tarefas/F5/BE-F5-005.md (Lacuna) · Arch/RFC/RFC-0006-detectores-de-concorrencia.md:58,123`

**📋 Descrição**

(a) RFC-0006 §5 R3 lista `chan send`, `chan receive`, `select`, `sync.WaitGroup.Wait` e `sync.Cond.Wait` como espera de sincronização: a dúvida de R9 regra 1 está respondida na fonte. Uma carga com `select` sobre `ctx.Done()` e um canal que nunca recebe conta como espera, termina com o contexto da sessão e dispensa a exceção. (b) AGENTS §3 e ADR-0006 proíbem goroutine permanente da biblioteca (GopherScope), não de código de aplicação em exemplo; mesmo sem (a), a exceção seria aceitável, mas então registrada, não decisão do owner. (c) Para a espera aparecer no dump da janela curta, o RFC-0006 §10.1 item 1 diz que minuto 0 é 'desconhecido' e que 'só o teste ao vivo usa' stuck_min_minutes=0; a demonstração com limiar 0 contradiz essa frase e precisa de nota em RFC-0006 §10.1, ou de espera acima de 1 minuto (inviável na demo).

**💥 Impacto**

Sem a correção, a BE-F5-005 carrega uma exceção desnecessária e uma contradição silenciosa com RFC-0006 §10.1.

**🔁 Como reproduzir**

Ler RFC-0006 linha 58 e linha 123.

**✅ Exemplo de correção**

```
R9 regra 1: trocar o [não verificado] por 'RFC-0006 §5 R3 conta `select` e `chan receive`; a carga espera em `select` com `ctx.Done()` e sai com a sessão; sem exceção'. R9 regra 2: dizer que `conc.stuck_min_minutes=0` na demonstração é segunda exceção à frase de RFC-0006 §10.1 item 1, registrada ali pela BE-F5-005. Recomendação sobre a decisão do owner: não é necessária; basta registrar.
```

**🧪 Testes de regressão**

TestDemoNoGoroutineAfterSession sem a exceção.

**🔎 Validação**

Leitura direta de RFC-0006 e RFC-0017; a regra de denominador (item 3) não exclui `example.com/gopherscope-examples/otel`.

---

### [M3] Conflito textual previsto com o PR #81 em Tarefas/F4/BE-F4-008.md, e o Passo 6 ainda escreve o CHANGELOG da v1.0.0  ·  🟡 Médio · P1

- **Estado:** Confirmado
- **Origem:** foco do owner: conflito com o PR #81
- **Área:** `Arch/Plano/Backend/Tarefas/F4/BE-F4-008.md (Passos 1 a 6, 7, 8) · PR #81 (feat/BE-F4-008)`

**📋 Descrição**

`git merge-tree` entre esta branch e origin/feat/BE-F4-008 dá CONFLICT (content) só nesse arquivo (o PR #81 marca os Passos 1 a 6 com [x]; este PR muda cabeçalho, Passos 7 e 8, Verificação e Aceite). Além disso, o Passo 6 (inalterado) manda gravar no CHANGELOG 'v1.0.0' e o README final, e o PR #81 já fez isso: o CHANGELOG fica com v1.0.0 sem tag, até a BE-F5-010; BE-F5-010 altera CHANGELOG e README e deve reconciliar. O api/integrations-otel.txt do #81 traz `ScopeVersion = "1.0.0"`, congelado antes de F5 mudar o catálogo (sem símbolo exportado novo, então apicheck passa).

**💥 Impacto**

Quem integrar por último resolve à mão; risco de perder as marcas [x] ou a nota de mudança.

**🔁 Como reproduzir**

git merge-tree --write-tree --name-only HEAD origin/feat/BE-F4-008

**✅ Exemplo de correção**

```
Integrar o PR #81 primeiro (a conclusão da tarefa) e rebasear este PR resolvendo o arquivo: manter [x] dos Passos 1 a 6 e o texto novo dos Passos 7 e 8. O PR #81 também deve adotar a nova leitura (sem tag) antes do merge: PLANO_STATUS sem MS-04.
```

**🧪 Testes de regressão**

check_tarefas.py e check_order.py depois da resolução.

**🔎 Validação**

Simulação de merge feita no worktree, sem alterar a árvore.

---

## 🔵 Baixo (3)

### [B1] Renumeração da F5 não viola Plano/README §8: a F5 nunca existiu no develop  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** foco do owner: renumeração
- **Área:** `Arch/Plano/README.md:§8 · Arch/RFC/RFC-0017-dashboards-grafana-e-stack-local.md:284 · Arch/ADR/backend/ADR-0026-dashboards-grafana-e-stack-local-de-referencia.md:5`

**📋 Descrição**

`git ls-tree origin/develop` não tem F5, RFC-0017 nem ADR-0026: os IDs BE-F5-001 a 008 só existiram em commits desta branch. O texto de RFC-0017 §10.1 e a nota do ADR-0026 chamam isso de 'exceção a §8' e mandam ler 'BE-F5-008' como 'BE-F5-010'. Como o ADR-0026 e as tarefas entram juntos neste PR, a nota é desnecessária e confunde (o corpo do ADR ainda diz BE-F5-001 a 008, linhas 42 e 92).

**💥 Impacto**

Só documental; nenhum ID publicado mudou.

**🔁 Como reproduzir**

git ls-tree -r origin/develop --name-only | grep -c 'F5\|RFC-0017\|ADR-0026' -> 0

**✅ Exemplo de correção**

```
Antes do merge, o ADR-0026 pode ser corrigido no corpo (ainda não há versão publicada com 'BE-F5-008'); a nota de revisão fica só com a decisão do owner sobre evidência e demonstração. O ADR já está 'Aceito' (aceite de hoje, no mesmo PR), então a opção segura é manter a nota, não editar o corpo. Decisão do owner: se prefere ADR sem nota de renumeração.
```

**🧪 Testes de regressão**

n/a

**🔎 Validação**

git ls-tree e leitura do README §8.

---

### [B2] Descrições de fase desatualizadas fora do que o PR toca  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** busca de referências a F4/v1.0.0
- **Área:** `Arch/Plano/README.md:30 · README.md:133 · PRD.md:124 · Arch/Plano/Backend/Tarefas/F1/BE-F1-016.md:45 · Arch/ADR/backend/ADR-0019-mutation-testing-nos-detectores.md:41`

**📋 Descrição**

'F4 Maturidade e v1.0' (Plano/README) e 'F4 Maturidade (v1.0.0)' (README, PRD) seguem dizendo que o F4 publica a v1.0.0; BE-F1-016 e ADR-0019 dizem 'conferido em BE-F4-008' para o piso de 90% (ainda correto, mas o piso agora também vale depois do código novo da F5, que a BE-F5-010 reconfere).

**💥 Impacto**

Leitor novo lê a v1.0.0 na fase errada.

**🔁 Como reproduzir**

grep -rn 'F4.*v1\.0' README.md PRD.md Arch/Plano/README.md

**✅ Exemplo de correção**

```
README.md e PRD.md são do BE-F5-010 (já listados em Arquivos); Plano/README.md:30 pode trocar 'F4 Maturidade e v1.0' por 'F4 Maturidade'.
```

**🧪 Testes de regressão**

n/a

**🔎 Validação**

grep no worktree.

---

### [B3] Nomes T13/T14 iguais em RFC-0014 e RFC-0017 com sentidos diferentes; sem FR no PRJ-03 para a F5  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** leitura cruzada
- **Área:** `Arch/RFC/RFC-0014-integracao-opentelemetry.md:205-206 · Arch/RFC/RFC-0017-dashboards-grafana-e-stack-local.md:268-269 · Arch/Projeto/PRJ-03_ESPECIFICACAO_FUNCIONAL.md:137`

**📋 Descrição**

RFC-0014 T13/T14 (evidência, lista fechada) e RFC-0017 T13/T14 (README roda, dados reais) coincidem em nome; as tarefas BE-F5-008 e BE-F5-009 citam 'T13' e 'T14' sem dizer de qual RFC em alguns pontos. PRJ-03 ganha a linha da F5 'nenhum FR novo': coerente com ADR-0026, mas o projeto não tem requisito rastreável para os dashboards.

**💥 Impacto**

Ambiguidade de referência.

**🔁 Como reproduzir**

grep -n 'T14' nas duas RFCs e em BE-F5-008.md

**✅ Exemplo de correção**

```
Citar sempre 'RFC-0017 T14' e 'RFC-0014 T14'; opcional: FR novo no PRJ-03 (decisão do owner).
```

**🧪 Testes de regressão**

n/a

**🔎 Validação**

Leitura.

---


## ❌ Descartados (falsos-positivos)

### [D1] Mapa código para painel não cobre os 22 códigos

- **Área:** `Arch/RFC/RFC-0017-dashboards-grafana-e-stack-local.md:191-212`

**Motivo:** Refutado: script confrontou as 22 chaves de report/catalog/en-US.json (sem '/' e sem 'messages') com as linhas da tabela de RFC-0017: diferença vazia.

---

### [D2] Versões de imagem inexistentes

- **Área:** `Arch/RFC/RFC-0017-dashboards-grafana-e-stack-local.md:142-150`

**Motivo:** Refutado: as cinco tags (collector-contrib 0.166.0, prometheus v3.16.0, loki 3.7.11, tempo 3.1.1, grafana 13.3.2) retornam HTTP 200 no Docker Hub em 2026-11-29; nenhuma é latest.

---

### [D3] Credencial real em examples/dashboards

- **Área:** `Arch/RFC/RFC-0017-dashboards-grafana-e-stack-local.md:228-233`

**Motivo:** Refutado: a stack não exige senha, portas só em 127.0.0.1, Grafana anônimo Viewer, T7 procura password/token/secret/apikey com valor; ressalva: o item Viewer em POST /api/ds/query segue [não verificado] com dono na BE-F5-008.

---

### [D4] Dependência para frente nas tarefas F5

- **Área:** `Tarefas/F5/*`

**Motivo:** Refutado: check_order.py verde; cadeia 001 a 010 linear, BE-F5-001 depende da BE-F4-008; BE-F5-008 usa make examples e tests/live já existentes; soma de estimativas 15 pd confere.

---

### [D5] ADR aceito alterado além de nota

- **Área:** `Arch/ADR/`

**Motivo:** Refutado: diffs de ADR-0016, 0020, 0022 são uma linha de nota cada; ADR-0026 mudou só o status e a nota de revisão depois do aceite.

---


---

## Veredito e conferências (acréscimo de AGENTS §5)

**Veredito: aprovado com ressalvas.** Nenhum achado crítico. As ressalvas A1 (gerador de R14 falha com o código atual), A2, A3, M2 e M3 devem ser tratadas ou registradas antes de BE-F5-002, BE-F5-005 e do merge.

- Revisado: PR #82, branch `docs/F5-dashboards` (HEAD b843f8f), base `develop`; só acervo (`Arch/`); tarefas BE-F5-001 a 010.
- Validadores: `check_ids.py` OK (65 IDs registrados, 74 autodeclarados, 187 arquivos); `check_order.py` OK (70 tarefas, 69 dependências, 4 marcos); `check_tarefas.py` OK (70/70).
- Não rodados por pedido do owner (medição em curso): go build, go test, make, lint. Documentação de código (§7): não se aplica, sem código Go.
- Conferências próprias: 22 códigos de `report/catalog/en-US.json` = 22 linhas do mapa de RFC-0017; cinco tags de imagem com HTTP 200 no Docker Hub; ADRs aceitos só com nota; merge-tree com o PR #81 conflita em `Tarefas/F4/BE-F4-008.md`.
- Não conferido: fusão de RFC-0003 §5 R9 por inteiro; exemplares do SDK v1.47.0 (F7) e Prometheus (F2, F3), só lidos como afirmados no RFC; os `[não verificado]` do RFC-0017 têm dono nas tarefas (BE-F5-001 a 008), exceto o texto de R9 regra 1 (M2).
