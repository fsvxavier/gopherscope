# Code Review — PR #23

**PR:** [BE-F1-007: detector cpu.gc_pressure](https://github.com/fsvxavier/gopherscope/pull/23)
**Merge:** `feat/BE-F1-007` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 08:44:55

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 1 | —                             |

Total de achados confirmados: **2**.

---

## 🔵 Baixo (2)

### [B1] Descrição do PR #23 ficou desatualizada e a lista de arquivos fora de Arquivos (B4) não foi registrada  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Resolução dos achados da rodada 1
- **Área:** `PR #23 (descrição) · Arch/Plano/Backend/Tarefas/F1/BE-F1-007.md:3`

**📋 Descrição**

A descrição do PR continua dizendo que TestRegexLoopLive ignora cpu.gc_pressure e que a versão corrigida de regexloop tem gc_union de 0,20 a 0,23. A rodada 2 removeu a isenção (b2f815d) e o B4 pedia a lista dos arquivos fora de Arquivos: na descrição; nenhum commit da rodada 2 trata disso, e o status da tarefa não lista os arquivos extras.

**💥 Impacto**

Quem lê o PR ou a tarefa vê uma decisão que já não vale e não sabe quais arquivos saíram de Arquivos:. Sem impacto em código.

**🔁 Como reproduzir**

gh pr view 23 --json body; grep em BE-F1-007.md pela lista de arquivos.

**✅ Exemplo de correção**

```
Acrescentar ao status de BE-F1-007.md a lista dos arquivos além de Arquivos: (feito nesta rodada).
```

**🧪 Testes de regressão**

Não se aplica (documentação).

**🔎 Validação**

Leitura da descrição do PR e de git diff --name-only 6be1a65^1 6be1a65.

---

### [B2] RFC-0004 §10.1 (c) diz que malloc_share não é parte de gc_share, e (f) diz que as amostras de assist sob mallocgc contam nas duas somas  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Resolução de B1/M3 da rodada 1
- **Área:** `Arch/RFC/RFC-0004-detectores-de-cpu.md:127`

**📋 Descrição**

A entrada registrada em 526fb6a usa, em (c), uma frase que um leitor entende como disjunção entre as somas, o que (f) e TestMallocOverlapsGC desmentem.

**💥 Impacto**

Leitura ambígua do contrato da evidência malloc_share.

**🔁 Como reproduzir**

Ler (c) e (f) da entrada de 2026-11-26.

**✅ Exemplo de correção**

```
Trocar por: é informação, e não entra como parcela de gc_share (a sobreposição está em (f)). Feito nesta rodada.
```

**🧪 Testes de regressão**

Não se aplica; check_ids.py e check_tarefas.py continuam verdes.

**🔎 Validação**

Leitura de RFC-0004 §10.1 e de detector/cpu/gc.go:95-100.

---


## ❌ Descartados (falsos-positivos)

### [D1] go test -count=5 de internal/cpulive/category falham com -timeout 30s

- **Área:** `comando do pedido de revisão`

**Motivo:** O pacote tem 3 testes de cerca de 4,4 s; com -count=5 somam cerca de 66 s e passam do timeout de 30 s (panic de timeout, não falha de teste). Cinco execuções com -count=1 passam (13,3 s cada), e gc com -count=5 passa em 21,6 s. Não é defeito do PR.

---


---

## Rodada 2: escopo, verificação e veredito

**Escopo:** `git diff f22e8e2 526fb6a` (b2f815d, 0ad2bdf, ebbdd0d, 46bc224, 526fb6a), lido contra o código atual da develop (fcfeb14). Tarefa BE-F1-007. A rodada 2 foi integrada (merge 6be1a65) antes desta revisão.

**Veredito: aprovado com ressalvas.** Todos os achados da rodada 1 foram resolvidos de fato; restam dois itens Baixo de documentação, corrigidos neste PR de revisão.

| Achado r1 | Resultado | Evidência |
|---|---|---|
| M1 | Resolvido | `regexloop` corrigido usa `MatchString` com padrão ancorado; sem isenção em `internal/cpulive/category/live_integration_test.go` nem em `live_integration.go`. 10 coletas sob `-race` da versão corrigida: gc_share 0, 0, 0,005, 0,005, 0,005, 0,010, 0,010, 0,010, 0,015, 0,015 (limiar 0,25; margem de 16x no pior caso). |
| M2 | Resolvido | `make integration` = `go test -tags=integration -race -timeout 30s -p 1 ./...`; o CI chama `make integration`. 5 execuções seguidas de `category`: verde (13,3 s). |
| M3 | Resolvido | RFC-0004 §10.1 (a a f), DER-02 §3 (`location` vazio e `attribution=user` como exceção), guia `cpu-gc-pressure` §1. Ver B2. |
| B1 | Resolvido | `TestMallocOverlapsGC` (gc 0,29, malloc 0,20). Mutação manual `!gc(x.s) && malloc(x.s)`: `TestMallocOverlapsGC` fica vermelho. |
| B2 | Resolvido | `TestGCMarkHidesHotPath`. Mutação manual removendo `cl.mark(x.idx)`: `TestGCMarkHidesHotPath` fica vermelho. |
| B3 | Resolvido | `build()` é chamado dentro de `run`, não no `init`. |
| B4 | Parcial | A descrição do PR não foi atualizada. Ver B1 desta rodada. |

**Estado na develop:** `TestGCPressureLive` passa 5 de 5 (`-count=5`, 21,6 s): `cpu.gc_pressure` dispara na cobaia e não dispara na versão corrigida. Testes gravados das duas versões do Go passam em `make test`.

**Saídas (worktree `review/BE-F1-007-r2`, base fcfeb14):**

- `make build test lint archtest doc-check acervo-check coverage-check integration`: todos com saída 0. Cobertura 99,5% (limiar 98%); lint "0 issues" nos dois módulos; acervo: 60 IDs, 58/58 tarefas; ordem sem dependência para frente.
- `go test -tags=integration -race -timeout 30s -count=5 ./internal/cpulive/gc/ ./internal/cpulive/category/`: `gc` ok (21,6 s); `category` estoura o `-timeout 30s` por conta do `-count=5` (3 testes de cerca de 4,4 s, 66 s no total), sem falha de teste. Com `-count=1`, 5 de 5 execuções verdes (descartado D1).
- `make mutation PKG=./detector/cpu/`: sem pânico do gremlins. Killed 67, Lived 2, Not covered 0, Timed out 0; eficácia 97,10%. Os dois sobreviventes são `busyloop.go:110:44` (INVERT_NEGATIVES e ARITHMETIC_BASE), fora do diff da rodada 2.

**Documentação do código (§7):** os arquivos alterados mantêm cabeçalho e godoc; `make doc-check` ok. A regra R4 em `gcCharge` cita RFC-0004 §5 R4, `cpu.gc_share` e traz exemplo numérico.

**Sem conferência:** CI remoto (ignorado a pedido); `make record` (regravação dos perfis) não foi rodado, só a leitura dos perfis gravados pelos testes; os dois mutantes vivos de `busyloop.go` não foram triados.
