# RFC-0008 — Execution trace: coleta, gravador de voo e detectores

- **Status:** rascunho
- **Data:** 2026-11-22
- **Decisões que implementa:** ADR-0007, ADR-0013
- **Origem:** pedido do owner na thread do projeto
- **Referências:** PRJ-04, PRJ-09, PRJ-11, PRJ-12, RFC-0003

## 1. Problema

Três problemas do catálogo só aparecem na linha do tempo do runtime: falta de paralelismo, latência de GC e latência de escalonador (PRJ-04 §3.3, §3.5). O trace gera muito dado e o leitor é experimental.

## 2. Escopo e fora de escopo

- **Escopo:** coleta por janela, gravador de voo, leitura em fluxo, `rt.gc_latency`, `rt.sched_latency`, `conc.low_parallelism`.
- **Fora de escopo:** interface de visualização de trace (a pessoa baixa o `trace.out` e usa `go tool trace`).

## 3. Modelo

| Conceito | Definição |
|---|---|
| **Janela de trace** | `trace.Start(w)` … `trace.Stop()` por um tempo curto (padrão 5 s) |
| **Gravador de voo** | `trace.FlightRecorder` ligado de forma contínua; `WriteTo` grava a janela recente (PRJ-12 §2 V6) |
| **Resumo de trace** (`TraceSummary`) | o que `tracex` extrai num passe: tempo por estado de goroutine, ocupação por processador lógico, intervalos de GC, maiores esperas com pilha |

`tracex` lê o trace em fluxo com `trace.NewReader` e `ReadEvent` (PRJ-12 §2 V7) e nunca guarda os eventos: acumula só o resumo.

## 4. Contratos

### 4.1 Ports (assinaturas Go)

```go
package tracex

type Summary struct {
	Duration      time.Duration
	Procs         int
	ProcBusy      time.Duration            // soma do tempo com goroutine rodando, em todos os Ps
	RunnableWait  Histogram                // tempo entre "pronta" e "rodando"
	GCRanges      []Range                  // intervalos de GC e de assistência
	TopWaits      []Wait                   // maiores esperas, com pilha e motivo
	TopRunnable   []Wait                   // maiores esperas prontas, com pilha e motivo (BE-F5-013, revisão de 2026-12-01)
	EventsRead    int
}

func Summarize(ctx context.Context, r io.Reader) (*Summary, error)
```

### 4.2 Rotas HTTP

Não se aplica (RFC-0009).

### 4.3 Eventos

Não se aplica.

## 5. Algoritmos e regras

Os nomes dos tipos de evento e de transição de estado de `golang.org/x/exp/trace` usados em cada regra serão fixados na primeira tarefa de trace, com trace gravado como fixture `[não verificado: eventos exatos]`. As regras abaixo definem **o que** se mede.

- **R1 — `rt.gc_latency`.** Soma do tempo em ciclos de GC e em assistência de marcação feita por goroutines da aplicação, dividida pela duração. Dispara quando a fração em GC passa de `gc_time_share` ou quando a assistência passa de `gc_assist_share`. O problema é do processo; a evidência cruza com os maiores alocadores do perfil `allocs` da mesma sessão (RFC-0005 §5 R2).
- **R2 — `rt.sched_latency`.** Do histograma de espera por processador: dispara quando o percentil 99 passa de `sched_p99`. Evidência: p50, p99, máximo, `GOMAXPROCS`. Sugestões: conferir limite de CPU do contêiner contra `GOMAXPROCS` e conferir `cpu.busy_loop`.
- **R3 — `conc.low_parallelism`.** `u = ProcBusy / (Duration × Procs)`. Dispara quando `u` fica abaixo de `parallel_min_util` **e** existe, entre as maiores esperas, um ponto de sincronização do usuário que concentra mais de `parallel_wait_share` do tempo bloqueado. O local é esse ponto. Confiança `low`: serviço sem carga também tem `u` baixo, por isso a segunda condição.
- **R4 — Limite de leitura.** `Summarize` para depois de `max_trace_bytes` e devolve resumo parcial com aviso.
- **R5 — Degradação.** Erro de leitura não derruba a sessão: os três detectores viram "não avaliado" e o `trace.out` continua disponível para download (ADR-0007).
- **R6 — Gravador de voo.** Só liga com `WithFlightRecorder`. Uma receita pode pedir "trace da janela recente": chama `WriteTo` em vez de abrir janela nova. Só existe um gravador por processo; se a aplicação já tem o seu, a opção falha em `New` com erro claro.

Limiares padrão (ADR-0013), a calibrar:

| Limiar | Padrão |
|---|---|
| janela de trace | 5 s |
| `max_trace_bytes` | 256 MiB |
| `gc_time_share` | 10% |
| `gc_assist_share` | 5% |
| `sched_p99` | 10 ms |
| `parallel_min_util` | 30% |
| `parallel_wait_share` | 50% |

## 6. Estados e erros

