# Code Review — PR #98

**PR:** [BE-F5-013: local de rt.sched_latency pela pilha das esperas prontas e exemplo problem-rt-sched-latency](https://github.com/fsvxavier/gopherscope/pull/98)
**Merge:** `feat/BE-F5-013` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-01 16:24:57

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 3       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 8 | —                             |

Total de achados confirmados: **6**.

---

## 🟡 Médio (3)

### [M1] Espera pronta vinda de bloqueio não herda o motivo do bloqueio: o filtro runtimeWait é código morto nesse ramo  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco de revisão: esperas do runtime contando para o local; Passo 5 e 7 da tarefa
- **Área:** `tracex/summary.go:379-387 · tracex/summary.go:391-402 · tracex/summary_units_test.go:TestTopRunnable`

**📋 Descrição**

O Passo 5 da tarefa manda que a entrada de G3 (Waiting->Runnable) herde também o motivo do bloqueio, 'para o filtro do runtime valer'. A implementação (readyStack) herda só a pilha; readyWait.reason recebe o motivo da transição, que em Waiting->Runnable é vazio. addRunnable então chama runtimeWait(""), que nunca é verdadeiro. Uma espera de 'system goroutine wait' ou 'GC ...' com pilha que tenha um quadro fora de runtime.* entra em TopRunnable com Reason vazio e pode decidir o local. O filtro por pilha só de runtime.* cobre o caso comum, e por isso o teste do runtime em TestTopRunnable usa um Running->Runnable com motivo 'system goroutine wait', que não ocorre num trace real. A entrada de 2026-12-01 do RFC-0008 §10.1 (b) afirma que esperas com motivo do runtime saem de TopRunnable; para o ramo Waiting isso não é verdade.

**💥 Impacto**

Local de rt.sched_latency pode apontar quadro de goroutine do runtime ou da coleta que tenha um quadro de usuário na pilha; a entrada de TopRunnable perde o motivo (Reason vazio) na apresentação. Pouco provável com os traces gravados, mas é divergência da especificação e da afirmação do RFC.

**🔁 Como reproduzir**

go test com: a.goroutine(1, Running, Waiting, 0, "system goroutine wait", pilhaDeUsuario); a.goroutine(1, Waiting, Runnable, 10, "", Stack{}); a.goroutine(1, Runnable, Running, 50, "", Stack{}); a.summary().TopRunnable devolve 1 entrada {Reason:"" Total:40ns} com a pilha de usuário (sonda temporária, removida). Esperado pela tarefa: nenhuma entrada.

**✅ Exemplo de correção**

```
readyStack passa a devolver tambem o motivo: if o, ok := a.open[id]; ok { return o.w.Reason, o.w.Stack }; readyWait.reason recebe esse motivo quando from == GoWaiting. TestTopRunnable: o caso Waiting->Runnable espera Reason "sync" (hoje espera "") e um caso novo com bloqueio 'system goroutine wait' + pilha de usuario espera TopRunnable vazio.
```

**🧪 Testes de regressão**

TestTopRunnable com bloqueio de motivo do runtime e pilha de usuario, no ramo Waiting->Runnable, esperando exclusao; asserir Reason herdado na entrada de bloqueio comum.

**🔎 Validação**

Repro empirico com sonda temporaria (saida acima) e leitura de summary.go:379-402 contra o Passo 5/7 da tarefa. Nao foi corrigido por mim (codigo de producao fora do meu papel); o teste que o cobre nao foi commitado porque falharia.

---

### [M2] README do otel-demo (3 idiomas) e comentário de demo_test.go ainda descrevem o proxy ('espera mais próxima', confiança baixa, AttributionNearest)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco de revisão: otel-demo, Passo 14; nenhum proxy sobrando
- **Área:** `examples/otel-demo/README.md:58 · examples/otel-demo/README.pt-BR.md:57 · examples/otel-demo/README.es-ES.md:59-60 · examples/otel-demo/demo_test.go:145-146`

**📋 Descrição**

O Passo 14 tira o truque dos 16 grupos (feito em demo_rt.go e na entrada de RFC-0017 §10.1), mas os três README seguem dizendo que 'rt.sched_latency aponta a espera mais próxima do programa, com confiança baixa'. Hoje a atribuição é user, a confiança é medium e o local é a função da carga. O comentário de demo_test.go cita AttributionNearest e ConfidenceLow, que a regra não produz mais. A tarefa lista esses README e demo_test.go em Arquivos (condicionais do Passo 14) e o foco de revisão proíbe sobra do proxy.

**💥 Impacto**

Documentação do exemplo contradiz o produto e o RFC; leitor espera confiança baixa e local aproximado. O aceite 'nenhum approximate location ou proxy sobrando' fica cumprido só para o código e para o grep literal.

**🔁 Como reproduzir**

grep -n 'espera mais pr\|nearest wait\|espera más cercana\|AttributionNearest' examples/otel-demo/README*.md examples/otel-demo/demo_test.go

**✅ Exemplo de correção**

```
Trocar a frase por: rt.sched_latency aponta a função da carga (a de maior tempo de espera pronta), com atribuição user e confiança do catálogo; e o comentário do teste por: o local é a função da carga em demo*.go, e o teste não compara a linha.
```

**🧪 Testes de regressão**

TestReadmeSections e o validador de idiomas já existentes seguem verdes; make examples (o dono roda) confere o otel-demo.

**🔎 Validação**

Leitura dos três README e de demo_test.go; o output/ do otel-demo não tem o achado rt.sched_latency (a sessão gravada não coleta o trace), então não está desatualizado.

---

### [M3] Limitação aceita: o p99 conta esperas de goroutines do runtime e da coleta, e o local vem só das esperas com quadro de usuário (risco de falso positivo em produção)  ·  🟡 Médio · P2

- **Estado:** Latente
- **Origem:** Foco extra de System Design
- **Área:** `detector/rt/sched.go:51 · Arch/RFC/RFC-0008-execution-trace.md:179 (entrada 2026-12-01 (e))`

**📋 Descrição**

O histograma RunnableWait soma todas as esperas prontas, inclusive as de goroutines do runtime e da coleta do trace (medido na tarefa: 69 de 70 esperas acima de 10 ms, no -fixed antigo). Com o piso rt.sched_min_samples = 100, a decisão é p99 > 10 ms: 2 esperas lentas em 100 amostras bastam. Em produção, um serviço com pouca atividade e CPU saturada por pouco tempo, ou um contêiner com cota de CPU (throttling CFS), tem esperas prontas longas de goroutines que não são da aplicação. O achado dispara com confiança medium e aponta a função que ocupa o processador, não quem espera. Fatores que reduzem o risco: o disparo exige amostra mínima, a janela é de uma sessão, o problema é real (a latência de agendamento existe) e a severidade é média. Fatores que aumentam: a atribuição user e a confiança medium passam a mensagem de precisão que a regra não tem.

**💥 Impacto**

Falso positivo de severidade média ou local enganoso (carga em vez de vítima) em serviços saturados; sem perda de dados nem segurança. Não bloqueia o merge; a regra não foi mudada, conforme o pedido.

**🔁 Como reproduzir**

Placar do RFC-0008 §10.1: 8 de 30 execuções do -fixed antigo dispararam por esperas do runtime; o -fixed novo (GOMAXPROCS-1) só tira a causa na cobaia e no exemplo, não na regra.

**✅ Exemplo de correção**

```
Tarefa futura, decisão do owner: ou excluir do histograma as esperas de goroutines do runtime e da coleta (exige origem da goroutine no accumulator, ou filtro por pilha) ou rebaixar a confiança quando a maior parte do tempo de espera vier de goroutines sem quadro de usuário, ou subir rt.sched_min_samples. Antes disso, manter o item no runbook (já está, passo 4).
```

**🧪 Testes de regressão**

Quando houver tarefa: cobaia com tráfego leve e GOMAXPROCS saturado por rajada curta que não deve disparar.

**🔎 Validação**

Leitura de sched.go e das entradas do RFC-0008 §10.1; medições do próprio RFC. Avaliação de System Design, sem medição nova minha além do placar.

---

## 🔵 Baixo (3)

### [B1] Registro afirma que min(bound, Max) não muda a decisão; só vale para limiar em limite de balde  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco de revisão: Quantile sem mudar disparo
- **Área:** `Arch/RFC/RFC-0008-execution-trace.md:181 (item (d)) · tracex/histogram.go:44`

**📋 Descrição**

O RFC diz que, no limiar padrão de 10 ms, a decisão não muda, e generaliza 'min(bound,Max) só reduz o p99'. No padrão é verdade (qualquer amostra acima de 10 ms vale mais que 10 ms). Com limiar fora de limite de balde (por exemplo 50 ms, configurável por WithThresholds) uma amostra de 30 ms num balde que acaba em 100 ms dispara antes e não dispara agora. É melhoria de exatidão, mas é mudança de decisão, e o texto 'sem mudar a regra de disparo' pode induzir a erro. Só rt.sched_latency usa Quantile (conc.low_parallelism e rt.gc_latency não), e o limiar padrão de 10 ms está intacto.

**💥 Impacto**

Documental; nenhum teste de limiar customizado cobre a mudança.

**🔁 Como reproduzir**

Histograma com 100 amostras de 30 ms e p99 = 50 ms: antes, Quantile = 100 ms e dispara; depois, 30 ms e não dispara.

**✅ Exemplo de correção**

```
Acrescentar ao item (d) do RFC: com limiar fora de limite de balde, o disparo pode deixar de ocorrer quando o máximo ficar abaixo do limiar. Opcional: caso em TestSchedDispara/TestSchedLimiarCustom.
```

**🧪 Testes de regressão**

Caso de tabela com limiar de 50 ms e amostras de 30 ms esperando nenhum achado.

**🔎 Validação**

Leitura de histogram.go e sched.go:51; grep de .Quantile( em código de produção.

---

### [B2] Testes do Passo 5 que faltavam: poda e Warning da tabela nova, filtro do runtime antes do corte (completados nesta rodada)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Testes da tarefa x diff
- **Área:** `tracex/summary_units_test.go (commit 7542e40)`

**📋 Descrição**

A tarefa pede TestRunnableTableBounded e o caso de 25 entradas só de runtime.* antes do corte; o PR trazia só TestTopRunnable e TestQuantileNotAboveMax. Os testes foram escritos e estão verdes (cobertura de tracex 100%). Continuam fora: o teste de memória constante dos dois constmem_*_test.go cobrir a tabela nova (os arquivos só definem o tamanho do trace; a tabela é limitada por maxEntries, agora provado por TestRunnableTableBounded) e os nomes TestAccumulatorRunnableStacks e TestSchedLocationIgnoresTopWaits do Passo 5/9 (a cobertura equivalente está em TestTopRunnable e TestSchedLocation).

**💥 Impacto**

Sem o teste, a poda da tabela nova e a contagem no Warning (RFC-0008 §3, §5 R5) não tinham prova.

**🔁 Como reproduzir**

Remover a chamada pruneTable de tableWait: TestRunnableTableBounded falha.

**✅ Exemplo de correção**

```
Ja aplicado no commit 7542e40.
```

**🧪 Testes de regressão**

TestRunnableTableBounded, TestTopRunnableRuntimeBeforeCut.

**🔎 Validação**

go test -race -timeout 30s ./tracex/ verde, cobertura 100%.

---

### [B3] Linha 36 de main.go fixada no README do exemplo depende do ponto de preempção  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco de revisão: linha conferida em README que muda entre execuções
- **Área:** `examples/problem-rt-sched-latency/README.md:29-38 · examples/problem-rt-sched-latency/main.go:36`

**📋 Descrição**

O README confere sed -n '36p' main.go e o texto 'linha 36'. O local é a linha da maior espera pronta dentro de churn; a preempção assíncrona cai no laço de 16384 iterações (linha 36), e em 5 de 5 execuções com -race e em todos os traces do placar saiu 36. A linha 35 (condição do for) ou 34 poderia aparecer em outra versão de compilador ou carga. O teste TestProblemFound confere só função e arquivo, e TestReadmeCommands só a linha 36 do output gravado, não a execução ao vivo (a linha viva é conferida com main\.go:[0-9]+), então não há flake direto.

**💥 Impacto**

Baixo: a saída gravada e o README só mudam em make examples-record.

**🔁 Como reproduzir**

Rodar o binário 10 vezes e comparar a linha; 5 de 5 deram 36.

**✅ Exemplo de correção**

```
Nenhuma obrigatória; se a linha oscilar, trocar o texto por 'a linha do laço de churn'.
```

**🧪 Testes de regressão**

Os 10 de 10 do owner (make examples).

**🔎 Validação**

5 execuções com -race em processos separados, todas main.churn main.go:36.

---


## ❌ Descartados (falsos-positivos)

### [D1] Pilha do Waiting->Runnable perdida pelo delete do bloqueio

- **Área:** `tracex/summary.go:296-302`

**Motivo:** REFUTADO: readyStack roda no ramo to == GoRunnable, antes do delete(a.open, id) do ramo from == GoWaiting; TestTopRunnable cobre (entrada de 10 ns com a pilha do bloqueio).

---

### [D2] Tabela nova sem limite, poda ou aviso

- **Área:** `tracex/summary.go:395-420,471-476`

**Motivo:** REFUTADO: tableWait/pruneTable com maxEntries, evictedRun e linha de Warning própria; provado por TestRunnableTableBounded (nova).

---

### [D3] Quadro do runtime como local

- **Área:** `detector/rt/sched.go:78-100`

**Motivo:** REFUTADO: userFrame filtra pelo predicado de usuário; runtimeOnly tira pilhas só de runtime.* antes do corte; TestTopRunnableRuntimeBeforeCut (nova) e TestSchedNoUserWait. A exceção é M1.

---

### [D4] conc.low_parallelism ou rt.gc_latency mudaram

- **Área:** `tracex/summary.go`

**Motivo:** REFUTADO: TopWaits e a tabela a.waits seguem como antes; só rt.sched_latency chama Quantile; TestTopRunnable confere TopWaits intacto.

---

### [D5] Limiar, WithThresholds ou janela mudados no ramo ou no exemplo

- **Área:** `git diff`

**Motivo:** REFUTADO: nenhuma mudança em detector/thresholds, api só tracex.Summary (1 linha), janela do exemplo 2 s como o oversub; a correção é GOMAXPROCS-1 trabalhadores.

---

### [D6] 'approximate location' ou proxy sobrando

- **Área:** `código, testes, output*/, runbook`

**Motivo:** REFUTADO para código, testes, output* e runbook (grep literal vazio; só um t.Errorf que proíbe a nota). Restam os README e o comentário do otel-demo: ver M2. Também restam entradas históricas de RFC-0008 §10.1 de 2026-11-27, que a entrada nova declara substituídas.

---

### [D7] RESULTADO Gates

- **Área:** `worktree BE-F5-013`

**Motivo:** make lint: 0 issues em todos os módulos; doc-check ok; apicheck 11 módulos conferem; acervo-check ok (65 IDs, 73 tarefas, ordem ok); record-check ok (symcheck 6 catálogos em go1.26 e go1.27); go test -race -timeout 30s ./... na raiz em dois blocos (2m06 e 2m01), todos ok; cobertura tracex 100%, detector/rt 99,3%.

---

### [D8] RESULTADO Placar

- **Área:** `examples/problem-rt-sched-latency`

**Motivo:** Binário com -race, 5 execuções por modo em processos separados: defeito 5 de 5 com 'rt.sched_latency main.churn main.go:36'; -fixed 5 de 5 sem achado. TestLiveOversub -race -tags integration: 3 de 3 ok (5,0 a 5,3 s). Host: uptime 16:18, load 1,98/5,22/4,42 antes e 1,64/4,78/4,30 depois; docker ps: omniroute, bifrost, freellmapi-freellmapi-1 (a stack da BE-F5-008 não estava de pé).

---

