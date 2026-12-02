# Code Review — PR #109

**PR:** [BE-F5-015: custo da análise do trace reduzido](https://github.com/fsvxavier/gopherscope/pull/109)
**Merge:** `feat/BE-F5-015` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-12-02 13:51:28

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **4**.

---

## 🟡 Médio (1)

### [M1] pruneTable: o sentido da poda não é coberto por nenhum teste, nem pelo golden  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** revisão manual com prova negativa (mutação)
- **Área:** `tracex/summary.go:587 · tracex/summary_units_test.go:188-206`

**📋 Descrição**

O PR afirma que o golden de 16 traces e os testes protegem o desempate de sortedKeys e o pruneTable. Nenhum fixture chega a maxEntries (4096), então o golden nunca poda. TestAddWaitPrunes é vazio quanto à ordem: a espera mais longa (r4105) é inserida depois da última poda, de modo que uma poda que mantivesse a metade MAIS CURTA também passaria.

**💥 Impacto**

Uma regressão que invertesse a metade mantida pelo pruneTable (ou que quebrasse o desempate por chave) passaria em toda a suíte de tracex e perderia justamente as esperas mais longas de um trace grande. O PR mexeu em tableWait/tableEntry, que chamam pruneTable.

**🔁 Como reproduzir**

Trocar `drop := keys[min(keep, len(keys)):]` por `drop := keys[:len(keys)-min(keep, len(keys))]` em summary.go:587 e rodar `go test ./tracex/`: antes da correção, tudo passa (ok, 1.676s).

**✅ Exemplo de correção**

```
Corrigido nesta rodada: TestPruneTableKeepsLargest (summary_units_test.go) preenche a tabela com totais 9, 7, 5, 5, 5, 1, chama pruneTable(tbl, 3) e exige as chaves a, b, f (maiores totais e, no empate de 5, a primeira chave). Opcional: fazer TestAddWaitPrunes marcar o Total antes da poda.
```

**🧪 Testes de regressão**

TestPruneTableKeepsLargest; com a mutação acima ele falha (--- FAIL), sem ela passa com -race.

**🔎 Validação**

Mutação aplicada e revertida no worktree; antes: suíte verde com a mutação; depois: TestPruneTableKeepsLargest falha.

---

## 🔵 Baixo (3)

### [B1] O golden não detecta mudança de ordem dos bytes da chave; o comentário promete mais do que ele prova  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual com prova negativa (mutação)
- **Área:** `tracex/summary_units_test.go:683-686`

**📋 Descrição**

O comentário diz que 'a change in the order or in the bytes of a stack shows up here'. Na prova negativa pedida (trocar a ordem função/arquivo dentro da chave de appendWaitKey) TestSummaryGolden continuou verde; falharam TestAppendWaitKeyMatchesReference, TestScratchNoAliasing e TestReadyKeyReused. O golden só pega o desempate por chave quando há empate de Total (a mutação de inverter strings.Compare em sortedKeys falhou apenas em go1.26/serial-fixed e em TestTopWaitsOrder).

**💥 Impacto**

Baixo: a proteção real da chave é TestAppendWaitKeyMatchesReference (byte a byte contra refWaitKey), que é forte. O risco é só de leitura: o golden parece guardar mais do que guarda.

**🔁 Como reproduzir**

Em appendWaitKey (summary.go:718), anexar f.File antes de f.Function; rodar TestSummaryGolden (passa) e TestAppendWaitKeyMatchesReference (falha).

**✅ Exemplo de correção**

```
Ajustar o comentário: 'o golden prova que o Summary não mudou nas 16 gravações; os bytes da chave são provados por TestAppendWaitKeyMatchesReference'.
```

**🧪 Testes de regressão**

Nenhum novo; os existentes já cobrem a chave.

**🔎 Validação**

Prova negativa executada e revertida (git checkout).

---

### [B2] TestSummaryGolden cria testdata/golden numa execução normal  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual com prova negativa (mutação)
- **Área:** `tracex/summary_units_test.go:702-704`

**📋 Descrição**

os.MkdirAll(testdata/golden) roda também sem -update. Num checkout sem a pasta o teste escreve na árvore antes de falhar por falta do golden.

**💥 Impacto**

Efeito colateral em teste sem -update; sem consequência hoje, pois a pasta é versionada.

**🔁 Como reproduzir**

Apagar a pasta e rodar go test ./tracex/ -run TestSummaryGolden.

**✅ Exemplo de correção**

```
Mover o MkdirAll para dentro de `if *update`.
```

**🧪 Testes de regressão**

Nenhum.

**🔎 Validação**

Leitura do código.

---

### [B3] Meta de gcheavy ficou na fronteira da regra (P=19,9%): o método foi trocado depois de o benchstat ser visto  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** revisão manual com prova negativa (mutação)
- **Área:** `docs/overhead.md §7.5 · Arch/Plano/Backend/Tarefas/F5/BE-F5-015.md`

**📋 Descrição**

A decisão do owner (2026-12-02) trocou o perfil com memprofilerate=1 pelo perfil sem ele. Eu repeti P no código-base 2e2b2af, 1 execução de 20 s cada, sem memprofilerate: Summarize 49,1% ((9,98+2,66)/25,76 s), gcheavy 20,0% ((3,57+1,45)/25,06 s); o documento traz 50,7% e 19,9%. Com memprofilerate=1 eu obtive Summarize 93,8% e gcheavy 85,2%, o que confirma a inflação e sustenta a troca. gcheavy está em cima do limiar de 20%: 19,9 ou 20,0 muda o regime (P/2 ≈ 10% ou queda com p<0,05), arbitrariamente. O veredito não muda: o medido (−16,7% no meu benchstat intercalado, −25,4% no documento) cumpre os dois regimes. O implementador admite ter visto o benchstat antes de remedir P; o documento declara isso.

**💥 Impacto**

Risco de viés confirmado no processo, sem efeito no resultado: nenhuma das três metas falha em nenhum dos dois regimes.

**🔁 Como reproduzir**

go test -run '^$' -bench 'BenchmarkSummarizeMegabyte/gcheavy.trace' -benchtime=20s -cpuprofile c.prof no commit 2e2b2af; go tool pprof -top -cum.

**✅ Exemplo de correção**

```
Registrar no §7.5 que P de gcheavy fica em 19,9 a 20,0% (fronteira) e que a meta vale nos dois regimes. Nada a corrigir no código.
```

**🧪 Testes de regressão**

Nenhum.

**🔎 Validação**

Medição própria no código-base; benchstat próprio -count=10 intercalado: Summarize −37,1%, serial −51,8%, gcheavy −16,7%, allocs −88,1/−92,3/−94,4%, p=0,000.

---


## ❌ Descartados (falsos-positivos)

### [D1] Aliasing do rascunho em Wait.Stack, readyWait.stack ou chave do mapa

- **Área:** `tracex/summary.go:tableEntry,readyStack,tableWait`

**Motivo:** Refutado: tableEntry clona os quadros (slices.Clone) e a chave é string(*buf), cópia. Mutação `stack = frames` faz TestScratchNoAliasing falhar; mutação da chave reaproveitada faz TestReadyKeyReused falhar.

---

### [D2] Memória constante e limites maxEntries

- **Área:** `tracex/summary_integration_test.go`

**Motivo:** Refutado: go test -race -tags integration ./tracex/ passou (50,5 s); TestConstantMemory* e limites de open/pending/gc inalterados.

---


---

## Apêndice — veredito, medições e verificações (rodada de 2026-12-02)

**Veredito: aprovado com ressalvas.** Nenhum achado Crítico ou Alto. M1 (poda sem teste) foi corrigido nesta rodada com TestPruneTableKeepsLargest; B1 a B3 são baixos e ficam registrados.

**Revisado:** PR #109, branch `feat/BE-F5-015` (head 85aa51a), base `develop` (2e2b2af), tarefa BE-F5-015.

**Medições próprias (código-base 2e2b2af, sem `-test.memprofilerate`, 1 execução de 20 s):** P = (cum `tableWait` + cum `copyFrames`) / cum `summarize`. Summarize 49,1% (documento: 50,7%); gcheavy 20,0% (documento: 19,9%). Com `-test.memprofilerate=1`: 93,8% e 85,2%, o que confirma a inflação do método antigo. `copyFrames` não está dentro de `tableWait` (peek: chamado por `readyStack` e `wait`), então a soma não conta em dobro.

**benchstat próprio, `-count=10`, base e novo intercalados, máquina livre (load ~1,5):**

| Benchmark | sec/op base | sec/op novo | Δ | allocs/op Δ |
|---|---:|---:|---:|---:|
| Summarize | 7,840 ms | 4,931 ms | −37,11% | −88,12% |
| serial.trace | 256,1 ms | 123,5 ms | −51,79% | −92,33% |
| gcheavy.trace | 85,96 ms | 71,61 ms | −16,70% | −94,44% |

p = 0,000 em todas. O documento versionado traz −29,6 / −54,5 / −25,4% (base ± 12 a 18%): as diferenças estão na variância; allocs e B/op batem exatamente. Todas as metas valem nos dois regimes (gcheavy ≥ 10% por P/2 e p < 0,05).

**Provas negativas (revertidas):** (1) ordem função/arquivo trocada na chave: o golden NÃO falha; falham TestAppendWaitKeyMatchesReference, TestScratchNoAliasing e TestReadyKeyReused. (2) desempate de sortedKeys invertido: falham TestSummaryGolden (go1.26/serial-fixed) e TestTopWaitsOrder. (3) pruneTable invertido: nada falhava (M1); agora falha TestPruneTableKeepsLargest. (4) `stack = frames` em tableEntry: TestScratchNoAliasing falha. (5) chave errada no caminho keyed: TestReadyKeyReused e o golden falham.

**Gates (exit):** `go test -race -timeout 30s ./...` 0; `go test -race -timeout 60s -tags integration ./tracex/` 0 (50,5 s); `make lint` 0; `make doc-check` 0; `make acervo-check` 0; `make apicheck` 0; `make record-check` 0.

**Documentação:** §7.5 de `docs/overhead.md`, `.pt-BR.md` e `.es-ES.md` têm os mesmos números (só muda o separador decimal) e batem com `docs/overhead/summarize-benchstat.txt`; PRJ-09 §2 e RFC-0008 §10.1 citam os mesmos valores. 16 goldens versionados (8 por versão do Go) e `TestSummaryGolden` os cobre.

**Commits intermediários (só registro):** de50df1 é vermelho de propósito (testes antes da implementação); be8c81a tem teste parcial.

**Sem conferência:** o A (parcela de alocações, 96,9/99,9/95,4%) do documento não foi remedido; o benchstat do documento não foi reproduzido em valor exato (outra execução, outra variância); não rodei os módulos satélites nem o CI remoto.
