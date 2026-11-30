# PRJ-04 — Domínio: catálogo de problemas

**Projeto GopherScope** · v0.1 (proposta) · 2026-11-22 · Origem: as duas listas enviadas pelo owner na thread do projeto (tipos de perfil e problemas por sintoma)

Este documento é a **fonte dos nomes canônicos**: tipos de perfil, problemas detectáveis, severidade e confiança. O algoritmo de cada detector fica no RFC indicado; o guia de correção fica no runbook indicado.

## 1. Tipos de perfil

| Chave | O que mostra | Como se coleta | Precisa ligar? | Fonte |
|---|---|---|---|---|
| `cpu` | funções que consomem tempo de processador; o runtime amostra a pilha cerca de 100 vezes por segundo | `pprof.StartCPUProfile` por uma janela | não | PRJ-12 §2 V1 |
| `heap` | pontos de alocação, em quatro visões: `inuse_space`, `inuse_objects` (ainda retido), `alloc_space`, `alloc_objects` (total desde o início) | `pprof.Lookup("heap")` | não (amostra 1 a cada 512 KiB alocados, `runtime.MemProfileRate`) | PRJ-12 §2 V2 |
| `allocs` | o mesmo dado do `heap`, com `alloc_space` como visão padrão | `pprof.Lookup("allocs")` | não | PRJ-12 §2 V2 |
| `goroutine` | pilha de todas as goroutines vivas e onde cada uma está parada | `pprof.Lookup("goroutine")` | não | PRJ-12 §2 V3 |
| `goroutineleak` | goroutines que o coletor de lixo provou que nunca mais vão acordar | `pprof.Lookup("goroutineleak")` | não no Go 1.27; experimento no Go 1.26 | PRJ-12 §2 V4 |
| `block` | onde goroutines ficaram bloqueadas em channel, `sync.Mutex`, `sync.RWMutex`, `sync.WaitGroup`, `sync.Cond` | `pprof.Lookup("block")` | sim, `runtime.SetBlockProfileRate` | PRJ-12 §2 V5 |
| `mutex` | quem segurou um lock disputado; a pilha é a do `Unlock` | `pprof.Lookup("mutex")` | sim, `runtime.SetMutexProfileFraction` | PRJ-12 §2 V5 |
| `threadcreate` | pilhas que levaram à criação de threads do sistema operacional | `pprof.Lookup("threadcreate")` | não | PRJ-12 §2 V3 |
| `trace` | linha do tempo de eventos do escalonador, do GC e das goroutines; não é um perfil pprof | `runtime/trace` | não | PRJ-12 §2 V6 |

## 2. Severidade e confiança

Todo problema (`Finding`, DER-02 §3) tem as duas dimensões.

| Severidade | Significado |
|---|---|
| `critical` | o serviço está parado ou vai cair (travamento, vazamento com crescimento rápido) |
| `high` | degradação clara e mensurável |
| `medium` | desperdício relevante, sem risco imediato |
| `low` | oportunidade de melhoria |
| `info` | observação sem ação obrigatória |

| Confiança | Significado |
|---|---|
| `high` | o perfil prova o problema (ex.: `goroutineleak` do runtime) |
| `medium` | o padrão é forte, mas há explicação legítima possível |
| `low` | indício; exige conferir no código (ex.: escape para o heap) |

A regra que calcula severidade a partir da evidência está no RFC de cada detector. Limiares são configuráveis (ADR-0013).

## 3. Catálogo

Colunas: **Código** é o identificador estável que vai em JSON, CSV e log. **Sinal** é o resumo do que o detector procura; o algoritmo completo está no RFC.

### 3.1 CPU

| ID | Código | Problema | Perfil | Sinal | Confiança típica | RFC | Runbook |
|---|---|---|---|---|---|---|---|
| PRJ-04/P-CPU-01 | `cpu.hot_path` | Função quente: uma função ou laço do usuário concentra a CPU, em geral por algoritmo ineficiente | `cpu` | função do usuário com `flat` acima do limiar | `high` | RFC-0004 §5 R1 | `cpu-hot-path` |
| PRJ-04/P-CPU-02 | `cpu.serialization` | Serialização ou parsing caro: `encoding/json`, `reflect` e afins no topo | `cpu` | soma de `cum` dos pacotes de serialização acima do limiar, atribuída ao chamador do usuário | `high` | RFC-0004 §5 R2 | `cpu-serialization` |
| PRJ-04/P-CPU-03 | `cpu.regex_compile` | Regex compilada a cada requisição | `cpu`, `allocs` | `regexp.Compile` ou `regexp.MustCompile` na pilha de um perfil colhido em regime | `high` | RFC-0004 §5 R3 | `cpu-regex-compile` |
| PRJ-04/P-CPU-04 | `cpu.gc_pressure` | Pressão do GC: o runtime gasta CPU alocando e coletando | `cpu` (+ `allocs`) | soma de `runtime.mallocgc`, `runtime.gcBgMarkWorker`, `runtime.gcAssistAlloc` e correlatas acima do limiar; aponta os maiores alocadores | `high` | RFC-0004 §5 R4 | `cpu-gc-pressure` |
| PRJ-04/P-CPU-05 | `cpu.logging` | Log em caminho crítico: formatação e escrita de log consumindo CPU | `cpu` | soma de `cum` de `fmt`, `log`, `log/slog` e bibliotecas de log conhecidas acima do limiar | `medium` | RFC-0004 §5 R5 | `cpu-logging` |
| PRJ-04/P-CPU-06 | `cpu.busy_loop` | Laço sem bloqueio ocupando um núcleo inteiro | `cpu` | uma função do usuário com `flat` próximo de um núcleo inteiro na janela e pilha rasa, sem chamadas de espera | `medium` | RFC-0004 §5 R6 | `cpu-busy-loop` |

