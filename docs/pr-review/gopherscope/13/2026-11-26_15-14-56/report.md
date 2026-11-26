# Code Review — PR #13

**PR:** [BE-F1-005: cpu.hot_path e cpu.busy_loop (rodada 2)](https://github.com/fsvxavier/gopherscope/pull/13)
**Merge:** `feat/BE-F1-005` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 15:14:56

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 0 | —                             |

Total de achados confirmados: **3**.

---

## 🟡 Médio (1)

### [M1] Consumo de R7 vazava entre rodadas: segundo Run sobre o mesmo bundle perdia o achado cpu.busy_loop  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Regressão da correção M2 (rodada 1)
- **Área:** `detector/cpu/hotpath.go:97 (claimsOf) · detector/cpu/busyloop.go:Detect`

**📋 Descrição**

O consumo de amostras (claims) fica num mapa global por *analysis.Bundle e nunca é zerado. busy_loop lê as amostras com sampled(), que pula as já marcadas; na segunda Run sobre o mesmo bundle, as amostras que ele mesmo marcou na primeira são puladas, e o achado some. hot_path passa a reportar o laço.

**💥 Impacto**

Resultado depende de quantas vezes o bundle foi analisado (reanálise com outros limiares, handler HTTP que reavalia). Não determinístico entre chamadas, contra RFC-0003 R10.

**🔁 Como reproduzir**

Run([hotPath,busyLoop]) duas vezes sobre bundle(spinOn(9.5e9), stdJSON(5e8)): 1 achado na primeira, 0 na segunda (TestRunTwiceSameBundle antes da correção).

**✅ Exemplo de correção**

```
release(b) no início de busyLoop.Detect (delete(claimsOf,b)) antes de ler as amostras. Aplicado no commit da rodada 2.
```

**🧪 Testes de regressão**

detector/cpu/rerun_test.go TestRunTwiceSameBundle.

**🔎 Validação**

Reproduzido empiricamente (falhou com [1 0]) e passa após a correção.

---

## 🔵 Baixo (2)

### [B1] claimsOf é global e retém todo bundle analisado (vazamento)  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Leitura de código
- **Área:** `detector/cpu/hotpath.go:92-95`

**📋 Descrição**

O mapa só encolhe agora quando busy_loop roda de novo sobre o mesmo bundle. Um bundle que claimou amostras fica retido até o fim do processo. Já documentado como shortcut, com migração para analysis.Bundle prevista na BE-F1-006.

**💥 Impacto**

Memória cresce com o número de sessões que têm laço ocupado, em processo de longa duração.

**🔁 Como reproduzir**

Analisar N bundles com busy_loop; claimsOf mantém N entradas.

**✅ Exemplo de correção**

```
Mover o registro para analysis.Bundle (BE-F1-006), ou usar chave fraca.
```

**🧪 Testes de regressão**

Teste de len(claimsOf) após GC quando o registro migrar.

**🔎 Validação**

Leitura de código; shortcut declarado no comentário.

---

### [B2] Corpo de RFC-0004 §5 recebeu linhas de limiar além das entradas de §10.1  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** AGENTS.md §3
- **Área:** `Arch/RFC/RFC-0004-detectores-de-cpu.md (tabela de §5)`

**📋 Descrição**

hot_high_share, busy_max_depth e busy_max_stacks foram acrescentados à tabela do corpo, com referência a §10.1. As entradas de §10.1 estão datadas e citam a tarefa, mas o corpo foi tocado.

**💥 Impacto**

Desvio formal da regra 'RFC aceito muda por revisão registrada'; o conteúdo está registrado em §10.1.

**🔁 Como reproduzir**

git diff origin/develop...HEAD -- Arch/RFC/RFC-0004*.md

**✅ Exemplo de correção**

```
Aceitar com a ressalva, ou mover as linhas para §10.1.
```

**🧪 Testes de regressão**

n/a

**🔎 Validação**

Leitura do diff.

---



---

## Rodada 2: conferência dos achados da rodada 1 e comandos

Veredito: **aprovado com ressalvas** (M1 corrigido no commit ae0aa93; B1 e B2 registrados).

| Achado r1 | Resultado |
|---|---|
| A1 idle | Resolvido. `ErrNotEvaluable`/`NotEvaluable(reason)` em `detector/detector.go`; `runOne` trata erro de contexto antes (cancelamento continua parando o Run) e não prefixa `error:`; `errors.Is` coberto em TestRunNotEvaluable. |
| M1 catálogo | Resolvido. `RenderText` procura `<código>/<subtipo>`, cai em `<código>`; `Codes()` exclui subtipos; goldens pt-BR e en-US (low/medium/high) existem e citam o percentual de `cum_share`. |
| M2 R7 | Resolvido, com a regressão corrigida (ver M1 desta rodada). Cobaias provam só o próprio código. |
| B1 janela | 2 s em `tools/record/main.go`; perfis regravados. |
| B4, B5 | Registrados em RFC-0004 e RFC-0003 §10.1, datados e com a tarefa. |

Comandos:

- `make build test lint archtest doc-check acervo-check coverage-check`: EXIT=0 (lint 0 issues; check_ids OK; check_order OK; check_tarefas 57/57; cobertura total 93.7%, limiar 0%).
- `go test -tags=integration -race -timeout 30s ./detector/cpu/... -count=3`: ok (30.7 s).
- `go vet ./...`, `gofmt -l .`, `go mod tidy && go mod verify`: limpos, sem diff.
- Cobertura: detector 100.0%, detector/cpu 99.2%, report 100.0%.
- Merge de origin/develop (BE-F1-002): sem conflito.

Sem conferência: execução do CI remoto; `make mutation`; leitura integral dos runbooks.
