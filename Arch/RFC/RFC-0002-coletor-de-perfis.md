# RFC-0002 — Coletor de perfis: receitas, janelas e retratos

- **Status:** rascunho
- **Data:** 2026-11-22
- **Decisões que implementa:** ADR-0006, ADR-0008
- **Origem:** pedido do owner na thread do projeto
- **Referências:** PRJ-03, PRJ-04, PRJ-09, PRJ-12, DER-02

## 1. Problema

Coletar, dentro do processo, os perfis que uma receita pede, com custo limitado à janela e deixando o processo como estava.

## 2. Escopo e fora de escopo

- **Escopo:** receitas, perfis de janela (CPU, block, mutex), retratos (heap, allocs, goroutine, goroutineleak, threadcreate), modo delta, estado da sessão.
- **Fora de escopo:** execution trace (RFC-0008); coleta remota por HTTP (RFC-0013); análise (RFC-0003).

## 3. Modelo

| Conceito | Definição |
|---|---|
| **Receita** (`Recipe`) | lista de passos de coleta e seus parâmetros; as nomeadas estão em PRJ-04 §4 |
| **Perfil de janela** | precisa de tempo decorrido: `cpu`, `block`, `mutex` |
| **Retrato** | leitura instantânea: `heap`, `allocs`, `goroutine`, `goroutineleak`, `threadcreate` |
| **Par de retratos** | dois retratos do mesmo perfil, separados pelo intervalo da receita |
| **Sessão** | uma execução de receita; entidade `Session` em DER-02 §2 |

`heap` e `allocs` são o mesmo dado no runtime (PRJ-12 §2 V2): o coletor lê uma vez e a análise deriva as quatro visões.

## 4. Contratos

### 4.1 Ports (assinaturas Go)

```go
package collector

type Kind string // "cpu", "heap", "allocs", "goroutine", "goroutineleak", "block", "mutex", "threadcreate", "trace"

type Recipe struct {
	Name      string
	Window    time.Duration // janela de cpu, block e mutex
	Kinds     []Kind
	Pair      []Kind        // perfis colhidos em par de retratos
	PairGap   time.Duration // intervalo entre os retratos do par
	ForceGC   bool          // runtime.GC() antes de cada retrato de heap
	BlockRate int           // 0 = padrão do coletor
	MutexFrac int           // 0 = padrão do coletor
}

func Named(name string) (Recipe, bool) // receitas de PRJ-04 §4

type Raw struct {
	Kind     Kind
	TakenAt  time.Time
	Duration time.Duration // 0 em retrato
	Data     []byte        // protobuf do pprof, ou trace bruto
	Text     []byte        // só em goroutine: dump no formato de panic (debug=2)
	Skipped  string        // motivo, quando o perfil não pôde ser coletado
}

type Collector interface {
	Collect(ctx context.Context, r Recipe) ([]Raw, error)
}
```

### 4.2 Rotas HTTP

Não se aplica (RFC-0009).

### 4.3 Eventos

Não se aplica.

## 5. Algoritmos e regras

- **R1 — CPU.** `pprof.StartCPUProfile(buf)`, espera `Window` ou o cancelamento do contexto, `pprof.StopCPUProfile()`. Se o início falhar porque já há perfil ativo, o passo vira `Skipped: "cpu profile already in use"` e a sessão continua (ADR-0006).
- **R2 — Heap.** `pprof.Lookup("heap").WriteTo(buf, 0)`. Com `ForceGC`, chama `runtime.GC()` antes, para o retrato refletir o estado atual (PRJ-12 §2 V2).
- **R3 — Retratos.** `pprof.Lookup(kind).WriteTo(buf, 0)` para `goroutine`, `threadcreate` e `goroutineleak`. Se `Lookup` devolver `nil`, o passo vira `Skipped` com o motivo (ADR-0008). Para `goroutine`, coleta também `WriteTo(buf, 2)` em `Text`, usado pelo detector de travamento (RFC-0006 §5 R3).
- **R4 — Block e mutex.** Antes da janela: `prevMutex := runtime.SetMutexProfileFraction(-1)` para ler; liga a fração da receita só se a atual for `0`. Para `block` não há leitura da taxa atual na API pública (conferido em 2026-11-26, §10.1); o coletor aceita a taxa "anterior" por opção e, por padrão, restaura para `0`. Ao fim, em `defer`, restaura as duas. Como esses perfis são acumulados desde o início do processo, a janela é obtida por **diferença**: retrato antes, retrato depois, subtração (R5).
- **R5 — Delta.** A diferença entre dois retratos `a` e `b` é `b − a` por amostra: nega os valores de `a` e mescla com `profile.Merge`, a mesma técnica do `net/http/pprof` (PRJ-12 §2 V8). A subtração acontece em `analysis` (RFC-0003 §5 R8); o coletor só entrega os dois `Raw`.
- **R6 — Ordem.** Perfis de janela rodam juntos na mesma janela; retratos do par são tirados no início e no fim; os demais retratos, no fim. `goroutineleak` é sempre o último passo, por ser o mais caro (PRJ-09 §2).
- **R7 — Receitas nomeadas.** `Named` devolve as sete de PRJ-04 §4 com os padrões: `Window` 30 s; `PairGap` 60 s; `full` usa janela de 30 s e par de heap e de goroutine.
- **R8 — Cancelamento.** Contexto cancelado encerra a janela, restaura as taxas e devolve o que já foi coletado junto com `ctx.Err()`.