### 3.2 Memória

| ID | Código | Problema | Perfil | Sinal | Confiança típica | RFC | Runbook |
|---|---|---|---|---|---|---|---|
| PRJ-04/P-MEM-01 | `mem.leak` | Vazamento: `inuse_space` cresce com o tempo (cache sem limite, map global que só cresce, subslice que segura array grande) | `heap` em dois retratos | ponto de alocação cujo `inuse_space` cresceu entre os retratos acima do limiar | `medium` | RFC-0005 §5 R1 | `mem-leak` |
| PRJ-04/P-MEM-02 | `mem.alloc_churn` | Alocações excessivas: `alloc_space` alto em função pequena, que pressiona o GC. Inclui conversões `string` ↔ `[]byte` e crescimento de slice sem pré-alocação | `allocs` | ponto com `alloc_space` alto e `inuse_space` baixo; subtipo pela função do runtime na pilha (`runtime.growslice`, `runtime.slicebytetostring`, `runtime.stringtoslicebyte`) | `high` | RFC-0005 §5 R2 | `mem-alloc-churn` |
| PRJ-04/P-MEM-03 | `mem.read_all` | Leitura de arquivo ou resposta inteira em memória onde streaming resolveria | `allocs`, `heap` | `io.ReadAll` (ou `os.ReadFile`, `bytes.Buffer.ReadFrom`) na pilha com volume acima do limiar | `medium` | RFC-0005 §5 R3 | `mem-read-all` |
| PRJ-04/P-MEM-04 | `mem.heap_escape` | Escape desnecessário para o heap | `allocs` | muitos objetos pequenos alocados por `runtime.newobject` numa mesma linha; o relatório manda conferir com `go build -gcflags='-m'` | `low` | RFC-0005 §5 R4 | `mem-heap-escape` |
| PRJ-04/P-MEM-05 | `mem.string_concat` | Concatenação de strings em laço | `allocs` | `runtime.concatstrings` na pilha com `alloc_objects` acima do limiar | `high` | RFC-0005 §5 R5 | `mem-string-concat` |

### 3.3 Concorrência

| ID | Código | Problema | Perfil | Sinal | Confiança típica | RFC | Runbook |
|---|---|---|---|---|---|---|---|
| PRJ-04/P-CON-01 | `conc.goroutine_leak` | Goroutine leak: o número de goroutines só cresce; milhares paradas na mesma linha | `goroutineleak`; `goroutine` em dois retratos | perfil `goroutineleak` não vazio (prova); ou grupo de pilha idêntica que cresce entre retratos | `high` com `goroutineleak`, `medium` pela heurística | RFC-0006 §5 R1, R2 | `conc-goroutine-leak` |
| PRJ-04/P-CON-02 | `conc.deadlock` | Deadlock ou travamento parcial: goroutines presas em `Lock` ou em recepção de channel | `goroutine` (dump completo) | grande fração das goroutines no mesmo estado de espera há mais tempo que o limiar | `medium` | RFC-0006 §5 R3 | `conc-deadlock` |
| PRJ-04/P-CON-03 | `conc.mutex_contention` | Contenção de mutex | `mutex` | tempo de espera acumulado num ponto de `Unlock` acima do limiar em relação à janela | `high` | RFC-0006 §5 R4 | `conc-mutex-contention` |
| PRJ-04/P-CON-04 | `conc.channel_block` | Bloqueio em channel: sem buffer, worker pool pequeno, produtor mais rápido que consumidor | `block` | tempo bloqueado em `runtime.chansend`, `runtime.chanrecv` ou `runtime.selectgo` acima do limiar | `medium` | RFC-0006 §5 R5 | `conc-channel-block` |
| PRJ-04/P-CON-05 | `conc.low_parallelism` | Falta de paralelismo: trabalho serializado que poderia rodar em paralelo | `trace` | uso médio dos processadores lógicos baixo enquanto há goroutines prontas para rodar ou bloqueadas num mesmo ponto | `low` | RFC-0008 §5 R3 | `conc-low-parallelism` |
| PRJ-04/P-CON-06 | `conc.thread_creation` | Criação excessiva de threads do sistema (cgo ou chamadas de sistema bloqueantes) | `threadcreate` | número de threads muito acima de `GOMAXPROCS` | `medium` | RFC-0006 §5 R6 | `conc-thread-creation` |

