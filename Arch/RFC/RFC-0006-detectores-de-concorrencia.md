# RFC-0006 — Detectores de concorrência

- **Status:** rascunho
- **Data:** 2026-11-22
- **Decisões que implementa:** ADR-0004, ADR-0005, ADR-0008, ADR-0013
- **Origem:** lista de problemas enviada pelo owner na thread do projeto
- **Referências:** PRJ-04, PRJ-08, PRJ-12, RFC-0002, RFC-0003, CMP-03

## 1. Problema

Dados os perfis `goroutine`, `goroutineleak`, `block`, `mutex` e `threadcreate`, apontar vazamento de goroutine, travamento, contenção e bloqueio, nos problemas de PRJ-04 §3.3 que não dependem de trace.

## 2. Escopo e fora de escopo

- **Escopo:** `conc.goroutine_leak`, `conc.deadlock`, `conc.mutex_contention`, `conc.channel_block`, `conc.thread_creation`.
- **Fora de escopo:** `conc.low_parallelism` (RFC-0008); espera em rede e em banco (RFC-0007).

## 3. Modelo

- **Grupo de goroutines:** goroutines com pilha idêntica. O perfil `goroutine` já vem agrupado: cada amostra é uma pilha e o valor é a contagem (PRJ-12 §2 V15).
- **Estado de espera:** vem do dump em texto (`debug=2`), que traz, por goroutine, o estado (`chan receive`, `select`, `sync.Mutex.Lock`, `IO wait`, `semacquire`, …) e o tempo de espera em **minutos** (PRJ-12 §2 V12). O dump é interpretado por um analisador próprio, tolerante a formato desconhecido: linha que não casa é ignorada e contada.
- **Ponto de bloqueio:** no perfil `block`, o quadro do usuário da amostra, que é onde a goroutine bloqueou. No perfil `mutex`, o quadro do usuário é onde o lock foi **solto** (PRJ-12 §2 V5).

## 4. Contratos

### 4.1 Ports (assinaturas Go)

Detectores no pacote `detector/conc`. O analisador do dump fica em `analysis`:

```go
type GoroutineDump struct {
	Goroutines []GoroutineInfo
	Unparsed   int
}
type GoroutineInfo struct {
	ID          int64
	State       string        // texto entre colchetes, sem o tempo
	WaitMinutes int           // 0 quando ausente
	Stack       []Frame
	CreatedBy   *Frame
}
func ParseGoroutineDump(text []byte) (*GoroutineDump, error)
```

### 4.2 Rotas HTTP

Não se aplica.

### 4.3 Eventos

Não se aplica.

## 5. Algoritmos e regras

- **R1 — `conc.goroutine_leak` pelo runtime.** Se a sessão tem `goroutineleak` com amostras, cada pilha vira um problema com a contagem como evidência, confiança `high` e severidade pela contagem (`leak_high_count`). O local é o quadro do usuário; a evidência inclui a linha que criou a goroutine quando o dump a traz (`created by`).
- **R2 — `conc.goroutine_leak` por crescimento.** Com o par de retratos de `goroutine`: para cada grupo, `d` = contagem no segundo menos no primeiro. Dispara quando `d` passa de `leak_min_growth` e a contagem final passa de `leak_min_count`. Confiança `medium`. Filtro de falso positivo: grupos cuja folha do usuário está em espera com temporizador (`time.Sleep`, `time.(*Ticker)`, `select` com caso de tempo) são rebaixados para `low`, seguindo a experiência relatada pela Uber (CMP-03). Sem par, um grupo isolado com contagem acima de `leak_single_count` gera `low`.
  Fusão: R1 e R2 no mesmo local viram um problema só, com confiança `high` (RFC-0003 §5 R9).
