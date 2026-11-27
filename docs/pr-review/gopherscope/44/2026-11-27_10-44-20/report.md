# Code Review — PR #44

**PR:** [BE-F3-007: detectores rt.gc_latency, rt.sched_latency e conc.low_parallelism](https://github.com/fsvxavier/gopherscope/pull/44)
**Merge:** `feat/BE-F3-007` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 10:44:20

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **2**.

---

## 🔵 Baixo (2)

### [B1] Nota de evidência e motivo not_evaluated em português, contra a convenção em inglês  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Padrões (RFC-0004 §10.1, 2026-11-26)
- **Área:** `detector/rt/summary.go:20 · detector/rt/gc.go:87 · detector/rt/sched.go:46`

**📋 Descrição**

O Note da evidência e o motivo de NotEvaluable vão no JSON e não passam pelo catálogo; RFC-0004 §10.1 os fixa em inglês e todos os outros detectores seguem. Os três pontos de rt estavam em português ('trace lido em parte', 'colete allocs...', '%d esperas, abaixo de...'). O texto em português vinha do próprio RFC-0008 §10.1 (nota de rt.gc_latency), então havia conflito entre dois RFCs.

**💥 Impacto**

JSON com idiomas misturados; nenhuma regra de detecção afetada.

**🔁 Como reproduzir**

grep -n 'lido em parte\|colete allocs\|esperas, abaixo' detector/rt/*.go

**✅ Exemplo de correção**

```
summary.go: "trace read in part: %s"; gc.go: "collect allocs in the same session to point at the allocator"; sched.go: "rt.sched_latency: %d waits, below rt.sched_min_samples (%d)". RFC-0008 §10.1 ganha a entrada que registra a troca.
```

**🧪 Testes de regressão**

Os testes existentes só conferem Note != "" ou Contains 'approximate'; nenhum depende do texto antigo.

**🔎 Validação**

CORRIGIDO nesta rodada (commit na branch). make test lint doc-check acervo-check verdes depois da troca.

---

### [B2] Mutante sobrevive em originProgram (negação do predicado de origem)  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** make mutation PKG=./detector/rt/
- **Área:** `detector/rt/summary.go:51`

**📋 Descrição**

CONDITIONALS_NEGATION em originProgram (b.Origin(fn) != OriginRuntime) sobrevive: os testes de diluição (TestParallelRuntimeWaitNoDilution) passam closures ao parallelFindings, não passam pelo Bundle real. A eficácia geral é 0,83 e o gate do pacote está 'ok'.

**💥 Impacto**

Uma inversão do predicado no caminho real do Bundle passaria nos testes unitários; o teste de integração ao vivo o cobriria em parte.

**🔁 Como reproduzir**

make mutation PKG=./detector/rt/ (o conjunto de sobreviventes varia entre execuções: 7 numa, 1 em outra).

**✅ Exemplo de correção**

```
Teste de Detect() com Bundle montado cujo TopWaits tem uma espera só de runtime e outra de programa, conferindo wait_share.
```

**🧪 Testes de regressão**

O teste sugerido.

**🔎 Validação**

Saída do gremlins desta rodada; gate verde, por isso Baixo e não bloqueante.

---


## ❌ Descartados (falsos-positivos)

### [D1] Atribuição de rt.sched_latency varia (nearest com local, user sem local)

- **Área:** `detector/rt/sched.go:64-69`

**Motivo:** Coerente com DER-02 §3: nearest quando há proxy de local (lacuna da tarefa BE-F3-007), user com local vazio sem quadro de usuário (nota de 2026-11-27 em DER-02 e RFC-0008 §10.1), como cpu.gc_pressure.

---

### [D2] Falha intermitente única de internal/rtlive (B2 da rodada 1)

- **Área:** `internal/rtlive`

**Motivo:** Não reproduzida: make integration e mais 3 execuções com -count=1 passaram (detector/rt e internal/rtlive). Sem causa identificada; fica como risco residual de flakiness de cobaia ao vivo.

---