### 3.4 I/O e integração

| ID | Código | Problema | Perfil | Sinal | Confiança típica | RFC | Runbook |
|---|---|---|---|---|---|---|---|
| PRJ-04/P-IO-01 | `io.slow_external_call` | Chamada externa lenta: goroutines paradas em `net/http`, `database/sql` ou driver, por falta de timeout ou dependência lenta | `goroutine` | muitas goroutines em espera de rede (`internal/poll.runtime_pollWait`) com quadro de cliente HTTP ou de banco, há mais tempo que o limiar | `medium` | RFC-0007 §5 R1 | `io-slow-external-call` |
| PRJ-04/P-IO-02 | `io.conn_pool_starvation` | Pool de conexões mal dimensionado | `goroutine`, `block` | goroutines esperando em `database/sql.(*DB).conn` ou na fila de conexões do `net/http.Transport` | `high` | RFC-0007 §5 R2 | `io-conn-pool` |
| PRJ-04/P-IO-03 | `io.n_plus_one` | N+1 de consultas: chamadas repetidas ao banco dentro de laço | `cpu`, `allocs` | um mesmo quadro do usuário responde por fração alta das chamadas a `database/sql` | `low` | RFC-0007 §5 R3 | `io-n-plus-one` |

### 3.5 Runtime (GC e escalonador)

| ID | Código | Problema | Perfil | Sinal | Confiança típica | RFC | Runbook |
|---|---|---|---|---|---|---|---|
| PRJ-04/P-RT-01 | `rt.gc_latency` | Pausas ou latência de GC | `trace` (+ `allocs`) | tempo em GC e em assistência de marcação no trace acima do limiar | `medium` | RFC-0008 §5 R1 | `rt-gc-latency` |
| PRJ-04/P-RT-02 | `rt.sched_latency` | Latência de escalonador: goroutines prontas esperando processador | `trace` | tempo entre "pronta" e "rodando" acima do limiar | `medium` | RFC-0008 §5 R2 | `rt-sched-latency` |

## 4. Do sintoma ao perfil (receitas de coleta)

Cada linha é uma receita que a página oferece (PRJ-03/FR-010).

| Sintoma em produção | Receita | Perfis coletados |
|---|---|---|
| CPU alta | `cpu-high` | `cpu` |
| Memória subindo até OOM | `memory-growth` | `heap` em dois retratos, `allocs` |
| Latência alta com CPU baixa | `latency-low-cpu` | `block`, `mutex`, `goroutine` |
| Pausas ou latência de GC | `gc-latency` | `allocs`, `trace` |
| Número de goroutines crescendo | `goroutine-growth` | `goroutineleak`, `goroutine` em dois retratos |
| Serviço travado | `stuck` | `goroutine` com dump completo (equivalente a `debug=2`) |
| Não sei | `full` | todos, em sequência |

## 5. O que o pprof não mostra bem

O relatório declara estes limites na própria página, para não sugerir uma certeza que não existe.

- **Latência de uma requisição individual.** Use tracing distribuído (OpenTelemetry).
- **Lógica de negócio e rede externa ao processo.** O perfil só vê o processo.
- **Espera por disco ou rede.** O perfil de CPU não registra tempo ocioso; quem mostra espera são `block`, `goroutine` e `trace`. I/O de rede e de arquivo também não entra no perfil `goroutineleak` (PRJ-12 §2 V4).
- **Nomes de função do runtime mudam entre versões do Go.** A lista de símbolos de cada detector é versionada (RFC-0003 §5 R6; PRJ-12 §2 V9).

## 6. Regras de domínio que a ferramenta nunca quebra

1. Nenhum problema sem função e sem evidência numérica. Se não há quadro do usuário na pilha, o problema aponta o quadro mais próximo e diz isso.
2. Vazamento só se afirma por comparação entre retratos ou pelo perfil `goroutineleak`; um retrato único gera no máximo `info`.
3. O perfil `mutex` aponta o `Unlock`, que é o fim da seção crítica. O relatório diz isso ao leitor (PRJ-12 §2 V5).
4. Perfil colhido com a aplicação parada ou em aquecimento é sinalizado: detectores de regime (como `cpu.regex_compile`) rebaixam a confiança.
