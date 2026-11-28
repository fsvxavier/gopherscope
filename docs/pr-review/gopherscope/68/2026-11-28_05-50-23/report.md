# Code Review — PR #68

**PR:** [BE-F3-009: eventos de sessão pelo observador e rótulos de correlação](https://github.com/fsvxavier/gopherscope/pull/68)
**Merge:** `feat/BE-F3-009` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-28 05:50:23

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 5       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **7**.

---

## 🟡 Médio (2)

### [M1] EventStepEnd do passo analyze nunca é publicado  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão contra o Passo 1 da tarefa
- **Área:** `gopherscope.go:191 · event_test.go:60`

**📋 Descrição**

A tarefa (TestEventOrder) exige SessionStart, StepEnd(collect:*), StepEnd(analyze) e SessionEnd. O código só publicava os StepEnd dos passos de coleta (gancho StepDone). O observador do módulo OTel (BE-F3-010) não teria o span/métrica do passo de análise.

**💥 Impacto**

Observadores perdem a duração da análise; o contrato de RFC-0014 §4.1 (StepInfo.Name 'analyze') fica sem uso.

**🔁 Como reproduzir**

Rodar uma sessão com WithObserver e listar os eventos: não havia StepEnd com Step.Name == "analyze".

**✅ Exemplo de correção**

```
CORRIGIDO no commit 62c7307: depois de s.analyze, sem erro e com observadores, publica Event{Kind: EventStepEnd, Step: &StepInfo{Name: "analyze", Start, End}} antes do defer que publica o fim.
```

**🧪 Testes de regressão**

TestEventOrder agora confere que o penúltimo evento é StepEnd(analyze).

**🔎 Validação**

Leitura do código e execução de go test -race -run 'Event|Observer' (verde após a correção).

---

### [M2] Godoc do WithObserver diz que o observador roda na goroutine da sessão, mas EventDenied roda na goroutine da requisição, de forma concorrente e síncrona  ·  🟡 Médio · P2

- **Estado:** Latente
- **Origem:** foco de concorrência do observador
- **Área:** `options.go:50-56 · httpapi/auth.go:49-61 · gopherscope.go:253`

**📋 Descrição**

EventDenied é publicado dentro do handler HTTP (notifyDenied -> Scope.denied -> publish), em N goroutines ao mesmo tempo, e antes de qualquer sessão. A documentação só falava da goroutine da sessão. Como a chamada é síncrona (RFC-0014 §4.3, sem goroutine nem timeout, ADR-0006), um observador lento atrasa a resposta 403/409/429.

**💥 Impacto**

Observador que não é seguro para uso concorrente corrompe estado ao receber negações em paralelo; um observador lento amplia o custo de requisições não autorizadas.

**🔁 Como reproduzir**

WithObserver com um mapa sem lock, e 50 requisições sem autorização em paralelo.

**✅ Exemplo de correção**

```
CORRIGIDO o texto no commit 62c7307: o godoc agora diz que EventDenied roda na goroutine da requisição, que fn deve ser seguro para uso concorrente e que um fn lento atrasa a sessão ou a recusa. O custo síncrono segue como decisão registrada em RFC-0014 §10.1.
```

**🧪 Testes de regressão**

TestDeniedBusyAndRateLimited já cobre os três motivos; sugere-se um teste com -race e 20 negações concorrentes (não escrito).

**🔎 Validação**

Leitura de httpapi/auth.go e options.go.

---

## 🔵 Baixo (5)

### [B1] Faltava TestStepInfo (passo pulado gera StepEnd com Skipped)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão contra o Passo 1 da tarefa
- **Área:** `event_test.go`

**📋 Descrição**

O teste nomeado na tarefa não existia; só o Start <= End era conferido dentro de TestEventOrder.

**💥 Impacto**

O caminho Skipped de CollectWith (skippedOf) ficava sem prova.

**🔁 Como reproduzir**

Sessão com RecentTrace e sem flight recorder.

**✅ Exemplo de correção**

```
CORRIGIDO: TestStepInfo (commit 62c7307) usa uma receita com trace sem WithFlightRecorder e confere StepEnd 'collect:trace' com Skipped preenchido e Start <= End.
```

**🧪 Testes de regressão**

TestStepInfo.

**🔎 Validação**

go test -race -run TestStepInfo: passa.

---

### [B2] Entrada de examples/analyze-offline regravada sem necessidade; README ficou com números velhos  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** exemplos regravados
- **Área:** `examples/analyze-offline/input/cpu.pb.gz · examples/analyze-offline/README.md:27,46`

**📋 Descrição**

tools/examples/record.sh recolhe a entrada ao vivo a cada execução (-collect), então input/cpu.pb.gz mudou (99% virou 100%, flat_share 0,9907 virou 0,9953), mas o README continuou citando 99% e 0,9907. A saída offline é determinística; só os limiares novos precisavam entrar.

**💥 Impacto**

Texto do README em desacordo com a saída gravada; diff grande sem relação com a tarefa.

**🔁 Como reproduzir**

bash tools/examples/record.sh analyze-offline.

**✅ Exemplo de correção**

```
CORRIGIDO: entrada restaurada de develop e saída regravada só com -record (sem -collect). O diff do exemplo contra develop agora é só analysis.max_exemplars e analysis.min_exemplar_share.
```

**🧪 Testes de regressão**

TestReadmeCommands do exemplo passa com a entrada original.

**🔎 Validação**

go test no módulo do exemplo: ok; git diff develop -- examples/analyze-offline.

---

### [B3] Aviso R11 genérico em vez do texto da tarefa  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** comparação com o Passo 6
- **Área:** `report/catalog/*.json:178 · gopherscope.go:320`

**📋 Descrição**

A tarefa cita 'correlação com trace indisponível para o perfil heap'. O catálogo traz uma frase única que lista todos os perfis sem rótulo (heap, allocs, block, mutex, threadcreate, trace), emitida uma vez. É coerente com R11 e com 'uma vez'; só difere da literal.

**💥 Impacto**

Nenhum impacto funcional; o texto deixa de nomear o perfil exato do achado.

**🔁 Como reproduzir**

Relatório com achado de heap.

**✅ Exemplo de correção**

```
Opcional: um aviso por perfil sem rótulo presente.
```

**🧪 Testes de regressão**

TestNoLabelNoList cobre o booleano; sugere-se conferir a mensagem no relatório.

**🔎 Validação**

Leitura do catálogo e de attachExemplars.

---

### [B4] Pacote raiz com tag integration chegava a 29,5 s de 30 s  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** execução de make integration
- **Área:** `exemplar_integration_test.go · integration_test.go`

**📋 Descrição**

go test -tags=integration -race do pacote raiz mede 28 a 29,5 s, perto do -timeout 30s de AGENTS.md §2. TestExemplarsIntegration usa janela de 1 s para não piorar.

**💥 Impacto**

Falha intermitente por timeout em máquina lenta ou no CI.

**🔁 Como reproduzir**

make integration em máquina carregada.

**✅ Exemplo de correção**

```
MITIGADO no commit 9ae8baa (janela de 1 s). Recomenda-se mover os testes ao vivo do raiz para um pacote separado.
```

**🧪 Testes de regressão**

Nenhum novo.

**🔎 Validação**

Tempo medido por go test -v.

---

### [B5] Arquivos fora de Arquivos: da tarefa, e testes com outro nome  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** conferência do Definition of Done
- **Área:** `collector/session.go · gopherscope.go · httpapi/{auth,handler,routes,service}.go · report/catalog · examples/** · internal/testprog/hotpath/labeled.go · exemplar_integration_test.go`

**📋 Descrição**

Justificados: collector/session.go (CollectWith e Hooks, passo 3 da tarefa), gopherscope.go e httpapi/* (Lacuna 1 da tarefa e RFC-0014 §10.1), catálogo (aviso R11), examples/** (limiares novos no relatório, 62 saídas), labeled.go (cobaia rotulada, em arquivo próprio para a linha marcada de main.go não mudar). report/finding.go e finding.tmpl não mudaram: Exemplar e o cartão já existiam. TestExemplarJSONGolden e TestExemplarInCard não existem com esse nome: o golden (report/testdata/report.golden.json, TestGolden) e o cartão (render/html/render_test.go:191) já cobrem o campo.

**💥 Impacto**

Rastreabilidade da entrega.

**🔁 Como reproduzir**

—

**✅ Exemplo de correção**

```
—
```

**🧪 Testes de regressão**

—

**🔎 Validação**

git diff --name-only develop...HEAD.

---


## ❌ Descartados (falsos-positivos)

### [D1] Corrida entre fim de sessão e cancelamento

- **Área:** `gopherscope.go:150-175`

**Motivo:** Refutado: began só muda dentro de Hooks.Started, na goroutine da sessão; o defer único com recoverPanic roda depois e publica exatamente um SessionEnd (TestOneEndAlways, -count=20 com -race limpos).

---

### [D2] Vazamento de linha de comando, variáveis de ambiente ou rótulos sensíveis nos eventos

- **Área:** `event.go`

**Motivo:** Refutado: Event só leva ids, receita, gatilho, Parent, Step, Report e Reason; os rótulos dos exemplares passam pela máscara de analysis.Load (MaskedKeys) antes de Exemplars (TestExemplarMasked).

---

### [D3] OTel no módulo raiz

- **Área:** `go.mod`

**Motivo:** Refutado: go list -deps ./... | grep -c go.opentelemetry.io = 0 e TestNoOTelInRoot verde.

---

### [D4] Custo de CollectWith com hooks nulos

- **Área:** `collector/session.go:105-130`

**Motivo:** Refutado: sem observador, hooks é o valor zero; só há dois time.Now por passo, e endEvent retorna antes de alocar (began=false). TestNoObserver confere 0 alocações em publish.

---


## Veredito e verificação (AGENTS.md §5)

**Veredito: aprovado com ressalvas.** Revisado: PR #68, branch `feat/BE-F3-009`, tarefa BE-F3-009, commits `3e65f62` a `df97ef7` mais as correções `62c7307` e `9ae8baa` (ainda sem push).

Resultado dos comandos (worktree `gopherscope-wt/BE-F3-009`):

- `make build test lint archtest doc-check acervo-check`: ok (0 issues; check_ids, check_order e check_tarefas verdes).
- `make coverage-check`: cobertura 98,6% (limiar 98%). `make rbcheck`: 22 códigos, 22 guias. `make tidy-check`: ok.
- `go list -deps ./... | grep -c '^go.opentelemetry.io'`: 0.
- `go test -race -timeout 30s -run 'TestOneEndAlways|TestExemplarOrder' -count=20 . ./analysis/`: ok.
- `make integration` (inclui o novo `TestExemplarsIntegration`, cobaia hotpath com `trace_id=heavy` 4x e `light` 1x): ok, 4 min 55 s.
- Conferência de documentação (§7): todo arquivo novo tem cabeçalho e godoc; `make doc-check` ok. Regras de detector: não há detector novo.

Ressalvas abertas: M2 (custo síncrono do observador na recusa HTTP, só documentado), B3 e B4. Sem diferença de contrato com RFC-0014 além das registradas em §10.1.
