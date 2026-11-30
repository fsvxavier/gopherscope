# Code Review — PR #39

**PR:** [BE-F3-005: resumo do execution trace em tracex](https://github.com/fsvxavier/gopherscope/pull/39)
**Merge:** `feat/BE-F3-005` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 04:21:56

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 2       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 6 | —                             |

Total de achados confirmados: **6**.

---

## 🟡 Médio (2)

### [M1] Memória cresce com o número de goroutines bloqueadas (RFC-0008 §3 pede memória constante)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Memória e robustez: leitura em fluxo
- **Área:** `tracex/summary.go:275 · tracex/summary.go:263-266 · tracex/summary_integration_test.go:17-33`

**📋 Descrição**

accumulator.goroutine guarda um pendingWait por goroutine bloqueada (waitFrom[id] com copyFrames(stack), até 12 quadros de 40 bytes) e um runnableFrom por goroutine pronta. Os tetos de 4000 chaves e 4096 intervalos limitam só a tabela agregada, não esses mapas por GoID. TestConstantMemory (tag integration) mede o heap retido depois de Summarize devolver, não o pico, usa um cobaia com poucas goroutines e, sob -race, um trace de 4 MiB contra orçamento de 8 MiB, que não consegue falhar.

**💥 Impacto**

Um serviço com goroutine vazada (muitas milhares bloqueadas) e trace dentro de max_trace_bytes (256 MiB) faz Summarize reter centenas de MiB, contra a promessa de RFC-0008 §3 e ADR-0007 §3 ('nunca guarda os eventos', memória constante). O caso é justamente o do detector de vazamento.

**🔁 Como reproduzir**

Teste temporário (removido): 100 mil goroutines bloqueadas em <-stop, trace.Start por 300 ms (1,75 MB, 311 mil eventos), Summarize sobre o buffer, HeapAlloc amostrado a cada 1 ms. Saída: base=50507KiB peak=129849KiB growth=77MiB, cerca de 0,77 KiB por goroutine bloqueada, para um trace de 1,7 MB.

**✅ Exemplo de correção**

```
Internar a pilha: guardar em pendingWait só a chave (reason+stack) já calculada e um ponteiro para o *Wait do mapa agregado, ou um índice de pilha internado em mapa limitado; e/ou limitar len(waitFrom) com um teto declarado e Warning ao atingi-lo.
```

**🧪 Testes de regressão**

TestConstantMemoryManyGoroutines: gera trace com 100 mil goroutines bloqueadas e confere que o pico (amostrador de HeapAlloc) fica abaixo de um orçamento por goroutine; trocar o orçamento de TestConstantMemory sob -race para menos que constMemTraceBytes.

**🔎 Validação**

Medido neste review, com goroutines e trace gerados in-process no go1.27.4. O valor em MiB varia com o coletor; a ordem de grandeza (linear no número de goroutines) é o ponto.

---

### [M2] archtest no go1.26.0 com -race fica a 0 a 4 s do -timeout 30s  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Verificação: toolchain mínimo
- **Área:** `internal/archtest/archtest_test.go:513-557 · internal/archtest/archtest_test.go:306-330`

**📋 Descrição**

GOTOOLCHAIN=go1.26.0 go test -race -timeout 30s -count=1 ./internal/archtest/: 30.041 s, 29.315 s e 26.089 s em três corridas; TestRules sozinho leva 18.7 s e, em paralelo com os demais, 25 a 28 s. No go1.27.4 o pacote leva cerca de 10 s. TestTraceImportOnlyInTracex (novo, t.Parallel) soma 5.8 a 6.4 s de CPU no go1.26.0 (varredura de todos os .go em /mnt/e). Não medi a linha de base sem o PR, mas TestRules e TestRules* já existiam; o PR acrescenta carga concorrente.

**💥 Impacto**

No CI com -timeout 30s no toolchain mínimo, o pacote passa a falhar de forma intermitente por tempo, e a falha parece regressão de arquitetura. AGENTS.md §2 exige go test -race -timeout 30s sempre.

**🔁 Como reproduzir**

GOTOOLCHAIN=go1.26.0 go test -race -timeout 30s -count=1 -v ./internal/archtest/ (3 vezes, no checkout em /mnt/e, sistema de arquivos lento do WSL).

**✅ Exemplo de correção**

```
Reduzir a carga: o T7 pode reaproveitar o listCache (um go list por módulo) em vez de nova varredura de arquivos, ou os testes lentos (TestRules) passam a compartilhar a listagem; ou o PR registra o teto aceito para o pacote.
```

**🧪 Testes de regressão**

Cronometrar o pacote no CI no go1.26.0 e falhar o review se passar de 20 s.

**🔎 Validação**

Três medições locais no go1.26.0 (log em scratchpad). O CI remoto não foi consultado, por instrução.

---

## 🔵 Baixo (4)

### [B1] Teto de GCRanges e de chaves de espera descarta a cauda sem Partial nem Warning  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Robustez: degradação limpa (R5)
- **Área:** `tracex/summary.go:298 · tracex/summary.go:323-326`

**📋 Descrição**

Ao passar de maxGCRanges (4096) os intervalos seguintes são ignorados em silêncio: o resumo guarda os primeiros, e o detector de GC (RFC-0008 §5 R1) veria o início do trace como se fosse o todo. A poda de esperas (4000 para 2000 chaves) é documentada como aproximação, mas Summary não sinaliza que houve poda.

**💥 Impacto**

Traces longos têm a fatia de GC enviesada para o começo sem aviso; ADR-0013 §3 pede que o relatório mostre a régua.

**🔁 Como reproduzir**

Trace com mais de 4096 ciclos/pausas/assistências de GC (cobaia de alocação por muitos segundos).

**✅ Exemplo de correção**

```
Quando o teto cortar, definir s.Warning (sem Partial=true, ou com ele) 'GCRanges truncated at 4096'; idem para a poda de esperas.
```

**🧪 Testes de regressão**

TestAccumulatorRanges/TestAddWaitPrunes passam a conferir o Warning.

**🔎 Validação**

Leitura do código; os testes atuais conferem o corte, não o aviso.

---

### [B2] trace.max_trace_bytes é declarado mas Summarize não recebe thresholds  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Contrato: ADR-0013 §1 e §7
- **Área:** `tracex/summary.go:85-92 · Arch/RFC/RFC-0008-execution-trace.md:131`

**📋 Descrição**

Summarize(ctx, r) usa detector.Thresholds{}.Get, isto é, sempre o padrão de 256 MiB. WithThresholds e --thresholds (ADR-0013 §1, §7) não alcançam o limite; TestDeclaredLimit só confere o padrão. A assinatura é a de RFC-0008 §4.1, e a lacuna está registrada em §10.1, por isso não reprovo. A BE-F3-007 ou a tarefa que ligar o coletor precisa fechar com uma variante (por exemplo SummarizeWith(ctx, r, limit) ou opção funcional), sem quebrar a assinatura de §4.1.

**💥 Impacto**

O usuário não consegue baixar nem subir o limite de leitura por configuração; o detector de trace herda o 256 MiB.

**🔁 Como reproduzir**

Configurar trace.max_trace_bytes=1048576 em Thresholds e chamar Summarize: o limite continua 256 MiB.

**✅ Exemplo de correção**

```
Acrescentar uma variante que receba o limite, e Summarize a chama com o padrão.
```

**🧪 Testes de regressão**

Teste que passa 64 KiB pela variante e espera Partial com Warning citando 64 KiB.

**🔎 Validação**

Leitura do código e do RFC §10.1 (lacuna registrada).

---

### [B3] TopWaits é dominado por goroutines do runtime e por esperas abertas fechadas no último evento  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Semântica do resumo
- **Área:** `tracex/summary.go:351-381 · tracex/summary.go:21-24`

**📋 Descrição**

No hotpath go1.27 as três primeiras esperas são 'system goroutine wait' (8.0 s, 2.0 s, 2.0 s) e 'chan receive'; no mutex-hot o Total de 'sync' chega a 30.2 s em um trace de 2.03 s (soma sobre goroutines concorrentes). Esperas ainda abertas são fechadas em a.last. No go1.26.0 há uma espera com Reason vazio. Não é defeito desta tarefa (detectores são da BE-F3-007), mas o godoc de Wait não avisa que Total soma goroutines e não é limitado por Duration.

**💥 Impacto**

O detector de BE-F3-007 que ler TopWaits[0] sem filtrar o runtime reportará ruído; empates de Total são ordenados por iteração de mapa (não determinístico).

**🔁 Como reproduzir**

Resumir tracex/testdata/go1.27/hotpath.trace e imprimir TopWaits (probe temporário, removido).

**✅ Exemplo de correção**

```
Documentar em Wait que Total soma as goroutines e inclui esperas abertas até o último evento; usar slices.SortStableFunc com desempate por Reason e Stack para ordem determinística; deixar o filtro de goroutines do sistema para a BE-F3-007.
```

**🧪 Testes de regressão**

Teste com dois Wait de Total igual: ordem estável entre execuções.

**🔎 Validação**

Saída do probe registrada na validação.

---

### [B4] Constantes 4000/2000, 4096, 12 e 20 sem nome em RFC; 4000 e 4096 inconsistentes  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Número mágico (ADR-0013 §4)
- **Área:** `tracex/summary.go:25-33 · Arch/RFC/RFC-0008-execution-trace.md:132-133`

**📋 Descrição**

São limites internos de memória e de forma da saída, não limiares de detector: ADR-0013 §4 proíbe constante numérica de decisão no algoritmo do detector, e tracex não decide nada. 12 quadros e 20 esperas vêm do contrato da tarefa; 4000, 2000 e 4096 são escolhas da implementação, registradas em RFC-0008 §10.1 e justificadas no comentário. Veredito: aceitável como constantes nomeadas, sem DeclareThreshold. Pendência: 4000 vs 4096 não têm motivo para diferir.

**💥 Impacto**

Nenhum funcional; só a leitura do RFC fica ambígua sobre o que é configurável.

**🔁 Como reproduzir**

n/a

**✅ Exemplo de correção**

```
Unificar em uma constante, ou registrar em RFC-0008 §5 que são limites internos não configuráveis.
```

**🧪 Testes de regressão**

n/a

**🔎 Validação**

Leitura de ADR-0013 §4 e do RFC.

---


## ❌ Descartados (falsos-positivos)

### [D1] Pseudo-versão do x/exp inexistente ou exigindo go mais novo

- **Área:** `go.mod:5`

**Motivo:** proxy.golang.org devolve .info e .mod; o .mod declara go 1.26.0 e a raiz continua go 1.26.0.

---

### [D2] go.sum com x/tools inesperado

- **Área:** `go.sum:3-4`

**Motivo:** go list -deps -test mostra x/exp/trace.test importando x/tools/txtar; go mod tidy conta os testes da dependência. Só o texto do RFC estava impreciso (corrigido no commit do review).

---

### [D3] Tipo do x/exp na API pública ou import fora de tracex

- **Área:** `tracex/summary.go · internal/archtest`

**Motivo:** TestNoExpTypesInAPI passa; import de prova em collector/ faz TestTraceImportOnlyInTracex falhar citando collector.

---

### [D4] Ponteiro para a tabela da geração retido pelo Stack

- **Área:** `tracex/summary.go:381-388`

**Motivo:** copyFrames itera Stack.Frames() no ato e copia Func, File e Line; o Stack não é guardado (go doc: Frames() iter.Seq[StackFrame]).

---

### [D5] Pânico, trace truncado ou lixo derrubam a sessão

- **Área:** `tracex/summary.go:95-125`

**Motivo:** recover vira ErrUnsupported; truncated devolve resumo parcial com ErrTruncated; FuzzSummarize 20 s, 444 mil execuções, sem falha.

---

### [D6] Caminho absoluto nos traces gravados

- **Área:** `tracex/testdata/*`

**Motivo:** grep -a por /home, /mnt, /tmp, /Users, /root, /var, /usr: nenhum. Gravado com -trimpath; só caminhos de módulo e runtime/...

---


---

## Veredito, verificações e conferências (AGENTS.md §5)

**Veredito: aprovado com ressalvas.** Nenhum achado crítico ou alto. Ressalvas: M1 (memória cresce com goroutines bloqueadas, contra RFC-0008 §3) e M2 (archtest a 26-30 s no go1.26.0 com `-race -timeout 30s`) devem ser tratados ou registrados antes de a tarefa ser marcada concluída; B1 a B4 podem seguir para a BE-F3-007.

**Revisado:** PR #39, branch `feat/BE-F3-005` (5b75911), base `develop`, tarefa BE-F3-005 (dependência formal BE-F3-004; a real foi adiantada pelo orquestrador). Skills: `anti-hallucination`, `pr-review`, `go-performance-evidence`, `go-pprof-profiling` não necessária.

| Comando | Resultado |
|---|---|
| `make build test lint archtest doc-check acervo-check coverage-check` | todos exit 0; lint 0 issues (raiz e tests/live); cobertura 99.5% (limiar 98%), `tracex` 100% |
| `go test -race -timeout 30s -cover -count=1 ./tracex/` | `ok 1.872s coverage: 100.0%` |
| `GOTOOLCHAIN=go1.26.0 go test -race -timeout 30s ./tracex/ ./internal/archtest/` | ok; archtest 30.041 s, 29.315 s, 26.089 s (ver M2); go1.27.4: cerca de 10 s |
| `go test -run FuzzSummarize -fuzz FuzzSummarize -fuzztime 20s -fuzzminimizetime 0 ./tracex/` | PASS, 444 163 execuções, 519 entradas no corpus, sem falha (sem race, ~22 mil exec/s) |
| `go test -tags integration -run TestConstantMemory ./tracex/` | PASS (7.7 s sem race, 6.5 s com race e trace de 4 MiB) |
| `bash tools/checktree.sh`, `go vet ./...`, `gofmt -l .`, `go mod tidy && go mod verify` | `ok`; sem saída; sem saída; `all modules verified` (tidy não alterou go.mod/go.sum) |

**Dependência `golang.org/x/exp`:** `v0.0.0-20261124000051-d6646c509b6d` existe no proxy (`.info` com hash d6646c5), o `.mod` declara `go 1.26.0`. É a segunda dependência permitida (PRJ-05 §3). `go.sum` ganha `x/tools v0.53.0` (zip e `/go.mod`): vem dos testes de `x/exp/trace` (`x/tools/txtar`), esperado; o texto do RFC dizia "só no /go.mod" e foi corrigido neste review. `x/exp/trace` só aparece em `tracex` (T7 com prova negativa: import em `collector` falha o teste citando `collector`); nenhum tipo do x/exp na API (`TestNoExpTypesInAPI`).

**API do x/exp/trace conferida com `go doc` na versão fixada:** `NewReader(io.Reader) (*Reader, error)`, `(*Reader).ReadEvent() (Event, error)`, `Event.Kind/StateTransition/Range/Metric`, `Stack.Frames() iter.Seq[StackFrame]`, `Value.Uint64`. `copyFrames` copia Func, File e Line no ato e não guarda o `Stack` (que aponta para a tabela da geração).

**Tetos (4096, 4000/2000, 12, 20):** limites internos de memória e de forma da saída, não limiares de detector; ADR-0013 §4 não os alcança (ver B4). `trace.max_trace_bytes` é o único limiar e está declarado; `Summarize` não recebe thresholds, lacuna registrada em RFC-0008 §10.1 (ver B2).

**Traces gravados:** sem caminho absoluto (`grep -a` por /home, /mnt, /tmp, /Users, /root, /var, /usr: vazio; só caminhos de módulo e `runtime/...`, gravados com `-trimpath`). `make record` ganhou a linha `traces`.

**Documentação do código (§7):** godoc em inglês, cabeçalho em todo arquivo novo, `doc.go` presente, `make doc-check` ok.

**Sem conferência:** CI remoto (ignorado por instrução); pico de memória de um trace de 256 MiB real; baseline de tempo do archtest sem o PR; `go tool trace -d=parsed` sobre as fixtures; `make record` não foi rodado (regrava fixtures); PLANO_STATUS e a linha de status da tarefa (competência do orquestrador).
