# Code Review — PR #87

**PR:** [BE-F5-002: evidência como métrica no integrations/otel](https://github.com/fsvxavier/gopherscope/pull/87)
**Merge:** `feat/BE-F5-002` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-30 10:04:48

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 1       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **2**.

---

## 🟠 Alto (1)

### [A1] Limiar de evidência em nanossegundos gravado sem conversão para segundos  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** revisão R14 (ns para s)
- **Área:** `integrations/otel/evidence.go:68-72 · integrations/otel/evidence_names.go (rt.sched_latency/runnable_wait_p99)`

**📋 Descrição**

recordEvidence dividia por 1e9 apenas o valor; o ponto threshold ia cru ao gauge .duration (unidade s). Só rt.sched_latency/runnable_wait_p99 é nanoseconds com threshold true; o limiar padrão rt.sched_p99 é 10e6 ns (detector/rt/thresholds.go:22).

**💥 Impacto**

O ponto threshold saía com 1e7 'segundos' ao lado de um value de 0,02 s: erro de 10^9 em painel e alerta que compare valor e limiar.

**🔁 Como reproduzir**

evFinding("rt.sched_latency","runnable_wait_p99","nanoseconds",20e6,10e6) e ler o gauge .duration: threshold = 1e+07.

**✅ Exemplo de correção**

```
scale := 1.0; if entry.unit == "nanoseconds" { scale = 1e9 }; g.Record(ctx, e.Value/scale, ...); g.Record(ctx, e.Threshold/scale, ...)
```

**🧪 Testes de regressão**

TestEvidenceDurationThresholdSeconds (novo): value 0,02 e threshold 0,01. Falha sem a correção (prova negativa feita).

**🔎 Validação**

Corrigido e commitado nesta revisão; go test -race do módulo verde, cobertura 100%.

---

## 🔵 Baixo (1)

### [B1] Texto de RFC-0014 §10.1 diz que nenhum caso sintético emite as 6 entradas unverified  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** conferência dos unverified
- **Área:** `Arch/RFC/RFC-0014-integracao-opentelemetry.md §10.1 (2026-11-30) · integrations/otel/evidence_names.go`

**📋 Descrição**

Testes unitários de detector emitem 5 das 6: core_fraction (detector/cpu/busyloop_test.go:34), runtime_lock_delay (detector/conc/mutex_test.go:295), waiter (mutex_test.go:186), wait_minutes (detector/ioint/extcall_test.go:56), block_delay (detector/ioint/pool_test.go:82). Só inuse_retained não aparece em teste. As entradas estão corretas; a justificativa era imprecisa.

**💥 Impacto**

Documentação imprecisa; nenhum efeito em runtime. O gate (ii) só cobre perfis gravados, o que é a regra da RFC.

**🔁 Como reproduzir**

grep das métricas em detector/**/*_test.go.

**✅ Exemplo de correção**

```
Frase do RFC corrigida nesta revisão para citar as cinco métricas cobertas por caso sintético e inuse_retained como a única sem teste.
```

**🧪 Testes de regressão**

Nenhum; documentação. Opcional: cobrir inuse_retained por caso sintético em BE-F5 posterior.

**🔎 Validação**

Leitura dos testes citados.

---


## ❌ Descartados (falsos-positivos)

### [D1] Cardinalidade aberta pelo código ou pela métrica

- **Área:** `integrations/otel/evidence.go:44-75`

**Motivo:** Os atributos só são gravados depois de evidenceFor(code,metric) casar com a lista fechada; função, arquivo e linha não entram.

---

### [D2] SDK ou exportador no código de produção do módulo

- **Área:** `integrations/otel`

**Motivo:** grep sem import de otel/sdk nem otlp fora de _test; só API (ADR-0016).

---

### [D3] Teste de archtest não falha de verdade

- **Área:** `internal/archtest/evidence_list_test.go`

**Motivo:** Prova negativa: remover cum_share, remover unverified de busy_loop e marcar unverified numa entrada emitida; os três casos falham com mensagem clara.

---