`trace.Start` falha se já há trace ativo: o passo vira `Skipped`.

## 7. Segurança

O trace bruto contém nomes de função, rótulos de tarefa e mensagens de `trace.Log` da aplicação. O download exige a mesma autorização da página (RFC-0012).

## 8. Observabilidade

Bytes e eventos lidos, e se o resumo foi parcial.

## 9. Plano de teste

- **T1.** `Summarize` sobre trace gravado do Go 1.26 e do 1.27 devolve resumo estável.
- **T2.** Trace truncado: erro tratado, sessão conclui (R5).
- **T3.** Programa-cobaia `serial`: trabalho paralelizável atrás de um lock global; R3 aponta o lock.
- **T4.** Programa-cobaia `gcheavy`: R1 dispara.
- **T5.** Programa-cobaia `oversub`: mais goroutines de CPU que processadores; R2 dispara.
- **T6.** Gravador de voo: liga, grava, desliga; segunda instância falha com erro claro.
- **T7.** Teste de arquitetura: só `tracex` importa `golang.org/x/exp/trace`.

## 10. Abertos

- Eventos exatos por regra: fechado em §10.1 (BE-F3-005, sondagem de 2026-11-27).

### 10.1 Revisões registradas

- **2026-11-27 — Eventos usados por regra (BE-F3-005, Passo 1).** Sondagem com `golang.org/x/exp/trace@v0.0.0-20261124000051-d6646c509b6d` (o módulo não tem tag: só pseudo-versão; `go 1.26.0`), em `runtime/trace` gravado por cargas de mutex, alocação e GC, nos toolchains go1.27.4 e go1.26.5. A API conferida com `go doc`: `NewReader`, `(*Reader).ReadEvent`, `Event.Kind/Time/Goroutine/Proc/StateTransition/Range/Metric`, `StateTransition.Goroutine()/Proc()/Stack`, `ResourceID.Goroutine()/Proc()`, `Stack.Frames()`.
  - **Campo do `Summary` → evento, campo e transição:**

    | Campo | Evento (`EventKind`) | Campo usado | Transição / valor |
    |---|---|---|---|
    | `Duration` | todos (inclui `EventSync`) | `Event.Time()` do primeiro e do último evento | `Time.Sub` |
    | `Procs` | `EventMetric` | `Metric().Name == "/sched/gomaxprocs:threads"`, `Metric().Value.Uint64()` (último valor) | fallback: processadores distintos em `ResourceProc` |
    | `ProcBusy` | `EventStateTransition` (`ResourceProc`) | `StateTransition().Proc()` (de, para) | soma do tempo entre `→ ProcRunning` e `ProcRunning →` |
    | `RunnableWait` | `EventStateTransition` (`ResourceGoroutine`) | `Resource.Goroutine()`, `Goroutine()` (de, para) | `→ GoRunnable` até `→ GoRunning`, por goroutine (`Resource.Goroutine()`, não `Event.Goroutine()`, que é o estado anterior) |
    | `GCRanges` | `EventRangeBegin`, `EventRangeActive`, `EventRangeEnd` | `Range().Name` e `Range().Scope` (par por nome e escopo) | nomes com `GC` observados: `GC concurrent mark phase` (escopo None), `GC incremental sweep` (Proc), `GC mark assist` (Goroutine, só às vezes), `stop-the-world (GC sweep termination)` e `stop-the-world (GC mark termination)` (Goroutine) |
    | `TopWaits` | `EventStateTransition` (`ResourceGoroutine`) | `StateTransition().Reason` e `StateTransition().Stack` do evento que entra em espera | `→ GoWaiting` (vindo de outro estado) abre a espera; `GoWaiting →` fecha; `Waiting → Waiting` não muda nada |
    | `EventsRead` | qualquer | contagem de `ReadEvent` que devolve evento | — |

  - **Razões de espera observadas** (`StateTransition().Reason`, nos dois toolchains): `sync` (mutex), `sleep`, `chan receive`, `preempted`, `system goroutine wait`, `GC background sweeper wait`, `GC mark assist wait for work`. Vazio em `NotExist→Runnable`, `Waiting→Runnable` e nas transições de início.
  - **Alocação de assistência:** o nome `GC mark assist` (intervalo, escopo Goroutine) apareceu em 1.27.4 e **não** apareceu em uma corrida de 1.26.5 com a mesma carga. `Range.Assist` só é `true` quando o intervalo aparece; o detector de GC (R1) não pode depender dele sozinho e usa também a razão `GC mark assist wait for work`.
  - **`Stack` pina memória:** `trace.Stack` guarda um ponteiro para a tabela de eventos da geração (`table *evTable`). `tracex` copia no máximo 12 quadros (`StackFrame` → `Frame`) no momento do evento e não guarda o `Stack`.
  - **Erros de entrada** (trace de 1,5 s, 47 KiB, 4 processadores):
    - 4 KiB aleatórios: `NewReader` falha com `bad file format`; nenhum evento sai → `ErrUnsupported`.
    - primeiros 60%: `NewReader` passa; o primeiro `ReadEvent` devolve 1 evento e depois `failed to read full batch` (não é `io.EOF`) → resumo parcial com `ErrTruncated`.
    - `io.LimitedReader` com limite que cobre o trace inteiro: lê até `io.EOF`, sem erro; o limite de `tracex` vem do próprio `Summarize` (R4).
    - leitor que entra em pânico: o pânico sai de `NewReader` ou de `ReadEvent` (o pacote não o trata) → `recover` em `tracex` → `ErrUnsupported`.
  - **Procs de referência:** o gravador de fixtures fixa `runtime.GOMAXPROCS(4)` antes de `trace.Start`; o teste confere `Procs == 4` contra a métrica `/sched/gomaxprocs:threads` do próprio trace.
  - **Divergências com o roteiro:** nenhuma no nome dos eventos. Os `Summary` deste RFC ganharam `BytesRead`, `Partial` e `Warning`, como pedido em §4.1 e R4 (lacuna registrada em BE-F3-005).
