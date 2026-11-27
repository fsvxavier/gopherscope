# Code Review — PR #51

**PR:** [fix(examples): go.sum de x/exp/trace e problem-mem-leak estável](https://github.com/fsvxavier/gopherscope/pull/51)
**Merge:** `fix/examples-gosum-memleak` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 13:21:51

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 0       | P3 — quando possível          |
| ❌ Descartados | 0 | —                             |

Total de achados confirmados: **1**.

---

## 🟡 Médio (1)

### [M1] tidy-check não cobria adapters/*/go.mod  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Revisão manual (foco 1 do pedido)
- **Área:** `Makefile:41`

**📋 Descrição**

O laço do alvo tidy-check percorria go.mod, examples/*/go.mod e tests/live/go.mod. Os módulos adapters/gin, adapters/echo e adapters/echov4 (vindos da BE-F2-007) ficavam de fora, e o alvo tidy-check é pré-requisito de make examples, que roda no CI.

**💥 Impacto**

Um go.sum/go.mod dessincronizado num adaptador passaria pelo CI de examples; o mesmo tipo de falha que originou este PR.

**🔁 Como reproduzir**

Antes da correção: acrescentar require inútil em adapters/gin/go.mod e rodar make tidy-check: sai 0.

**✅ Exemplo de correção**

```
-for m in go.mod examples/*/go.mod tests/live/go.mod; do
+for m in go.mod adapters/*/go.mod examples/*/go.mod tests/live/go.mod; do
```

**🧪 Testes de regressão**

Prova manual: com require github.com/pkg/errors acrescentado em adapters/gin/go.mod, make tidy-check falha com 'go mod tidy -diff falhou em adapters/gin' (exit 1); sem a alteração, passa.

**🔎 Validação**

Correção aplicada neste PR (commit da rodada 1); make tidy-check verde nos 4 grupos de módulos depois dela.

---



## Complemento da rodada 1 (AGENTS.md §5)

**Revisado:** PR #51, branch `fix/examples-gosum-memleak` (com `origin/develop` mergeado), tarefa fora da fila. Veredito: **aprovado com ressalvas** (M1 corrigido na própria rodada; R1 abaixo é informativa).

**Verificações (todas verdes):** `GOFLAGS=-count=1 make examples`, `make build test lint archtest doc-check acervo-check coverage-check` (cobertura 99,3%, limiar 98%; lint 0 issues; check_order 60 tarefas; check_tarefas 60/60).

**problem-mem-leak:** `ForceGC: true` é o mesmo valor do recipe padrão (`collector/recipe.go:34`); `collector`, `detector`, `analysis` sem diff; limiar `mem.leak_min_growth_bytes` inalterado; revisão registrada em RFC-0016 §10.1. O defeito continua honesto: `output/report.json` traz 2 ocorrências de `mem.leak`, `output-fixed/report.json` 0; o `-fixed` é limitado de verdade (mapa de 4 chaves, que não cresce), só o pré-preenchimento tira as 4 primeiras inserções da janela. Sem `/home` nem `/mnt` nos outputs. `-race -count=20 -run TestFixedClean`: ok (22,9 s); pacote inteiro 5 execuções: ok.

**Mesmo padrão em outros exemplos** (`-race -count=3`, sem correção): healthy, problem-conc-channel-block, problem-conc-goroutine-leak, problem-conc-mutex-contention, problem-mem-alloc-churn, problem-mem-heap-escape, problem-mem-string-concat: todos ok, sem race. R1 (baixo, informativo): o padrão `go worker(ctx)` sem espera e `Recipe` sem `ForceGC` segue nesses exemplos, sem falha medida em 3 rodadas; vale monitorar.

**Ressalvas de conferência:** não rodei `make integration`/`make live`; amostra de 3 rodadas não exclui flakiness rara.
