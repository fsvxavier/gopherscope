# Code Review — PR #44

**PR:** [BE-F3-007: rt.gc_latency, rt.sched_latency e conc.low_parallelism pelo execution trace](https://github.com/fsvxavier/gopherscope/pull/44)
**Merge:** `feat/BE-F3-007` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 09:24:45

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **4**.

---

## 🟡 Médio (2)

### [M1] Achado sem local (rt.gc_latency sem allocs; rt.sched_latency sem quadro de usuário) sem exceção registrada em DER-02 §3 nem em RFC-0008 §10.1  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco 2 / PRJ-04 §6
- **Área:** `detector/rt/gc.go:80-87 · detector/rt/sched.go:59-65 · Arch/DER/DER-02:57`

**📋 Descrição**

A exceção a PRJ-04 §6 (Location vazio com attribution=user) está escrita só para cpu.gc_pressure (RFC-0004 §10.1; DER-02 §3 linha 57), e RFC-0004 §10.1 a deixa 'para BE-F3-007'. A tarefa a usa em rt.gc_latency (sem allocs) e, em rt.sched_latency, emite Location vazio com attribution=nearest quando nenhuma espera tem quadro de usuário, mas o RFC-0008 §10.1 só registra 'confiança low, sem local' para o gc e nada sobre o vazio do sched; DER-02 §3 não foi alterado.

**💥 Impacto**

Consumidores do contrato (render, exportadores, validador de DER-02) podem tratar Location vazio como erro ou, no sched, ler 'nearest' sem local como contradição. Lacuna de acervo, não de código.

**🔁 Como reproduzir**

Rodar TestGC sem perfil allocs (detector/rt/gc_test.go) e ler fs[0].Location == report.Location{}; grep 'rt.gc_latency' em Arch/DER/DER-02*.md não acha a exceção.

**✅ Exemplo de correção**

```
DER-02 §3 (attribution): 'Exceção: cpu.gc_pressure, rt.gc_latency e rt.sched_latency usam location vazio quando o problema é do processo ou não há sítio de usuário (RFC-0004 §10.1; RFC-0008 §10.1)'. Acrescentar a mesma frase em RFC-0008 §10.1.
```

**🧪 Testes de regressão**

Teste de contrato que percorre os achados dos detectores e só aceita Location vazio para os códigos da lista de exceção.

**🔎 Validação**

Lido: DER-02 linha 57; RFC-0004 linha 127; RFC-0008 linha 165 (só gc, só confiança). Correção não aplicada: é decisão de contrato do owner/orquestrador (ADR > RFC > DER).

---

### [M2] Local de rt.sched_latency é de espera bloqueada, não de espera pronta, e sai com confiança medium  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco 1
- **Área:** `detector/rt/sched.go:60-65,69-78`

**📋 Descrição**

waitLocation devolve o quadro de usuário da maior espera de TopWaits, mas TopWaits guarda só esperas bloqueadas (mutex, canal, etc.); a latência é de goroutines prontas à espera de processador. O local aponta o ponto de bloqueio mais longo do programa, que pode não ter relação com a saturação. O código e o RFC-0008 §10.1 (linha 'Local de rt.sched_latency: proxy', com a lacuna e o motivo) registram a aproximação, e a atribuição é 'nearest'; porém a confiança é medium, igual à do catálogo, e a nota de evidência não avisa que o local é proxy.

**💥 Impacto**

O usuário pode ir otimizar o ponto de bloqueio errado em vez de reduzir goroutines/GOMAXPROCS; a runbook rt-sched-latency foi ajustada, mas o relatório sozinho não avisa.

**🔁 Como reproduzir**

Trace com uma espera longa em mutex de usuário e saturação de CPU em outro ponto: o achado aponta o mutex.

**✅ Exemplo de correção**

```
Quando loc vier de waitLocation, usar ConfidenceLow e Note 'local aproximado: maior espera bloqueada do programa' em runnable_wait_p99 (ou deixar o local vazio até o Summary guardar pilhas de esperas prontas).
```

**🧪 Testes de regressão**

TestSchedLocation: com local de proxy, confiança low e nota presente; sem quadro de usuário, local vazio.

**🔎 Validação**

Lido sched.go e RFC-0008 §10.1 (linha 'Local de rt.sched_latency: proxy'); lacuna registrada, portanto não bloqueia o merge.

---

## 🔵 Baixo (2)

### [B1] Dois mutantes sobrevivem em conc.low_parallelism  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco 6 (mutação manual)
- **Área:** `detector/rt/parallel.go:40-46,65-69 · detector/rt/parallel_test.go`

**📋 Descrição**

Mutação manual (9 mutantes, 3 detectores): 7 mortos (limiares estritos, <=/<, || no gc, confiança do gc, min_samples). Sobreviveram (a) 'if anyFrame(w.Stack, program)' trocado por 'if true' e (b) a inclusão de 'sleep' em syncReason. Nenhum teste prova que esperas só com quadros de runtime não diluem a fração, nem que um sleep dominante com quadro de usuário é rejeitado.

**💥 Impacto**

A garantia declarada no godoc (esperas do próprio trace não diluem) e a exclusão de sleep/rede não têm teste que as proteja de regressão.

**🔁 Como reproduzir**

Aplicar cada mutação e rodar go test ./detector/rt/: passa.

**✅ Exemplo de correção**

```
Teste: TopWaits com sync de usuário 6 s e uma espera com pilha só 'runtime.*' de 6 s: com a regra correta wait_share=1.0 dispara; sem o filtro, 0.5 não dispara (strict). Teste: sleep de usuário de 9 s com sync de 1 s não dispara.
```

**🧪 Testes de regressão**

Os dois testes acima em parallel_test.go.

**🔎 Validação**

Mutantes aplicados e revertidos neste worktree (git status limpo).

---

### [B2] Uma falha não identificada de make integration (1 de 4 execuções completas)  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco 5 (flake)
- **Área:** `internal/rtlive/live_integration_test.go`

**📋 Descrição**

A primeira execução de make integration terminou com FAIL (o log foi truncado por tail e o pacote que falhou não foi capturado). Três execuções seguintes passaram; TestLiveSerial, TestLiveGCHeavy e TestLiveOversub passaram 12/12 cada, isoladas, e TestLiveOversub 10/10 com 4 laços de CPU ocupados. Não reproduzi o flake de ~1/12 relatado na versão corrigida do oversub.

**💥 Impacto**

Flake residual no gate de integração; o p99 de espera da versão corrigida pode ser sensível à carga do host (hipótese, não medida).

**🔁 Como reproduzir**

for i in $(seq 40); do go test -tags=integration -race -count=1 -run '^TestLiveOversub$' ./internal/rtlive/; done, sob carga.

**✅ Exemplo de correção**

```
Registrar a taxa no RFC-0008 §10.1 ou avaliar folga de janela e de GOMAXPROCS na cobaia oversub.
```

**🧪 Testes de regressão**

Laço de 40 execuções no job diário.

**🔎 Validação**

Taxa medida: 0/36 isoladas, 0/10 sob carga, 1 falha em 4 suítes completas (pacote desconhecido).

---


## ❌ Descartados (falsos-positivos)

### [D1] Ciclo de import analysis→tracex→detector

- **Área:** `tracex/summary.go`

**Motivo:** go list -deps ./tracex lista só o próprio tracex; archtest verde.

---

### [D2] Regressão de ProcBusy em Running→Running sem teste

- **Área:** `tracex/summary_units_test.go:108-115`

**Motivo:** TestAccumulatorProcs cobre a transição (0-400 e 400-1000 = 1000ns).

---

### [D3] go.sum/go.mod de tests/live

- **Área:** `tests/live/go.mod`

**Motivo:** go mod tidy && go mod verify sem diff; x/exp, x/sync v0.25.0 e x/tools são consequência de importar o módulo raiz.

---


## Veredito e verificação (BE-F3-007, PR #44, commit 4bddec2)

**Veredito: aprovado com ressalvas** (M1 e M2 a tratar ou registrar; B1 e B2 a critério do owner).

Verificação rodada no worktree: `make build test lint archtest doc-check acervo-check coverage-check` verdes (cobertura 99,3%, limiar 98%; tracex 100%); `go vet ./...`, `gofmt -l .` e `bash tools/checktree.sh` limpos; `go mod tidy && go mod verify` sem diff na raiz e em tests/live; `make integration` verde em 3 de 4 execuções completas (1 falha não identificada, B2); `TestLive*` 12/12 cada, isolados. Mutação manual: 7 de 9 mutantes mortos (B1). Documentação (§7): cabeçalho e godoc presentes nos arquivos novos, doc-check verde. Sem conferência: CI remoto, a ordem TDD (histórico não auditado), go1.26 ao vivo (só gravado).