- **R3 — `conc.deadlock`.** A partir do dump: fração `f` das goroutines (excluídas as do runtime e as do GopherScope) em estado de espera de sincronização (`sync.Mutex.Lock`, `sync.RWMutex.*`, `chan send`, `chan receive`, `select`, `sync.WaitGroup.Wait`, `sync.Cond.Wait`) há pelo menos `stuck_min_minutes`. Dispara quando `f` passa de `stuck_fraction`, ou quando um único grupo nessas condições passa de `stuck_group_count`. Severidade `critical` quando `f` passa de 90%. O problema lista os grupos por local e destaca o que espera **há mais tempo**, que tende a ser a causa. Confiança `medium`: servidor ocioso com workers parados em `chan receive` tem a mesma forma, por isso o tempo mínimo e a exclusão de espera em `IO wait`.
- **R4 — `conc.mutex_contention`.** No delta de `mutex` da janela: para cada local, `delay` acumulado. Dispara quando `delay / W` passa de `mutex_wait_ratio` (segundos de espera por segundo de janela). Evidência: `delay`, `contentions`, espera média. O texto do problema diz que a linha é a do `Unlock` e que a seção crítica termina ali. Amostras em `runtime._LostContendedRuntimeLock` viram um `info` separado ("contenção em lock interno do runtime").
- **R5 — `conc.channel_block`.** No delta de `block`: amostras cuja folha é `runtime.chansend*`, `runtime.chanrecv*` ou `runtime.selectgo`. Dispara para o local cujo `delay / W` passa de `chan_wait_ratio`. Subtipo: envio ("consumidor lento ou channel sem buffer") ou recepção ("produtor lento ou pool ocioso"). Recepção num laço de worker é espera esperada: confiança `low`, a menos que o envio correspondente também esteja bloqueado na mesma sessão.
  Amostras de `block` cuja folha é lock (`sync.(*Mutex).Lock`, `internal/sync.(*Mutex).lockSlow`) reforçam o R4: entram como evidência "quem esperou" do problema de mutex do mesmo pacote.
- **R6 — `conc.thread_creation`.** `threadcreate` total acima de `GOMAXPROCS × threads_factor` e acima de `threads_min`. O perfil diz onde as threads foram criadas; na prática a pilha é quase sempre do runtime, então a atribuição costuma ser `nearest` e a confiança `medium`. Sugestão: procurar cgo e chamadas de sistema bloqueantes.

Limiares padrão (ADR-0013), a calibrar:

| Limiar | Padrão |
|---|---|
| `leak_high_count` | 100 |
| `leak_min_growth` | 50 |
| `leak_min_count` | 100 |
| `leak_single_count` | 1 000 |
| `stuck_min_minutes` | 1 |
| `stuck_fraction` | 50% |
| `stuck_group_count` | 100 |
| `mutex_wait_ratio` | 0,5 |
| `chan_wait_ratio` | 1,0 |
| `threads_factor` | 10 |
| `threads_min` | 100 |

## 6. Estados e erros

`block` e `mutex` sem delta (perfil acumulado único) são avaliados com confiança rebaixada, porque incluem o histórico do processo. Dump que não pôde ser interpretado desliga só o R3.

## 7. Segurança

O dump em texto contém argumentos de função em forma bruta. O analisador extrai só estado, tempo e quadros; os argumentos não entram no `Report` (PRJ-07 §3).

## 8. Observabilidade

Linhas do dump não interpretadas (`Unparsed`) vão para o relatório como aviso quando passam de 1%.

## 9. Plano de teste

Três casos por regra com dados sintéticos, mais:

- **T1.** `goleak-chan`: goroutines presas em envio para channel sem leitor. No Go 1.27, R1 dispara com `high`; a linha é a do envio.
- **T2.** `goleak-http`: goroutines presas em chamada HTTP sem timeout contra servidor que não responde. R1 **não** vê (I/O); R2 dispara com `medium`.
- **T3.** `workerpool`: pool ocioso em `chan receive`; nenhum problema acima de `low`.
- **T4.** `deadlock-ab`: dois locks em ordem invertida, com tráfego preso atrás; R3 dispara.
- **T5.** `mutex-hot`: seção crítica longa; R4 aponta a linha do `Unlock`.
- **T6.** `chan-unbuffered`: produtor rápido, consumidor lento; R5 com subtipo de envio.
- **T7.** `ParseGoroutineDump` com dumps gravados do Go 1.26 e do 1.27, e com lixo no meio.
- **T8.** `Lookup("goroutineleak") == nil`: só R2 roda, sem erro.

## 10. Abertos

- Lista exata de estados do dump por versão do Go: dono construtor, na tarefa do analisador (lê `runtime/traceback.go` e grava fixtures).

### 10.1 Revisões registradas

