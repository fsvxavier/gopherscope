# Code Review — PR #96

**PR:** [BE-F5-013: local de rt.sched_latency na raiz; BE-F5-012 reduzida](https://github.com/fsvxavier/gopherscope/pull/96)
**Merge:** `docs/F5-sched-fix` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-01 12:39:37

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **3**.

---

## 🟡 Médio (1)

### [M1] BE-F5-012 em execução por outro agente é reescrita no mesmo PR: risco de conflito e de trabalho perdido  ·  🟡 Médio · P2

- **Estado:** Latente
- **Origem:** Plano §8 / AGENTS §5
- **Área:** `Arch/Plano/Backend/Tarefas/F5/BE-F5-012.md:67 · Arch/Plano/Backend/next_steps/F5.md:152-163`

**📋 Descrição**

O PR corta o escopo da BE-F5-012 (de 3 para 2 exemplos, 1,5 para 1 pd, Aceite com exceção de rt.sched_latency em TestAllProblemCodes) enquanto o agente dela a executa. O texto novo é coerente (Aceite, Fora de escopo e Passo 1 com mapa de exceções só para rt.sched_latency/BE-F5-013), mas o arquivo da tarefa e o status são editados pelos dois.

**💥 Impacto**

Conflito de merge em BE-F5-012.md na hora de marcar a tarefa como concluída; o agente pode ter já criado ou começado o problem-rt-sched-latency.

**🔁 Como reproduzir**

Comparar o BE-F5-012.md deste PR com a branch do PR da BE-F5-012 quando ela abrir.

**✅ Exemplo de correção**

```
Mesclar este PR de docs antes de a BE-F5-012 fechar, ou o orquestrador reaplicar a redução sobre a branch da 012; confirmar com o agente da 012 que não criou examples/problem-rt-sched-latency.
```

**🧪 Testes de regressão**

python3 Arch/Plano/check_tarefas.py e check_order.py após o merge; make examples com a exceção de TestAllProblemCodes.

**🔎 Validação**

Leitura do diff de BE-F5-012.md; check_ids, check_order e check_tarefas verdes (73/73).

---

## 🔵 Baixo (2)

### [B1] Convenção C7 da fase não registra a exceção de TopRunnable  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Consistência do Plano
- **Área:** `Arch/Plano/Backend/next_steps/F5.md:18 · Arch/Plano/Backend/Tarefas/F5/BE-F5-013.md:32`

**📋 Descrição**

C7 diz que nenhuma tarefa da F5 acrescenta símbolo exportado de módulo publicado, e a BE-F5-013 acrescenta tracex.Summary.TopRunnable. A tarefa tem a Lacuna e a decisão do owner, e docs/api-stability.md:34 admite acréscimos, mas C7 continua dizendo o contrário.

**💥 Impacto**

Um executor que leia só C7 pode parar a tarefa; o gate make apicheck exige api/gopherscope.txt atualizado, o que a tarefa prevê.

**🔁 Como reproduzir**

Ler C7 e o Passo 7 da BE-F5-013.

**✅ Exemplo de correção**

```
Acrescentar a C7: 'exceto tracex.Summary.TopRunnable (BE-F5-013, decisão do owner de 2026-12-01)'.
```

**🧪 Testes de regressão**

check_tarefas.py (consistência next_steps x Tarefas).

**🔎 Validação**

Leitura de F5.md:18 e do Passo 7.

---

### [B2] Origem das pilhas por transição omite o caso GoStatus (fronteira de geração)  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Conferência na fonte de x/exp/trace
- **Área:** `Arch/RFC/RFC-0008-execution-trace.md:177`

**📋 Descrição**

A entrada diz que só GoStop e GoCreate trazem pilha. Na fonte (event.go, StateTransition), EvGoStatus/EvGoStatusStack também preenchem Stack, numa fronteira de geração. O Passo 7 usa 'pilha quando há pilha', então o código cobre o caso; só o texto fica incompleto.

**💥 Impacto**

Nenhum na decisão; o registro em §10.1 fica impreciso sobre esperas que cruzam uma geração.

**🔁 Como reproduzir**

go doc/leitura de golang.org/x/exp@v0.0.0-20261124000051-d6646c509b6d/trace/event.go:1096-1100.

**✅ Exemplo de correção**

```
Citar GoStatusStack como terceira origem, ou registrar no Passo 16.
```

**🧪 Testes de regressão**

Caso sintético em TestAccumulatorRunnableStacks com Undetermined->Runnable com pilha.

**🔎 Validação**

Leitura de event.go na versão do go.mod.

---


## ❌ Descartados (falsos-positivos)

### [D1] p99 pode passar do Max

- **Área:** `tracex/histogram.go:Quantile`

**Motivo:** Afirmação da tarefa é verdadeira (Quantile devolve o limite do balde; só o overflow devolve Max); a tarefa a trata corretamente.

---

### [D2] Lacuna 'R2 não traz regra de local'

- **Área:** `RFC-0008 §5 R2 (linha 61)`

**Motivo:** Verdadeira: R2 trata de p99, evidência e sugestões; a frase 'pede o quadro mais frequente' da entrada de 2026-11-27 (linha 164) não tem apoio.

---

### [D3] Contagens 73/131 e posição 010→012→013→011

- **Área:** `next_steps.md, roadmap.md, PRD*.md, README*.md`

**Motivo:** Consistentes: 128,5+2,5=131; F5 18,5-0,5+3=21; 13 tarefas; nenhuma ocorrência restante de 72/128,5.

---


---

## Complemento (AGENTS.md §5)

**Veredito: aprovado com ressalvas.** PR só de acervo (tarefa BE-F5-013, branch `docs/F5-sched-fix`, commit b44f522).

**Validadores:** `check_ids` OK (65 IDs, 190 arquivos); `check_order` OK (73 tarefas, 72 dependências); `check_tarefas` OK (73/73); `make doc-check` ok; `go test -race -timeout 30s ./internal/archtest/...` ok (10,8 s).

**Conferências na fonte:** `tracex/histogram.go` (Quantile devolve o limite do balde; só o overflow devolve Max, logo p99 > Max é possível; a decisão no limiar de 10 ms é exata: dispara se e só se mais de 1% das esperas passam de 10 ms); `tracex/summary.go` (`runnableFrom` guarda só o início; o `delete(a.open, id)` vem depois do ramo `GoRunnable`, então a leitura da pilha do bloqueio antes dele é possível); `detector/rt/sched.go` (proxy por `TopWaits`, ordenado por Total, sem espera do runtime); `x/exp/trace` event.go (GoStop e GoCreate com pilha; GoUnblock, GoSwitch e GoSyscallEndBlocked sem; ver B2); RFC-0008 §5 R2 (linha 61: sem regra de local; a lacuna é verdadeira); `internal/testprog/oversub/main.go` (fixed com 2 laços `for ctx.Err()==nil` sem ceder, coerente com o ramo A do Passo 11).

**Modelo (AGENTS §4) e Plano §8:** todos os campos presentes; a posição 012→013→011 segue a exceção de `Arch/Plano/README.md` §8 (linha 73); a 013 só depende de 012, sem dependência para frente. O Passo 1 mede antes de mudar (10 execuções de `TestLiveOversub`, sonda dos traces); os critérios de aceite são verificáveis (10 execuções do defeito com local na função da carga e do `-fixed` sem o código); as decisões do owner (TopRunnable aceito, só `oversub`, tarefa inteira) estão registradas na tarefa e no RFC-0008 §10.1. Contagens 73/131 consistentes em next_steps, roadmap, PRD (3 idiomas) e README (3 idiomas). BE-F5-012 coerente (só dois exemplos, exceção explícita de `rt.sched_latency` em `TestAllProblemCodes` que a 013 retira).

**Skills lidas inteiras:** `.claude/skills/pr-review/SKILL.md` (fluxo e esquema do relatório, seguidos); `.claude/skills/go-pprof-profiling/SKILL.md` (aviso de inlining e `flat` vs `cum` sustentam a sonda do Passo 8; sem objeção); `.claude/skills/go-performance-evidence/SKILL.md` (medir, mudar, remedir: o Passo 1 e o Passo 17 cumprem). A skill `code-review` não foi rodada em subagente: o PR não tem código, a revisão foi manual contra a fonte.

**Sem conferência:** nenhum teste da 013 foi executado (a tarefa está pendente); os números "8 de 8" e "p99 de 1 s" do RFC vêm da BE-F5-012 e não foram reproduzidos; `make mutation`, `make apicheck` e `golangci-lint` não rodados (sem código).
