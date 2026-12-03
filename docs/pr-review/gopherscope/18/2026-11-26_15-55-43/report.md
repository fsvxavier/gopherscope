# Code Review — PR #18

**PR:** [BE-F1-004: receitas nomeadas, par de retratos e ordem dos passos](https://github.com/fsvxavier/gopherscope/pull/18)
**Merge:** `feat/BE-F1-004` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-26 15:55:43

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 3 | —                             |

Total de achados confirmados: **4**.

---

## 🟡 Médio (1)

### [M1] Collect não chamava Validate (CORRIGIDO no commit 4a6bdcb)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** foco de revisão (RFC-0002 §4.1, §5 R5)
- **Área:** `collector/session.go:72`

**📋 Descrição**

Runner.Collect executava plan(rc) sem validar a receita. Uma receita com MutexFrac ou BlockRate negativos chegava a SetMutexProfileFraction/SetBlockProfileRate (fração negativa apenas lê, taxa negativa desliga), Kind desconhecido virava Raw Skipped silencioso e Pair sem PairGap pulava a espera.

**💥 Impacto**

Receita inválida montada pelo chamador (receitas nomeadas são válidas) era aceita em silêncio e podia mexer nas taxas do runtime em vez de ser recusada com ErrRecipe.

**🔁 Como reproduzir**

Runner.Collect(ctx, Recipe{Window: time.Second, Kinds: []Kind{report.KindMutex}, MutexFrac: -5}) devolvia sessão em andamento, sem erro.

**✅ Exemplo de correção**

```
if err := rc.Validate(); err != nil { return nil, err } antes de tomar o slot.
```

**🧪 Testes de regressão**

TestCollectInvalidRecipe: errors.Is(err, ErrRecipe), raws nil, slot livre e fração do mutex intacta.

**🔎 Validação**

Corrigido e testado; make test lint archtest verdes, cobertura do collector 100%.

---

## 🔵 Baixo (3)

### [B1] knownKind repete a lista de report.Kind.valid  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** duplicação
- **Área:** `collector/recipe.go:89-97 · report/kind.go:23`

**📋 Descrição**

report.Kind.valid não é exportado; collector/recipe.go repete os nove Kinds. Um décimo Kind em PRJ-04 §1 exigiria alterar dois lugares.

**💥 Impacto**

Só manutenção; nada quebra hoje (os dois conjuntos são iguais).

**🔁 Como reproduzir**

Adicionar um Kind em report/kind.go sem atualizar knownKind: Validate recusa a receita que o use.

**✅ Exemplo de correção**

```
Opção A: exportar report.Kind.Valid() e usá-lo em Validate (toca report/kind.go, fora de Arquivos: da tarefa; decisão do owner). Opção B: manter a cópia com teste de paridade. Não corrigido: é decisão de desenho.
```

**🧪 Testes de regressão**

Teste que percorre todos os Kinds de report e exige knownKind verdadeiro.

**🔎 Validação**

Leitura de report/kind.go e collector/recipe.go.

---

### [B2] Pânico no lado de contenção da janela atrasa o retorno até o fim da janela  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** go-concurrency-safety (dono e condição de parada)
- **Área:** `collector/recipe.go:217`

**📋 Descrição**

O join deferido da goroutine do CPU garante que ela termine, mas, se contentionWindow entra em pânico logo no início, Collect só devolve quando o collectCPU acaba (até rc.Window, 30 s), ou antes se ctx for cancelado.

**💥 Impacto**

Sem vazamento e sem corrida (o slot e o profiler são liberados corretamente); só latência no caminho de pânico, que não deveria ocorrer.

**🔁 Como reproduzir**

lookup trocado por função que entra em pânico e Window longa: Collect retorna só ao fim da janela.

**✅ Exemplo de correção**

```
Aceitável como está. Alternativa: derivar um ctx com cancel e cancelá-lo no defer antes do join.
```

**🧪 Testes de regressão**

TestWindowGoroutineEnds (adicionado) cobre o término em quatro caminhos.

**🔎 Validação**

Leitura do código e teste com mutação: remover o join faz o teste falhar com race detectada.

---

### [B3] Validate aceita Pair com kind de janela ou que não é retrato  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** validação
- **Área:** `collector/recipe.go:81-85`

**📋 Descrição**

Pair [cpu] passa em Validate (cpu está em Kinds), mas snapshot devolve Skipped 'not a snapshot profile'; nenhuma receita nomeada faz isso.

**💥 Impacto**

Receita personalizada com esse par produz dois Raw Skipped em vez de erro claro.

**🔁 Como reproduzir**

Recipe{Kinds: [cpu], Pair: [cpu], PairGap: 1s}.Validate() == nil.

**✅ Exemplo de correção**

```
Em Validate, recusar Pair com kind fora de heap, allocs, goroutine, goroutineleak, threadcreate. Não aplicado: o RFC-0002 §4.1 não define a regra; registrar como furo do acervo.
```

**🧪 Testes de regressão**

Caso em TestValidate para Pair [cpu].

**🔎 Validação**

Leitura de snapshot.go:20-25.

---


## ❌ Descartados (falsos-positivos)

### [D1] Goroutine do CPU pode sobrar em cancelamento ou pânico

- **Área:** `collector/recipe.go:206-220`

**Motivo:** Refutado: recover na goroutine vira Skipped, close(done) é deferido, o join é deferido e collectCPU sempre chama stopCPU depois do select; provado por TestWindowGoroutineEnds e por mutação.

---

### [D2] Corrida entre a goroutine do CPU e o semáforo de sessão

- **Área:** `collector/session.go:78`

**Motivo:** Refutado: o slot só é liberado depois do join, que ocorre dentro do step; -race -count=10 limpo.

---

### [D3] Cancelamento no intervalo do par perde o primeiro retrato

- **Área:** `collector/recipe.go:145-153`

**Motivo:** Refutado: o 2º step devolve nil e Collect devolve os Raw já coletados com ctx.Err(); TestPlanPairCancelledInGap.

---


---

## Veredito e verificações (AGENTS.md §5)

**Veredito: aprovado com ressalvas.** M1 corrigido no commit 4a6bdcb; B1 a B3 são latentes e ficam registrados (B1 e B3 pedem decisão do owner).

Revisado: PR #18, branch `feat/BE-F1-004`, tarefa BE-F1-004; RFC-0002 §10.1, §4.1, §5 R5-R7, §9 T8; PRJ-04 §4; ADR-0006 §6-§7; ADR-0008 §6.

Conferências:
- As sete receitas (kinds, Pair, PairGap, ForceGC, janela de 30 s) coincidem com PRJ-04 §4 e com a tarefa; `goroutineleak` é sempre o último passo; a janela vem depois do 1º retrato do par; cancelamento no intervalo preserva o 1º retrato.
- Goroutine do CPU: termina em janela normal, cancelamento, pânico do CPU e pânico da contenção (join deferido, recover, `close(done)` deferido, `stopCPU` sempre após o select); pânico do CPU vira `Skipped`; o slot só é liberado depois do join. Prova negativa: remover o `defer func() { <-done }()` faz `TestWindowGoroutineEnds` falhar (race detectada).
- Ressalva B1 do PR #17: a receita liga e restaura só o que pede (`enableContention`).
- Documentação (AGENTS §7): cabeçalhos e godoc em inglês presentes; `make doc-check` verde.

Comandos:
- `make build test lint archtest doc-check acervo-check coverage-check; echo EXIT=$?` -> EXIT=0 (collector 100,0%; total 93,3%)
- `go test -tags=integration -race -timeout 30s ./collector/... -count=3` -> ok
- `go test -race -timeout 120s ./collector/... -count=10` -> ok
- `go vet ./...` limpo; `gofmt -l .` vazio; `go mod tidy && go mod verify` sem diff ("all modules verified")

Não conferido: execução no CI; CPU real com 30 s de janela (só janelas curtas); `goleak` não está no `go.mod` (usado `runtime.NumGoroutine`).