- **2026-11-26 (BE-F1-010): lista de estados do dump, fechada para Go 1.26.5 e 1.27.4.** Conferida em `runtime/traceback.go` (`goroutineheader`, `printcreatedby1`, `gStatusStrings`) e em `runtime/runtime2.go` (`waitReasonStrings`, 47 entradas, das quais uma é vazia). As duas versões têm a mesma tabela. O cabeçalho é `goroutine N [estado(, (leaked))( (scan))( (durable))(, M minutes)(, locked to thread)(, synctest bubble X)]:`. Estados de `gStatusStrings`: `idle`, `runnable`, `running`, `syscall`, `waiting`, `dead`, `copystack`, `leaked`, `preempted`, `waiting for cgo callback`; o estado `waiting` é trocado pelo motivo de espera quando há um. Motivos de espera de `waitReasonStrings`: `IO wait`, `chan receive`, `chan send`, `chan receive (nil chan)`, `chan send (nil chan)`, `select`, `select (no cases)`, `semacquire`, `sleep`, `sync.Cond.Wait`, `sync.Mutex.Lock`, `sync.RWMutex.RLock`, `sync.RWMutex.Lock`, `sync.WaitGroup.Wait`, `chan receive (durable)`, `chan send (durable)`, `select (durable)`, `sync.WaitGroup.Wait (durable)`, `synctest.Run`, `synctest.Wait`, e os de coleta e de runtime (`GC assist wait`, `GC worker (idle)`, `finalizer wait`, `preempted` etc.). Minutos: o runtime só grava `waitsince` quando um ciclo de GC varre a goroutine bloqueada (`runtime/mgcmark.go`, linha 274); sem GC durante a espera, o cabeçalho não mostra minutos. Estado não listado é tratado como texto e nunca como erro (`ParseGoroutineDump`). Dumps gravados: `analysis/testdata/dump-go1.26.txt` e `dump-go1.27.txt`, sem linha não interpretada.
- **2026-11-26 (BE-F1-011, rodada 2): decisões sobre conc.goroutine_leak.**
  1. **Nota de I/O não emitida pelo detector (ADR-0008 §7).** O detector não tem como avisar: `analysis.Bundle` é imutável e, sem achado, não há Evidence onde pôr a nota. A nota "perfil goroutineleak vazio não vê bloqueio em I/O" passa para o pipeline: BE-F1-015 faz `Report.Warnings` avisar quando o perfil goroutineleak existe e está vazio. O teste `TestRuntimeEmptyNote` foi movido para BE-F1-015.
  2. **Limite do filtro de temporizador (R2).** A pilha não distingue `select` com caso de tempo de `select` sem caso, então `runtime.selectgo` não entra no catálogo `conc.leak_timerwait`. Espera por `<-ticker.C` também não aparece na pilha e não é rebaixada para `low`. Só `time.Sleep` e os métodos de `time.Timer` e `time.Ticker` rebaixam.
  3. **Atalho de contaminação entre cobaias.** Goroutines bloqueadas de uma cobaia ficam vivas na mesma binária de teste e entram nos perfis gravados na mesma gravação. As verificações leem só a função (`inFunc`) ou o arquivo (`inFile`) da própria cobaia. Atalho: gravar cada cobaia em processo próprio, quando `tools/record` ganhar isso.
  4. **Cobaia HTTP com cliente de loopback.** `internal/testprog/goleakhttp` usa `srv.Client()` do `httptest`. A verificação r6 de `internal/archtest` casa `http.Get`, `http.Post`, `http.Client` e `http.DefaultClient` em arquivos fora de teste, e não casa esse cliente. O orquestrador aceitou essa forma sem mudar o archtest. A isenção de `internal/testprog` em r6 segue sem decisão.
  5. **Severidade de retrato único.** O caso de um retrato (`conc.goroutine_leak/single`) sai com severidade `info` e confiança `low`, como `mem.leak/retainers` (PRJ-04 §6 regra 2). RFC-0006 R2 fixa só a confiança. Os textos dos subtipos `runtime` e `single` estão em RFC-0015 §10.1.
