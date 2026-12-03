# Code Review — PR #69

**PR:** [BE-F3-010: módulo integrations/otel com spans, métricas, logs e rótulos de trace](https://github.com/fsvxavier/gopherscope/pull/69)
**Merge:** `feat/BE-F3-010` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-28 10:05:07

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 5 | —                             |

Total de achados confirmados: **4**.

---

## 🔵 Baixo (4)

### [B1] Cobertura do módulo integrations/otel em 95,1% (< 98% de PRJ-08)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** QA / cobertura
- **Área:** `integrations/otel/observer.go:145 · metrics.go:40,54 · traces.go:43 · logs.go:65 · labels.go:110`

**📋 Descrição**

Ramos sem teste: fim de sessão sem relatório, id de sessão repetido, instrumento nulo (findings e denied), abandono sem span, fallback de titleEN e pilha curta em goid.

**💥 Impacto**

Abaixo da meta de 98% de PRJ-08; ramos de borda do RFC-0014 §7 sem prova.

**🔁 Como reproduzir**

go test -race -coverprofile=c.out ./... em integrations/otel (antes da correção: 95,1%).

**✅ Exemplo de correção**

```
CORRIGIDO neste review (commit dbef334): coverage_test.go com TestEndWithoutReport, TestDuplicateSessionAbandoned, TestAbandonWithoutTraces, TestNilInstruments, TestTitleFallback, TestParseGoid; goid separado em parseGoid(stack) para testar a pilha curta.
```

**🧪 Testes de regressão**

Os seis testes novos; cobertura do módulo agora 100,0%.

**🔎 Validação**

go test -race -cover: 100.0% de integrations/otel e de otelscopetest.

---

### [B2] Restauração dos rótulos vale só se End roda na goroutine do Start; a goroutine original fica rotulada se o End vier de outra  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** go-concurrency-safety
- **Área:** `integrations/otel/labels.go:94-101`

**📋 Descrição**

span.End compara goid() com o gid gravado no Start e só então chama pprof.SetGoroutineLabels(prev). Se o span termina em outra goroutine (padrão assíncrono), a goroutine de origem mantém trace_id/span_id até o próximo SetGoroutineLabels, e a outra não é alterada.

**💥 Impacto**

Num pool de goroutines reutilizadas, o exemplar de CPU pode apontar para um trace já encerrado. Comportamento documentado no godoc de End e coberto por TestEndOtherGoroutine; é a limitação que RFC-0014 R8 aceita.

**🔁 Como reproduzir**

Start numa goroutine A, End numa goroutine B, depois A executa trabalho de outra requisição sem rotular.

**✅ Exemplo de correção**

```
Sem mudança de código. Opcional: registrar a limitação no guia de Arch/Runbooks (rótulos de trace) para quem encerra spans em outra goroutine.
```

**🧪 Testes de regressão**

TestEndOtherGoroutine (já existe) garante que B não é alterada.

**🔎 Validação**

Leitura de labels.go e de TestEndOtherGoroutine; o teste falha se o gid for removido, pois filhos herdam os rótulos do pai e SetGoroutineLabels(prev) mudaria os rótulos de B.

---

### [B3] Restauração usa o contexto do Start, não os rótulos reais da goroutine  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** go-concurrency-safety
- **Área:** `integrations/otel/labels.go:36-39,66-78`

**📋 Descrição**

prev é o ctx passado ao Start. Se a goroutine tem rótulos herdados (go func criada em código rotulado) que não estão nesse ctx, o End os substitui pelo conjunto do ctx.

**💥 Impacto**

Rótulos herdados e ausentes do ctx são perdidos após o End. Já registrado como shortcut no código (o runtime não expõe leitura dos rótulos).

**🔁 Como reproduzir**

goroutine filha de código rotulado com tenant=x, Start com context.Background(), End: o tenant some.

**✅ Exemplo de correção**

```
Sem mudança: shortcut documentado, exige API do runtime que não existe.
```

**🧪 Testes de regressão**

TestLabelsRestored cobre o caso em que ctx e goroutine coincidem.

**🔎 Validação**

Leitura do código e do comentário shortcut.

---

### [B4] T6 prova o exemplar por Scope.Analyze, não por sessão cpu-high com o observador ativo  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Aceite BE-F3-010 (diferença 5 do implementador)
- **Área:** `integrations/otel/labels_integration_test.go:66-95`

**📋 Descrição**

O aceite pede cobaia hotpath com duas rotas e o trace mais pesado em primeiro. O teste prova isso com perfil real colhido, rótulos de NewTracerProvider e análise real: Exemplars[0] é o trace da rota pesada (passou com -tags=integration). Não prova a sessão com o observador emitindo eventos ao mesmo tempo (o rótulo SelfLabel do observador não é exercitado ali).

**💥 Impacto**

A essência do aceite (ordem dos exemplares) está provada; a interação sessão+observador+rótulos fica coberta só por testes separados (observer_test.go e BE-F3-009).

**🔁 Como reproduzir**

go test -tags=integration -race -run TestEndToEndExemplar ./... em integrations/otel.

**✅ Exemplo de correção**

```
Aceitável como está; diferença deve constar na entrega. Se o owner exigir, um teste de sessão cpu-high exige o recipe no módulo raiz.
```

**🧪 Testes de regressão**

TestEndToEndExemplar, mais TestSessionTelemetry.

**🔎 Validação**

Execução: --- PASS: TestEndToEndExemplar (2.04s).

---


## ❌ Descartados (falsos-positivos)

### [D1] Remover goid()/runtime.Stack

- **Área:** `integrations/otel/labels.go:105`

**Motivo:** Necessário: sem ele End em outra goroutine chama SetGoroutineLabels(prev) nela e altera os rótulos, o que TestEndOtherGoroutine proíbe. goid só roda em span amostrado e raiz local (Start) e em End de span rotulado; buffer de 64 bytes, custo de ordem de 1 us por requisição amostrada. Mantido.

---

### [D2] Mapa de sessões ilimitado

- **Área:** `integrations/otel/observer.go:171-234`

**Motivo:** Limitado a 64 (maxSessions), com evicção do mais antigo com erro abandoned e duplicata tratada; TestSessionMapBounded (10 mil starts) passa.

---

### [D3] Cardinalidade, catálogo, SDK no módulo, span de sessão como filho

- **Área:** `integrations/otel/metrics.go · traces.go · observer_test.go`

**Motivo:** T9, T7, T8 e T2 têm testes que passam; go list -deps com sdk/exporters = 0; raiz com go.opentelemetry.io = 0; WithNewRoot + WithLinks.

---

### [D4] Wrapper de span não embute embedded.Span

- **Área:** `integrations/otel/labels.go:81-89`

**Motivo:** trace.Span já traz embedded.Span (go doc); embutir os dois tornaria o método não exportado ambíguo. Explicado no godoc; TestWrapperImplementsSpan passa.

---

### [D5] Arquivos fora de Arquivos: (Makefile, CI, .golangci.yml, otelscopetest)

- **Área:** `Makefile · .github/workflows/ci.yml · integrations/otel/.golangci.yml · otelscopetest`

**Motivo:** Justificados: o CI é pedido pelo Passo 8; Makefile (lint, tidy-check, alvo integrations) e .golangci.yml replicam o padrão dos satélites; otelscopetest é pedido na seção Arquivos. RFC-0014 §10.1 traz as assinaturas v1.47.0.

---