Padrões propostos: `BlockRate` 1 000 000 (um evento por milissegundo bloqueado, em média) e `MutexFrac` 100. A calibrar (ADR-0013).

## 6. Estados e erros

Máquina de estados em `Arch/Diagramas/estados/01-sessao.md`: `pending → collecting → analyzing → done`, com `failed` e `canceled` a partir de `collecting` e de `analyzing`. Um semáforo de processo garante uma sessão por vez; a segunda chamada recebe `ErrBusy` sem esperar.

## 7. Segurança

O coletor não lê linha de comando nem ambiente. Limites de janela e de frequência são aplicados antes de chamá-lo (RFC-0012 §5).

## 8. Observabilidade

Por passo: tipo, duração, bytes e motivo quando pulado. Vai para o `Report` (DER-02 §2) e para o log.

## 9. Plano de teste

- **T1.** Cada tipo de perfil devolve dado que `profile.ParseData` aceita.
- **T2.** Depois de uma sessão com `block` e `mutex`, `runtime.SetMutexProfileFraction(-1)` devolve o valor de antes; idem quando a sessão é cancelada no meio.
- **T3.** Com fração de mutex já ligada pela aplicação, a sessão não a altera.
- **T4.** Duas chamadas simultâneas: uma devolve `ErrBusy`.
- **T5.** Perfil de CPU já ativo: sessão conclui com `Skipped` em `cpu`.
- **T6.** `Lookup("goroutineleak") == nil` simulado: passo pulado com motivo.
- **T7.** Cancelamento do contexto no meio da janela devolve em menos de 1 s.
- **T8.** Integração: `Named("full")` com janela de 1 s num programa-cobaia devolve todos os tipos.

## 10. Abertos

- Como restaurar a taxa de `block` quando a aplicação já a tinha ligado: dono construtor, na tarefa do coletor. **Resolvido em 2026-11-26, ver §10.1.**

### 10.1 Revisões registradas

- **2026-11-23 — onde vive o tipo `Kind`.** O tipo `Kind` e as suas constantes são declarados no pacote `report` (`report.Kind`, arquivo `report/kind.go`), e `collector.Kind` é um alias (`type Kind = report.Kind`). As assinaturas deste RFC que usam `collector.Kind` continuam válidas, e `analysis` e `detector` usam `report.Kind`. Motivo: `Detector.Needs()` e `Bundle.View` precisam do tipo, e `detector/**` não pode importar `collector` (PRJ-05 §3 regra 3; ADR-0017 §9); além disso, `analysis` é criado na F0, antes de `collector`. Achado ao escrever os arquivos de `Tarefas/`.
- **2026-11-26 — conferência de `ParseData` e heap com e sem GC (BE-F1-001).** A regra r4 de PRJ-05 §3 proíbe `github.com/google/pprof/profile` em `collector`, inclusive nos testes. Por isso o T1 ("`ParseData` aceita") é conferido no coletor só pela moldura gzip, e a leitura completa de cada `Raw.Data` por `analysis.Load` fica num teste de integração da BE-F1-015. O retrato de heap é testado com GC forçado e sem GC (pedido do owner). O perfil reflete o último GC concluído (`go doc runtime/pprof.Profile`; `runtime/mprof.go` `mProf_PostSweep`), o que confirma PRJ-12 §2 V2.
- **2026-11-26 — API de `block` e `mutex` e taxa anterior (BE-F1-003).** Conferido com `go doc` no toolchain do `go.mod` (`GOTOOLCHAIN=go1.26.5`) e no de `.tool-versions` (go1.27.4), com a mesma saída. `runtime.SetBlockProfileRate(rate int)` não devolve a taxa anterior. O pacote `runtime` não tem leitura da taxa de `block`: `BlockProfile` e `MutexProfile` devolvem registros de amostra, não a taxa. `runtime.SetMutexProfileFraction(rate int) int` devolve a taxa anterior e só lê quando `rate < 0`. Decisão: `block` não é lido; a taxa restaurada depois da janela é a de `WithPreviousBlockRate` (padrão `0`). A fração de `mutex` é lida com `-1` e só é ligada quando estava em `0`. Limite: a taxa de `block` que a aplicação tenha ligado é sobrescrita durante a janela, e a restauração usa o valor da opção. O aceite "taxa já ligada não é alterada" vale para `mutex`, não para `block`. Resolve o item de §10 e a marcação `[não verificado]` de §5 R4.
- **2026-11-27 — campos de trace em `Recipe` (BE-F3-006).** `Recipe` ganha `TraceWindow time.Duration` (janela do passo de trace; 5 s em `gc-latency` e `full`, constante `traceWindow`) e `RecentTrace bool` (usa o gravador de voo em vez de abrir janela). §4.1 não tinha campo para a janela do trace, cuja padrão (5 s) difere da janela de CPU (30 s). Validação: `trace` sem `TraceWindow` e sem `RecentTrace` é `ErrRecipe`. O passo de trace sai da lista de passos sem coleta (`oneStep`) e ganha passo próprio (`traceStep`), depois da janela de CPU e antes do `goroutineleak`. `Recipe` continua em `collector/collector.go`. Motivo: BE-F3-006, a lacuna de §4.1 registrada na tarefa.