- **2026-11-27 — Implementação de `tracex` (BE-F3-005, Passos 3 a 7): diferenças e decisões.**
  - **Limite de bytes:** `trace.max_trace_bytes` (256 MiB, `bytes`, domínio [0, +∞)) é declarado em `tracex` por `detector.DeclareThreshold`. A assinatura de §4.1 não recebe thresholds, então `Summarize` usa o padrão declarado. **Lacuna:** o valor em uso por sessão não chega ao pacote; a tarefa que ligar `detector.Thresholds` ao coletor fecha isso.
  - **GC (R1):** `GCRanges` guarda só `GC concurrent mark phase`, `GC mark assist` (com `Assist`) e `stop-the-world (GC …)`. A varredura de fundo (`GC incremental sweep`, um intervalo por processador) fica de fora: num trace de 550 KiB eram mais de 12 mil intervalos. A tabela tem teto de 4096 entradas.
  - **Esperas (R3):** a chave é a razão mais a pilha de até 12 quadros copiados (o `trace.Stack` guarda a tabela da geração, por isso não é mantido). No máximo 4000 chaves; ao chegar lá, a tabela é podada para as 2000 maiores. A poda é aproximação na cauda.
  - **Memória constante (RFC-0008 §3):** o teste roda com 50 MiB sem `-race` (cerca de 9 s no total). Sob `-race` roda com 4 MiB: o resumo de 50 MiB levou cerca de 65 s sob race, acima do limite de 30 s do `go test`. Desvio de escala, registrado aqui.
  - **Fuzz:** `FuzzSummarize` lê no máximo 64 KiB e roda com `-fuzzminimizetime 0`. Com a minimização ligada, sob race, os workers paravam em 0 exec/s após cerca de 250 execuções. Com ela desligada, a 20 s: 29 749 execuções, cerca de 1000 exec/s, sem falha.
  - **Versão do `golang.org/x/exp`:** `v0.0.0-20261124000051-d6646c509b6d` (o módulo não tem tag; é a pseudo-versão mais nova do proxy em 2026-11-27), `go 1.26.0` no módulo, então a diretiva da raiz continua `go 1.26.0`. `go.sum` ganha as linhas do `golang.org/x/tools v0.53.0` (o hash do zip e o do `/go.mod`): os testes de `x/exp/trace` importam `x/tools/txtar` e o `go mod tidy` os conta (conferido na revisão de PR #39 com `go list -deps -test`); nenhum `require` novo entrou no `go.mod` além do `x/exp`.
  - **Gravação:** `make record` ganhou a linha `traces`, que grava só `tracex/testdata/<goX.Y>` e não regrava os perfis pprof. O alvo continua construindo o gravador em `/tmp` (anterior a esta tarefa).
  - **Cobertura:** `tracex` em 100% (`coverage-check` do módulo raiz em 99,5%, limiar 98%).
- **2026-11-27 — Rodada 2 (revisão do PR #39, relatório em `docs/pr-review/gopherscope/39/`).**
  - **Memória por goroutine (M1, RFC-0008 §3):** as esperas abertas e as goroutines prontas ficam numa tabela limitada a `maxEntries` (4096). A espera aberta guarda só o instante e um ponteiro para o `Wait` de sua razão e pilha; a pilha é copiada uma vez por chave, não por goroutine. O excedente é contado e reportado no `Warning`. Medido com 100 mil goroutines bloqueadas e trace de 1,7 MB, pico do heap vivo durante o `Summarize` menos o pico do leitor sozinho: antes, 20,4 MiB sem race e 17,4 MiB com race; depois, 247 KiB sem race e 0 KiB com race. O próprio leitor do `golang.org/x/exp/trace` cresce cerca de 13 MiB nesse trace (ele monta a geração inteira); isso é comportamento do leitor, fora do acumulador, e não é coberto por §3. **Registrado para a BE-F3-007 e para o dono do RFC decidirem** se a memória constante vale também para o leitor (ex.: leitura em janela menor, ou troca do leitor).
  - **Teto e aviso (B1):** ao atingir o teto, as entradas excedentes são descartadas ou podadas e contadas; `Summary.Warning` diz quantas, por tabela. `Partial` continua reservado à leitura interrompida.
  - **Esperas do runtime fora de `TopWaits` (B3):** `TopWaits` lista só as esperas do programa. Ficam de fora as razões `system goroutine*` e `GC*` (goroutines do sistema e coletor). A regra R3 pede "um ponto de sincronização do usuário"; a razão para filtrar está aqui. Os intervalos do coletor continuam em `GCRanges`. **`Total` soma as goroutines** e pode passar de `Duration`; a espera ainda aberta no último evento é fechada nele. Empates de `Total` são ordenados por razão e depois pela pilha (ordem igual a cada execução).
  - **Teto único (B4):** `maxEntries` (4096) serve às tabelas de goroutines, esperas e intervalos de GC; a poda mantém a metade (2048). Não há motivo para valores diferentes.
  - **Tempo do `internal/archtest` no go1.26.0 com `-race` (M2):** a listagem das regras deixou de rodar `go list` e passou a ler as fontes com `go/parser` (só os imports, todos os arquivos, sem restrição de build tag). Medido no mesmo toolchain e na mesma máquina: antes do PR (`bd91c61`) 20,6 a 20,8 s; antes desta rodada 21,0 a 22,8 s; depois 4,8 a 5,9 s. A leitura conta todos os arquivos, por isso é mais estrita que `go list`; `TestRules` no repositório real continua sem violação.
  - **Medição da memória:** `TestConstantMemory` e `TestConstantMemoryManyGoroutines` medem o pico do heap vivo amostrando a cada 20 ms (com `runtime.GC` antes de cada leitura) e subtraem o pico do leitor sozinho.
- **2026-11-27 — coleta de trace e gravador de voo (BE-F3-006): decisões e lacunas.**
  - **API conferida na fonte** (`go doc runtime/trace`, toolchains go1.26.0 e go1.27.4): `NewFlightRecorder(cfg) *FlightRecorder` não devolve erro; `(*FlightRecorder).Start() error` falha se o gravador já roda no processo ou se há trace ativo; `Stop()` bloqueia até terminarem os `WriteTo` em curso; `WriteTo(w)` falha se o gravador está parado; `Enabled()`. `trace.Start(w) error`, `trace.Stop()` e `trace.IsEnabled() bool` existem nos dois toolchains. O gravador e uma janela de `trace.Start` podem rodar juntos: `TestFlightThenWindow` fixa esse comportamento.
  - **Lacuna de R6 resolvida:** `New` chama `Flight.Start` (`collector.NewFlight`), e o erro vira `collector.ErrFlightActive` embrulhando o erro da runtime (`%w: %w`). A biblioteca só descobre a segunda instância tentando iniciar. Um segundo gravador no processo (de fora ou desta biblioteca) falha com esse erro; `TestSecondFlightFails`, `TestFlightSkipsWithoutStart` e `TestWithFlightRecorderTwice` cobrem os dois casos.
  - **Gravador contínuo (R6, §3):** o texto de §3 diz "ligado de forma contínua". A implementação o liga só com `WithFlightRecorder` (opt-in) e o desliga em `Scope.Close`; não há goroutine própria do gravador. Isso fica dentro de ADR-0006 (sem goroutine permanente, sem mudança fora de sessão) porque a permanência é a escolha explícita de quem integra, e não da biblioteca.
  - **Trace na receita (RFC-0002 §5 R6):** o passo de trace é planejado entre os demais e depois da janela de CPU; `TestStepOrder` confere que ele começa depois do fim do passo de CPU. Com `RecentTrace`, o passo usa `Flight.Snapshot` e não abre janela (`TestRecentTraceUsesFlight`, abaixo de 500 ms); sem gravador, `Skipped` com `flight recorder not enabled`.
  - **Trace fora da análise pprof:** o trace bruto não entra em `analysis.Load`, porque não é protobuf pprof: `parse` o recusaria e geraria um aviso em toda sessão de `gc-latency`. O trace entra no relatório só pelo resumo (`tracex.Summarize`, BE-F3-007).
  - **Trace não servido por download (decisão do orquestrador, 2026-11-27):** `GET /sessions/{id}/profiles/trace` responde 404 `not_found`. Ver RFC-0009 §10.1 e RFC-0012 §10.1. O trace continua analisável por `tracex.Summarize`.
  - **`Scope.Close`:** desliga o gravador e cancela a sessão em andamento, que termina como cancelada (`TestCloseCancelsSession`). **Não espera** a sessão retornar: o roteiro falava em "espera ou cancela", e a espera exigiria sincronizar com `Runner.Collect`, que já libera a vaga em todo retorno. Registrado como escolha.
  - **Limite `MaxTraceWindow`:** a validação de BE-F2-003 (`httpapi/limits.go`, `checkWindow`) confere `rc.Window` contra `MaxTraceWindow` em receitas com trace. A API não define `Recipe.TraceWindow`; a janela de trace de `gc-latency` e `full` é a constante `traceWindow` (5 s, ADR-0013), menor que o máximo padrão (30 s). **Lacuna:** se uma receita futura expuser `TraceWindow` pela API, a conferência tem de ser estendida a esse campo.
  - **Lacuna de `Recipe`:** `Recipe` está em `collector/collector.go`, não em `collector/recipe.go`; os campos `TraceWindow` e `RecentTrace` foram acrescentados ali. A fila não lista `collector/collector.go` nem `gopherscope.go` entre os arquivos; ambos foram alterados.
  - **Validação:** receita com `trace` exige `TraceWindow > 0` ou `RecentTrace`; `TraceWindow` negativo é `ErrRecipe` (`TestTraceWindowNegative`).
- **2026-11-27 — detectores de runtime (BE-F3-007): revisão registrada.** Tarefa: `rt.gc_latency`, `rt.sched_latency` e `conc.low_parallelism` em `detector/rt`, com as cobaias `serial`, `gcheavy` e `oversub`.
  - **Ciclo de import desfeito (motivo: `analysis → tracex → detector → analysis`).** O `DeclareThreshold(trace.max_trace_bytes)` saiu de `tracex`; `tracex` exporta `DefaultMaxBytes` (256 MiB) e não importa `detector` (`go list -deps ./tracex` não lista o módulo `detector`). O limiar não é declarado no registro de `detector/rt`: nenhuma regra o lê, e declará-lo mostraria no relatório um valor sem efeito. **Lacuna:** o limite por sessão continua sem chegar a `tracex`.
  - **Trace no Bundle.** `analysis.Load` guarda os bytes do trace sem passar pelo parse de pprof; `gopherscope.go` deixa de descartá-los. `Bundle.Trace()` e `Bundle.TraceErr()` leem uma vez, sob `sync.Once`. `Bundle.HasKind(KindTrace)` é verdadeiro com resumo e sem erro, ou com `ErrTruncated` (o resumo parcial vira nota "trace lido em parte"). `detector.missing()` usa `HasKind`; o motivo do não avaliado é o do descarte ou o erro de leitura. `Bundle.Origin` e `analysis.PackageOf` expõem a classificação de origem a `detector/rt`. Trace truncado e trace ilegível têm teste em `detector` e em `analysis`.
  - **Correção de BE-F3-005: `ProcBusy` perdia intervalos em `Running → Running`.** `tracex.accumulator.proc` abria o intervalo do novo estado antes de fechar o anterior, então a transição `Running → Running` (um processador que troca de goroutine sem ficar ocioso) zerava o tempo do trecho que terminava. Com a ordem corrigida, `oversub` passou de 0,0001 para 1,0 de ocupação. Teste em `TestAccumulatorProcs`.
  - **`Procs` antes do `trace.Start`.** O resumo lê `GOMAXPROCS` da métrica do início do trace. Sem fixar antes, `oversub` (que fixa 2 dentro de `Run`) saía com `Procs = 8`. `testprog.Program.Procs` é fixado antes da janela (`CollectTrace` e `tools/record`).
  - **Limiares.** `rt.gc_time_share` 0,10; `rt.gc_assist_share` 0,05; `rt.sched_p99` 10 ms; `conc.parallel_min_util` 0,30; `conc.parallel_wait_share` 0,50 (tabela desta seção). **`rt.sched_min_samples` (100) não está na tabela:** entra aqui como proteção contra o p99 de poucas esperas (abaixo do mínimo, a regra vira não avaliada). Comparações estritas: uma fração igual ao limiar não dispara.
  - **Fração de `conc.low_parallelism`.** O denominador é a soma das esperas de `TopWaits` que têm quadro do programa (não só de `runtime`): as esperas das goroutines do próprio trace (`runtime.traceStartReadCPU`) não diluem a fração. `TopWaits` lista só as maiores, então a fração é limite superior (atalho registrado no código).
  - **Local de `rt.sched_latency`: proxy.** O resumo não guarda pilha das esperas prontas; o local é o quadro de usuário da maior espera de `TopWaits` que tem um. Atribuição `nearest`. Lacuna: §5 R2 pede o quadro mais frequente entre as goroutines que esperaram, e isso exige pilhas de esperas prontas no `Summary`.
  - **Local de `rt.gc_latency`.** Vem do maior sítio de usuário de `alloc_space` no perfil `allocs` da sessão. Sem `allocs`, o achado sai com confiança `low`, sem local e com a nota "colete allocs na mesma sessão".
  - **Notas e motivos em inglês (revisão do PR #44, rodada 2).** O `Note` das evidências e o motivo de `not_evaluated` vão no JSON e não passam pelo texto (RFC-0004 §10.1, 2026-11-26), então saem em inglês: "collect allocs in the same session to point at the allocator" (substitui a nota acima), "trace read in part: <aviso>" e "rt.sched_latency: N waits, below rt.sched_min_samples (M)".
  - **Gravidade** (não definida no RFC; decisão desta tarefa): `rt.gc_latency` e `rt.sched_latency` `medium`; `conc.low_parallelism` `low`. A confiança segue o catálogo (`report/catalog.go`).
  - **Primeira evidência = valor do problema** (o texto do catálogo usa `Primary`): `gc_time_share`; `runnable_wait_p99`; `idle_share` (1 − ocupação) para `conc.low_parallelism`.
  - **Cobaia `gcheavy` corrigida sem `sync.Pool`.** O Pool descarta uma parte dos `Put` de propósito sob o detector de corrida, e a versão corrigida voltava a alocar. A corrigida reutiliza um buffer.
  - **Cobaia `serial` com 16 processadores.** Com 8, a ocupação da versão defeituosa ficava em 0,25 a 0,27, a 0,03 do limiar. Com 16, fica em 0,12 a 0,14 (medido nos dois toolchains), e a corrigida em 0,99.
  - **Janela das cobaias: 2 s, não 3 s.** O teto de `testprog.maxWindow` (2 s, PRJ-08 §2) vale também para `CollectTrace`.
  - **Marcação:** `// gopherscope:expect <código>`, o marcador que `testprog.Expectations` já lê (o roteiro citava `// want:`).
  - **Gc mark assist no go1.26.** Nos traces gravados, `GC mark assist` aparece nos dois toolchains. `gcheavy` dispara por `gc_time_share` nos dois (go1.26: fração de ciclos 0,24 e assistência 0,23; go1.27: 0,31 e 0,28). O ramo de assistência é provado também pelo caso sintético.
  - **Fixtures:** `detector/rt/testdata/recorded/<goX.Y>/{serial,gcheavy,oversub}[-fixed].trace`, gravados por `tools/record rt` com `-trimpath` (sem caminho absoluto). Fonte de linha: os marcadores de `internal/testprog/*/main.go`; se o código-fonte mudar, grave de novo.
  - **Teste ao vivo fora do pacote:** `internal/rtlive` (tag `integration`), porque o pacote `detector/rt` passaria de 30 s sob `-race` com as cobaias ao vivo. Excluído de `tools/coverage/thresholds.yaml`.
- **2026-11-27 — exceção de local vazio e confiança do proxy de `rt.sched_latency` (BE-F3-007, revisão M1/M2 do PR #44).** (a) Local vazio com `attribution=user`: `rt.gc_latency` sem `allocs` e `rt.sched_latency` sem quadro de usuário em nenhuma espera. O enum de DER-02 §3 não tem `process`, então vale o precedente de `cpu.gc_pressure` (RFC-0004 §10.1, 2026-11-26), que deixava a opção `process` para esta tarefa; a opção fica fechada. Registrado em DER-02 §3 (nota de 2026-11-27), sem mudar nome de campo. (b) Quando `rt.sched_latency` tem local pelo proxy de `TopWaits`, a atribuição é `nearest`, a confiança é `low` (em vez do `medium` do catálogo) e a evidência `runnable_wait_p99` traz a nota "approximate location" (em inglês, porque o `Note` vai ao JSON). (c) Testes: `TestGCNoSiteAttribution`, `TestSchedLocation` e `TestSchedNoUserWait`.
- **2026-12-01 — BE-F5-013 criada (decisão do owner): local de `rt.sched_latency` pela pilha das esperas prontas.** No exemplo copiado da cobaia `oversub` (BE-F5-012; números medidos na execução da BE-F5-012 e relatados pelo orquestrador, não conferidos nesta entrada), o proxy de `TopWaits` (entrada de 2026-11-27 acima) pôs o local em `main.scenario main.go:96`, a linha do `s.Run` da própria sessão, em 8 de 8 execuções, com e sem `-race`; a versão corrigida disparou em 1 de 2, com p99 de 1 s. (a) **Furo:** o texto de §5 R2 não tem regra de local; a frase "§5 R2 pede o quadro mais frequente" da entrada de 2026-11-27 não tem apoio em R2. A BE-F5-013 define a regra (função de usuário com o maior tempo somado de espera pronta, linha de maior tempo dentro dela; PRJ-04 §6 item 1) e acrescenta `TopRunnable` ao `Summary` de §4.1, ambos por revisão registrada aqui. (b) **p99 acima do máximo:** `Histogram.Quantile` devolve o limite superior do balde (décadas de 1 µs a 10 s), por isso o relatório mostrou p99 = 1 000 000 000 ns com máximo de 725 635 584 ns. No limiar padrão de 10 ms, que é limite de balde, a decisão é exata (dispara se e só se mais de 1% das esperas passam de 10 ms), então o p99 de 1 s da versão corrigida mostra esperas reais entre 100 ms e 1 s, e a causa do disparo fica para a investigação da BE-F5-013. (c) A pilha das esperas prontas existe na fonte de `golang.org/x/exp/trace` na versão do `go.mod` (`event.go`, `Event.StateTransition`): `GoStop` (`Running→Runnable`) e `GoCreate` (`NotExist→Runnable`) trazem pilha; `GoUnblock` e `GoSwitch` (`Waiting→Runnable`) e `GoSyscallEndBlocked` (`Syscall→Runnable`) não; `EvGoStatus` e `EvGoStatusStack` também preenchem `Stack`, na fronteira de geração (`event.go`, revisão do PR #96), e a BE-F5-013 usa a pilha do bloqueio anterior da goroutine no primeiro caso.
- **2026-12-01 — medição do falso positivo do `-fixed` de `oversub` e correção da cobaia (BE-F5-013, ramo A).** (a) **Antes, máquina livre:** a sessão real (collector.Recipe do exemplo `problem-rt-sched-latency`, trace de 2 s) rodou 30 vezes em processos separados; 22 passaram e 8 dispararam `rt.sched_latency` na versão corrigida (p99 de 18 a 20 ms, limiar de 10 ms). O trace de cada sessão foi lido com `golang.org/x/exp/trace` (StateTransition, `Goroutine()`, `Event.Proc()`). Havia 70 esperas prontas acima de 10 ms; em 68 delas os 2 processadores estavam ocupados (P ocioso em 2); 69 das 70 esperas eram de goroutines do runtime e da coleta do trace (`runtime.traceAdvancerState`, `runtime.traceStartReadCPU`, `runtime.goschedIfBusy`), esperando um processador, e 70 das 70 tinham goroutine de carga rodando nos processadores. A goroutine da sessão e do runtime não ocupava o processador: quem esperava era ela. (b) **Causa:** falta de folga. Os dois trabalhadores da correção ocupavam os dois processadores sem ceder, e as goroutines do runtime e da coleta ficavam prontas por cerca de 10 a 20 ms, até o preempt do sysmon. (c) **Mudança (ramo A da tarefa):** a correção da cobaia `internal/testprog/oversub` e a do exemplo passam a usar GOMAXPROCS-1 trabalhadores (um processador livre). O defeito não muda. Traces de `oversub` regravados com `tools/record rt` nas duas versões do Go (go1.27.4 e go1.26.5); `serial` e `gcheavy` não foram regravados. `internal/testprog/MANIFEST.json` atualizado nas quatro entradas de `oversub`; `make record-check` sai com 0. (d) **Depois, máquina livre:** o exemplo, `TestProblemFound` e `TestFixedClean`, rodou 10 vezes em processos separados com 10 de 10 aprovadas (defeito dispara em `churn`, correção sem achado); `TestLiveOversub`, 10 de 10 aprovadas (defeito dispara, correção sem achado). Carga do host de 2,1 a 3,4, com três contêineres (omniroute, bifrost, freellmapi), e a stack da BE-F5-008 parada. (e) **Limitação observada, não alterada nesta tarefa:** o p99 de R2 conta todas as esperas prontas, inclusive as das goroutines do runtime e da coleta do trace, enquanto o local vem só das esperas com quadro de usuário (`TopRunnable`). Numa carga que satura GOMAXPROCS, o disparo pode vir da espera de quem não é da carga, e o local aponta para quem ocupa o processador, e não para quem espera. A regra de R2 e o local não mudam nesta tarefa (fora de `Arquivos:`); a questão fica para decisão do owner como possível tarefa futura.
- **2026-12-01 — placar do exemplo em contêiner com CPU limitada (BE-F5-013, separado do placar do host).** Imagem `golang:1.27.4` (Debian, com gcc para `-race`), com o worktree em `/src` somente leitura e o cache de módulos do host em `/go/pkg/mod` somente leitura; `GOFLAGS=-mod=readonly`, `GOTOOLCHAIN=local`, `GOPROXY=off`, `--network none`, `--memory 1g`, GOCACHE em volume temporário, aquecido antes e removido no fim. Cada execução é um contêiner `--rm` próprio, com `go test -race -timeout 30s -count=1` do exemplo (`TestProblemFound` e `TestFixedClean`), e depois um registro do defeito e da correção com `-record`. O GOMAXPROCS é o que o runtime escolheu sem o exemplo forçar (o exemplo fixa 2). Cota CFS com `--cpus`, não `--cpuset-cpus`. Throttling lido em `/sys/fs/cgroup/cpu.stat`, nr_throttled e throttled_usec, depois de o contêiner aquecer e antes do teste, e no fim da execução, que inclui os dois registros. (a) `--cpus=2`, cota igual ao GOMAXPROCS fixado: 10 de 10 contêineres com os dois testes aprovados; defeito em `main.churn`, p99 de 725 ms a 970 ms; correção sem achado; `TestLiveOversub` (cobaia viva, `-tags integration`) 5 de 5 aprovados, p99 do defeito de 1,00 a 1,26 s e da correção de 54 a 73 µs. Throttling depois de cada execução: nr_throttled de 29 a 66, throttled_usec de 0,40 s a 1,08 s. (b) `--cpus=1`, abaixo do GOMAXPROCS 2 fixado: o runtime escolheu GOMAXPROCS 2 com cota de 1 CPU (`cpu.max` 100000/100000); 10 de 10 contêineres com os dois testes aprovados; defeito em `main.churn`, p99 de 580 ms a 1,48 s; correção sem achado. Em uma execução (run 01) o registro não trouxe p99 (o teste passou e logou o achado), e o valor fica sem extrair. Throttling: nr_throttled de 90 a 113, throttled_usec de 5,4 s a 8,6 s, a maior parte na fase de teste. (c) `--cpus=4`, com folga: 10 de 10 contêineres aprovados; defeito em `main.churn`, p99 de 805 ms a 1,00 s; correção sem achado; sem throttling. (d) Leitura: a cota de CPU abaixo do GOMAXPROCS que o exemplo fixa não tira a correção, que continuou limpa em 10 de 10 execuções com 1 CPU de cota; o defeito dispara nos três cenários. Em (b) a espera de 10 ms é o regime de um pod subdimensionado, e a latência medida nesse regime é real. Nenhum código foi mudado por causa deste placar; a correção é a do ramo A (GOMAXPROCS-1 trabalhadores), e o placar do host ficou na entrada de 2026-12-01 acima.
- **2026-12-01 — implementação de BE-F5-013 (Passo 16): regra de local de R2, `TopRunnable`, `Quantile` e a exceção a C7.** Esta entrada fecha a lacuna de §5 R2 (local) e substitui, para `rt.sched_latency`, a entrada de 2026-11-27 sobre o proxy de `TopWaits` (itens (b) e (c) dela deixam de valer; o item (a), local vazio, continua). (a) **Regra de local:** o local é a função de usuário cuja soma de `Total` das esperas prontas em `TopRunnable` é a maior; a linha é a da espera de maior tempo dentro dela; empate pelo nome que ordena primeiro. Atribuição `user`, confiança do catálogo (`medium`), sem nota "approximate location". Sem quadro de usuário em nenhuma espera pronta, local vazio com `attribution=user` (item (a) de 2026-11-27). (b) **Pilha das esperas prontas:** `GoStop` (`Running→Runnable`) e `GoCreate` (`NotExist→Runnable`) trazem a própria pilha; `Waiting→Runnable` não traz, e recebe a pilha do bloqueio que termina ali, lida antes de o bloqueio ser fechado; transição sem pilha conta só no histograma. Esperas só de quadros `runtime.*` e esperas com motivo do runtime saem de `TopRunnable` antes do corte. (c) **`TopRunnable`:** tabela própria, com o mesmo limite de 20 entradas (`topWaitCount`), a mesma ordenação e a mesma poda de `maxEntries` de `TopWaits`; contador de evicção próprio (`evictedRun`), com aviso próprio. `TopWaits` não muda, e `conc.low_parallelism` e `rt.gc_latency` continuam lendo `TopWaits`. (d) **`Histogram.Quantile` nunca passa de `Max`:** o valor é o limite do balde, limitado pelo máximo da amostra. A resolução de uma década continua, e é limitação: com o limiar padrão (10 ms, limite de balde) a decisão não muda; com um limiar fora de limite de balde (por exemplo 50 ms, com amostras de até 30 ms), o p99 limitado por `Max` deixa de disparar onde antes o limite da década (100 ms) disparava. É mais exato, mas é mudança de decisão para limiar configurado fora de limite de balde (revisão do PR #98, B1) (que é `p99 > rt.sched_p99`). No limiar padrão de 10 ms, a decisão não muda, porque `min(bound, Max)` só reduz o p99. Efeito conferido: `TestSchedDispara` passou de 100 ms para 40 ms de p99 (máximo da amostra de teste). (e) **Exceção a C7 (exceção única da F5, decisão do owner de 2026-12-01):** `tracex.Summary.TopRunnable` acrescenta um campo exportado; `api/gopherscope.txt` muda por `make apicheck-update` só nessa linha, e `tracex` está fora da promessa de compatibilidade (`docs/api-stability.md` §2). (f) **Testes:** `TestQuantileNotAboveMax` (vermelho antes, verde depois); `TestTopRunnable` (sintético, cobre pilha da transição, pilha herdada do bloqueio, transição sem pilha, pilha só de runtime e motivo do runtime; discriminado por mutação que zera a pilha herdada); `TestSchedLocation`, `TestSchedLocationSums` e `TestSchedNoUserWait` em `detector/rt`. Mutação em `detector/rt`: 45 mortos, 0 vivos (eficácia 100%). Cobertura do módulo raiz: 98,6%.