- **2026-11-26 (BE-F1-011, rodada 3, revisão do PR #24): M1 e B3.**
  1. **M1: prova do runtime substitui a leitura de um retrato no mesmo local.** Quando o perfil goroutineleak aponta o mesmo local de um achado `single` (um retrato acima de `conc.leak_single_count`), o achado `single` sai do relatório e fica só o achado do runtime: subtipo `runtime`, confiança `high`, evidência do runtime como primária e texto de `runtime`. Um achado `single` em outro local continua como está. A fusão de crescimento com o runtime, com par de retratos, não muda. Teste: `TestRuntimeReplacesSingleAtSamePlace` (caso da sonda do revisor: um retrato com 1500 goroutines e o runtime com 30 no mesmo local) e `TestRuntimeKeepsSingleElsewhere`.
  2. **B3: o pool aparece no dump.** O harness guarda o dump `debug=2` do mesmo instante do perfil de `goroutine`, e `tools/record` grava `<perfil>.dump.txt` ao lado de cada retrato. O teste ao vivo e o gravado provam que o primeiro retrato (tirado com o pool ocioso) tem pelo menos `workerpool.Workers` (20) goroutines do pool no dump, e só então afirmam que nenhum achado do arquivo do pool passa de `low`. O segundo retrato é tirado depois de o pool parar, por isso o dump usado é o do primeiro (`dumpOnlyFirst`). Atalho: a contagem depende do nome da função da cobaia (`workerpool.run.func1`).
  3. **B4: palavras de crescimento.** A lista de `TestNoGrowthWordsInSubtypes` ganhou "aument", "sobe", "subiu", "increas", "rising" e "rose". Os textos atuais passam.
- **2026-11-26 (BE-F1-012): decisões sobre conc.deadlock e conc.thread_creation.**
  1. **Espera desconhecida não conta.** Minuto 0 no cabeçalho quer dizer "desconhecido", não "espera curta": o runtime só grava `waitsince` depois de um GC (ver BE-F1-010). Com `conc.stuck_min_minutes` acima de 0, uma goroutine sem minutos não entra na fração. Com 0, o critério de tempo deixa de proteger contra servidor ocioso; só o teste ao vivo usa 0, e prova só a forma do problema.
  2. **Estado com flag do GC.** Depois de um GC, o runtime acrescenta `(leaked)` ou `(scan)` ao estado (`sync.Mutex.Lock (leaked)`). A flag diz da coleta, não da espera: `waitState` a tira antes de `analysis.IsSyncWait`. `(durable)` não é tirado: é outro motivo de espera, que a lista de R3 não cobre.
  3. **Denominador de R3.** Saem da fração as goroutines só com quadros do runtime e as com quadro do módulo `github.com/fsvxavier/gopherscope/`, exceto as da pasta `internal/testprog/` (as cobaias são código de aplicação para esta regra).
  4. **Destaque em empate de minutos.** O problema destaca o grupo que espera há mais tempo; em empate, o de maior contagem (a ordem de `GoroutineDump.Groups`). Com granularidade de 1 minuto, a dupla que trava e as goroutines presas atrás dela empatam; a cobaia `deadlock-ab` por isso destaca as 50 presas, e a dupla fica como evidência. Lacuna: nenhum dado do dump separa quem começou primeiro dentro do mesmo minuto.
  5. **Minutos exigem um GC durante a espera.** Sonda em Go 1.27.4 (fora do repositório): um GC aos 0,1 s e um dump aos 65 s não mostram minutos; com um segundo GC aos 62 s, mostram `1 minutes`. Por isso `tools/record` grava `deadlock-ab` com GC aos 0,2 s e aos 67 s, e dump aos 70 s (RFC-0006 §9 T4). O `Collect` do harness não serve, porque a janela tem teto de 2 s; o gravador roda a cobaia por conta própria, antes do plano, para que as goroutines deixadas bloqueadas não entrem nos dumps das outras cobaias gravadas antes dela.
  6. **Severidade de conc.deadlock.** `high` com fração acima de 0,50 ou grupo acima de `conc.stuck_group_count`; `critical` acima de 0,90 (R3). Confiança `medium`.
  7. **Severidade de conc.thread_creation.** R6 fixa a confiança (`medium`) e não a severidade. Adotado `medium`, sem escalonamento por tamanho (lacuna para a revisão de limiares). A atribuição é `user` quando há quadro do usuário, e `nearest` no quadro folha quando a pilha é só do runtime (ADR-0005).
  8. **Lacuna: sem cobaia de threads.** R6 tem só testes sintéticos (T4 não cobre threads). `conc-thread-creation` foi lido, sem cobaia para conferir. Cobaia de criação de threads fica para depois.
- **2026-11-26 (BE-F1-013): regras R4 e R5 (`conc.mutex_contention` e `conc.channel_block`).**
  1. **Janela W.** A razão é `delay / W`, com `W` = `Bundle.DeltaSpan` (o tempo entre os dois retratos do delta), não a janela da coleta de CPU. A receita de teste grava os retratos 1,5 s à parte, dentro de uma janela de 2 s.
  2. **Evidência primária em nanossegundos.** `Evidence[0]` é o `delay` (unidade `nanoseconds`, com `WindowNS`), porque o catálogo renderiza o primeiro achado com `value` e `windowPct` (RFC-0015 §5 R3 e R5). A razão `wait_ratio` (unidade `ratio`, com o limiar) vem em seguida. A ordem que o Plano sugeria, com a razão primeiro, não é usada.
  3. **Sem delta: decidido na rodada 2 (abaixo).** Ver o item 1 da rodada 2 do mesmo registro.
  4. **Severidade e confiança sem número no RFC.** `mutex`: severidade `medium`, confiança `high`. Envio: `medium` e `medium`. Recepção: `low` e `low`, subindo para `medium` quando há envio acima do limiar na mesma sessão. `select`: `low` e `low`. Espera em lock do runtime (`runtime_lock`): `info` e `high`.
  5. **"Envio correspondente".** Os perfis não identificam o channel, então o envio correspondente é qualquer envio acima do limiar na mesma sessão.
  6. **Catálogos por nome exato.** `detector.SymbolEntry` não casa prefixo de função, então os catálogos listam `runtime.chansend1`, `runtime.chansend`, `runtime.chanrecv1`, `runtime.chanrecv2`, `runtime.chanrecv`, `runtime.selectgo`, `sync.(*Mutex).Unlock` e as demais funções de lock. A folha é o primeiro quadro da pilha (`Stack[:1]`), não qualquer quadro.
  7. **Evidência `waiter` (R5).** Entra no achado de mutex só quando o pacote do bloqueio em lock é o do `Unlock`, para não atribuir espera de outro pacote ao local.
  8. **Lacuna de texto.** Fechada na rodada 2: os subtipos têm entrada própria no catálogo, registrada em RFC-0015 §10.1 (2026-11-26, BE-F1-013).
- **2026-11-26 (BE-F1-013, rodada 2, revisão do PR #25): M1, M3, B1, B2, B3.**
  1. **Sem delta (M3, decisão tomada; RFC §6).** Com um só retrato e `Meta.Uptime > 0`, a janela é o uptime, a confiança é `low`, a severidade no máximo `low`, e a evidência `wait_ratio` leva a Note `accumulated since process start`. Com `Uptime == 0` a regra não é avaliada (`mutex delta not available`, `block delta not available`). Vale para `conc.mutex_contention` e `conc.channel_block`. O denominador é o uptime porque o §6 manda avaliar com confiança rebaixada e o acumulado é desde o início do processo.
  2. **Runtime lock no mesmo local (M1).** Não se emite o achado `info` quando já há achado de mutex do usuário no mesmo `Location`: a espera do runtime entra nesse achado como evidência própria `runtime_lock_delay` (nanossegundos, com Note). `detector.Merge` não muda (ele fundiria o subtipo, como o reviewer mostrou).
  3. **Canal sem delay (B3).** Como o mutex, `conc.channel_block` devolve erro (`NotEvaluable` com motivo `error:`) quando falta a coluna `delay`, em vez de zero achados.
  4. **Espera e função do Unlock (B2).** A evidência `waiter` entra só em um achado por função: o do Unlock de mesma função com maior delay. É atalho (`shortcut:` no código), porque o perfil não identifica o lock.
  5. **Harness no teste ao vivo (B1).** O achado de `channel_block/recv` do próprio harness (`internal/testprog/harness.go:163`) pode passar do limiar em uma rodada. O teste continua filtrando por função, e o motivo está escrito no comentário do teste.
- **2026-11-27 — BE-F1-018 (exemplo `problem-conc-mutex-contention`): a contenção que já estava em fila antes de a janela ligar a fração não é amostrada.** A janela de `mutex` liga a fração no início (`collector/contention.go:84-90`, `110-113`), depois que os contendedores já estão rodando. A sonda `orderexp` (scratchpad, perfil decodificado com `google/pprof/profile`) mediu o delta de contenções entre dois retratos: fração ligada antes dos workers, cerca de 900 contenções nos dois caminhos (`/tmp` e `/mnt/e`); fração ligada depois, com atraso de 0 ms, 795 em `/tmp` e 0 em `/mnt/e`; com atraso de 1 ms ou mais, 0 nos dois. A causa, na fonte do runtime (Go 1.27.4, `/usr/local/go/src/runtime/sema.go`): `semacquire` grava `acquiretime` só quando `mutexprofilerate > 0` no momento do acquire (linhas 173-177), e o release cobra a contenção só quando `acquiretime != 0` (linha 233). Uma espera que começou com a taxa em 0 não tem `acquiretime` e não é contada. Decisão: a biblioteca não muda; o exemplo liga a fração antes dos workers e a devolve a 0 ao fim (ADR-0006 §3, a biblioteca mantém a fração da aplicação). Ver `examples/problem-conc-mutex-contention/README.md`. A ligação para a causa do `/mnt/e` (mesmo atraso zero falha só lá) não está provada; o que está provado é o efeito da ordem, nos dois caminhos.
- **2026-11-27 — BE-F1-018 (rodada 2 da revisão da PR #43, M3): hipótese não medida sobre a fila de semáforo e o mutex.** Hipótese, não provada, para a tarefa de biblioteca. Em `runtime/sema.go`, `dequeue` só atualiza `acquiretime` quando ele é diferente de 0 (linhas 232-250), e o release cobra a contenção só quando `acquiretime != 0` (linha 424, com a gravação nas linhas 173-177). Uma fila de semáforo que nunca esvazia (contenção contínua com 16 trabalhadores em laço) pode manter `acquiretime` em 0 na cabeça por toda a janela; então uma sessão ligada no meio dessa contenção não veria o mutex, e o exemplo `problem-conc-mutex-contention` mascararia o caso real. Não medido. Fica para a tarefa de biblioteca, que deve provar com sonda de fila sempre ocupada antes de mudar o coletor. Nada foi implementado no BE-F1-018.
- **2026-11-27 (fix/process-findings-hint), pista de `conc.thread_creation`: sem fonte confiável nesta sessão, sem pista.** (a) Por que as pilhas do `threadcreate` vêm zeradas (fonte do Go 1.27.4): `runtime/proc.go`, `mcommoninit`, chama `callers(1, mp.createstack[:])` só quando não está no g0 (linha ~1016). `allocm` chama `mcommoninit` em todo caminho, e o handoff de syscall bloqueante roda no g0: `entersyscallblock` faz `systemstack(… handoffp(releasep()))` (linhas ~4865–4869) e `retake`, chamado pelo `sysmon` (iniciado em `systemstack`, linha ~179), chama `handoffp` (linha ~6766); `handoffp` → `startm` → `newm` → `allocm`. As threads criadas por cgo e por syscall bloqueante, a causa que R6 sugere, saem com pilha zero; a pilha zerada é estrutural, não defeito de coleta. (b) Fonte candidata: estado `syscall` do dump `debug=2` (goroutine em syscall segura um M); o parser já a reconhece (`analysis/goroutinedump.go`, `Bundle.Dump()`). Não foi implementada: a receita de `problem-conc-thread-creation` coleta só `threadcreate` (`profiles` do `output/report.json`), então o dump não entra na sessão da cobaia. Pô-lo exige mudar a receita (`collector/recipe.go`), fora do escopo da correção. (c) Ressalva para quando houver a pista: `threadcreate` soma todos os M de `allm` (acumulado), e o dump é um retrato do instante; a pista seria "goroutines em syscall agora", não a causa histórica. (d) Não foi inventada pista: o `conc.thread_creation` segue sem local e com o texto atual. O item 8 da revisão de BE-F1-012 (sem cobaia de threads) continua aberto.
- **2026-11-29 — `conc.stuck_min_minutes = 0` na demonstração (RFC-0017 §5 R9).** O item 1 da revisão de BE-F1-012 diz que só o teste ao vivo usa 0. Desde esta data, o modo `-demo` de `examples/otel` também usa 0, pela configuração pública (ADR-0013), porque a janela da demonstração dura segundos e não minutos. A ressalva é a mesma: com 0, o problema prova só a forma, e o critério de tempo deixa de proteger contra servidor ocioso. O padrão e a regra R3 não mudam. As goroutines da demonstração esperam em `select`, que R3 já conta como sincronização.
