# RFC-0005 — Detectores de memória

- **Status:** rascunho
- **Data:** 2026-11-22
- **Decisões que implementa:** ADR-0004, ADR-0005, ADR-0013
- **Origem:** lista de problemas enviada pelo owner na thread do projeto
- **Referências:** PRJ-04, PRJ-08, PRJ-12, RFC-0002, RFC-0003

## 1. Problema

Dados os perfis `heap` e `allocs`, apontar o que retém memória de forma crescente e o que aloca em excesso, nos cinco problemas de PRJ-04 §3.2.

## 2. Escopo e fora de escopo

- **Escopo:** `mem.leak`, `mem.alloc_churn`, `mem.read_all`, `mem.heap_escape`, `mem.string_concat`.
- **Fora de escopo:** memória fora do heap do Go (cgo, mmap), que o perfil não vê; o relatório declara esse limite.

## 3. Modelo

Entrada: `ProfileView` de `heap` (quatro valores, PRJ-12 §2 V15) e, para vazamento, o `Delta` do par de retratos (RFC-0002 §5 R5).

O perfil de heap é **amostrado** (um registro a cada 512 KiB alocados, em média) e reflete o **último GC concluído** (PRJ-12 §2 V2). Consequências que o relatório explicita:

- valores são estimativas; alocação pequena e rara pode não aparecer;
- `alloc_*` é acumulado desde o início do processo: para saber a taxa na janela, usa-se o delta.

O **ponto de alocação** é o quadro do usuário da amostra (RFC-0003 §5 R3).

## 4. Contratos

### 4.1 Ports (assinaturas Go)

Detectores no pacote `detector/mem`, pela interface de RFC-0003 §4.1.

### 4.2 Rotas HTTP

Não se aplica.

### 4.3 Eventos

Não se aplica.

## 5. Algoritmos e regras

- **R1 — `mem.leak`.** Exige o par de retratos de `heap`. Para cada ponto de alocação, `g` = crescimento de `inuse_space` entre os retratos. Dispara quando `g` passa de `leak_min_growth_bytes` **e** de `leak_min_growth_ratio` sobre o valor do primeiro retrato. A evidência traz os dois valores, o intervalo e a taxa em bytes por minuto. Severidade pela projeção: `critical` se, mantida a taxa, o crescimento em uma hora passa de `leak_critical_bytes_per_hour`. Confiança `medium`: cache que ainda está enchendo tem a mesma forma, e o texto recomenda repetir com intervalo maior. Sem par de retratos, o detector emite no máximo um `info` com os maiores retentores (PRJ-04 §6 regra 2).
  Subtipo sugerido pela folha: `runtime.mapassign*` ("map que só cresce"), `runtime.growslice` ("slice que só cresce").
- **R2 — `mem.alloc_churn`.** Usa o delta de `alloc_space` quando há par, senão o acumulado. Dispara para o ponto cujo `alloc_space` passa de `churn_share` do total **e** cuja razão `inuse_space / alloc_space` fica abaixo de `churn_retained_ratio` (aloca muito e retém pouco). Subtipos pela função do runtime na pilha: `runtime.growslice` → "pré-alocar com `make([]T, 0, n)`"; `runtime.slicebytetostring` ou `runtime.stringtoslicebyte` → "evitar conversão entre `string` e `[]byte`"; nenhum → "reutilizar com `sync.Pool`".
- **R3 — `mem.read_all`.** Seleciona amostras cuja primeira função fora do runtime (e fora dos quadros internos de `bytes`, `bytes.growSlice` e `bytes.(*Buffer).grow`), partindo da folha, é `io.ReadAll`, `os.ReadFile`, `os.readFileContents` ou `bytes.(*Buffer).ReadFrom` (catálogo `readall`; RFC-0005 §10.1, 2026-11-27, BE-F1-017). Uma amostra abaixo de `os.ReadFile`, como a alocação do caminho em `syscall.ByteSliceFromString`, não conta. Dispara quando o `alloc_space` de um local passa de `readall_min_bytes` e o tamanho médio por objeto (`alloc_space / alloc_objects`, só das amostras que contam) passa de `readall_avg_object_bytes`.
- **R4 — `mem.heap_escape`.** Seleciona amostras cuja folha é `runtime.newobject` com tamanho médio pequeno (abaixo de `escape_max_object_bytes`). Dispara para o local com `alloc_objects` acima de `escape_min_objects`. Confiança sempre `low`: o perfil mostra que o objeto foi para o heap, não que poderia não ir. A sugestão traz o comando `go build -gcflags='-m' ./<pacote>` para a pessoa conferir a análise de escape.
- **R5 — `mem.string_concat`.** Seleciona amostras com `runtime.concatstrings`. Dispara quando o `alloc_objects` de um local passa de `concat_min_objects`. Sugestão: `strings.Builder`.
- **R6 — Não contar duas vezes.** Ordem: R5, R3, R4, R2. R1 é independente (outro valor).

Limiares padrão (ADR-0013), a calibrar:

| Limiar | Padrão |
|---|---|
| `leak_min_growth_bytes` | 8 MiB |
| `leak_min_growth_ratio` | 20% |
| `leak_critical_bytes_per_hour` | 1 GiB |
| `churn_share` | 10% |
| `churn_retained_ratio` | 5% |
| `readall_min_bytes` | 32 MiB |
| `readall_avg_object_bytes` | 1 MiB |
| `escape_max_object_bytes` | 128 B |
| `escape_min_objects` | 1 000 000 |
| `concat_min_objects` | 100 000 |
| `kind_min_cpu_samples` | 4 amostras de CPU no local (revisão de 2026-11-26 em §10.1) |
| `churn_min_bytes` | 16 MiB na janela (revisão de 2026-11-26 em §10.1) |

## 6. Estados e erros

Sem `heap` na sessão, "não avaliado". Com um só retrato, R1 degrada para `info`.

## 7. Segurança

Não se aplica além de RFC-0003 §7.

## 8. Observabilidade

Como em RFC-0004 §8.

## 9. Plano de teste

Três casos por regra com perfil sintético, mais os programas-cobaia:

- **T1.** `leakmap`: map global que só cresce; `mem.leak` aponta a linha da inserção. Versão com limite não dispara.
- **T2.** `leakslice`: subslice que retém array grande.
- **T3.** `churn`: `append` sem pré-alocar em laço; subtipo `growslice`.
- **T4.** `bytesconv`: conversões `string(b)` em laço; subtipo de conversão.
- **T5.** `readall`: `io.ReadAll` de corpo grande; versão com `io.Copy` não dispara.
- **T6.** `concat`: `s += x` em laço; versão com `strings.Builder` não dispara.
- **T7.** `escape`: ponteiro para struct pequena devolvido em laço; confiança `low` e comando sugerido presentes.
- **T8.** Um só retrato: `mem.leak` só emite `info`.

## 10. Abertos

- **Subtipo `map_growth` no Go 1.27.4.** A pilha de uma inserção em map, no perfil de heap, traz só o quadro do usuário: `runtime.mapassign` não aparece (o quadro de `runtime.newobject` aparece em outras amostras, mas não nesta). Com isso o subtipo de map não se lê do perfil nessa versão. Decisão pendente do owner: aceitar a ausência do subtipo de map (o detector segue dando o local) ou buscar outro sinal. A regra de leitura por quadro entre a folha e o quadro do usuário fica como está. **Decidido em 2026-11-26 (orquestrador, §10.1):** aceita-se a ausência. O subtipo `map_growth` só sai quando `runtime.mapassign*` aparece na pilha; sem ele, o vazamento sai sem subtipo, com a mesma evidência. Buscar outro sinal fica fora desta linha de base.


### 10.1 Revisões registradas

- **2026-11-27 — mem.read_all: quadros internos de bytes fora do catálogo (BE-F1-017, PR #37, rodada 3, achado M1 do revisor).** Com `bytes.growSlice` e `bytes.(*Buffer).grow` no catálogo, um `bytes.Buffer` com `Write` de 528 MiB emitia `mem.read_all`: esses dois quadros são o primeiro quadro fora do runtime de todo crescimento do buffer, seja qual for o método que o pediu (`Write`, `WriteString`, `Grow` e outros). A regra: os dois saem do catálogo e entram em `bufferInternals`, que `readOwner` pula como pula o runtime. O primeiro quadro depois deles tem de estar no catálogo: `bytes.(*Buffer).ReadFrom` conta; `bytes.(*Buffer).Write` não. Testes: `TestBufferWriteIsNotAReadAll` (pilha mallocgc > growslice > growSlice > grow > Write > usuário, 33 objetos, 528 MiB; antes desta rodada emitia) e `TestBufferReadFromIsAReadAll` (a mesma pilha por ReadFrom, que emite). Sem regressão em `TestRecordedAllocations/go1.26/readall` e `/go1.27/readall`.

- **2026-11-27 — mem.read_all conta só a leitura, não a alocação de baixo (BE-F1-017, PR #37, decisão do owner da rodada 2).** Motivo, com evidência: o exemplo `problem-mem-read-all` falhava em cerca de metade das execuções sob `-race`. Sonda com o detector instrumentado: nas rodadas que não disparavam, o site `main.defect:50` tinha 10 956 objetos e 554 MiB, média de cerca de 50 KiB, abaixo de `mem.readall_avg_object_bytes` (1 MiB). A amostra com cerca de 10 900 objetos tinha como folha `syscall.ByteSliceFromString` (o caminho que `os.ReadFile` converte em C-string a cada chamada); cada objeto pequeno amostrado é escalado pelo perfil por 1/P, com P = 1 - exp(-tamanho/512 KiB), e uma amostra pequena somava milhares de objetos ao site. Nas rodadas que disparavam, os 30 a 38 objetos eram todos de `os.readFileContents`, de 16 MiB. A regra nova: uma amostra conta para `mem.read_all` só quando a primeira função fora do runtime, partindo da folha, é do catálogo `mem.readall` (`readOwner`, `detector/mem/patterns.go`). O catálogo ganhou `os.readFileContents` (o laço de `os.ReadFile`, presente desde o Go 1.26.0: conferido em `os/file.go` do 1.26.0, 1.26.2, 1.26.5, 1.27.0 e 1.27.4). Os quadros internos de `bytes`, `bytes.growSlice` e `bytes.(*Buffer).grow`, que alocam o crescimento de qualquer `bytes.Buffer` por conta do método que o pediu, são pulados (`bufferInternals`), e não entram no catálogo (ver a entrada de 2026-11-27, rodada 3, abaixo). A média bytes/objetos passa a valer só para as amostras que contam. `runtime.*`, `runtime/*` e `internal/runtime/*` são pulados, pelo critério de origem de RFC-0003 §5 R2. Não há número novo: os limiares são os mesmos. Testes: `TestReadAllCountsOnlyTheReadingCall` (sintético, o caso grande e o pequeno sob o mesmo quadro de usuário; antes da regra não emitia), `TestReadAllNotFromSmallAllocationAlone` (só a alocação pequena sob `os.ReadFile`: nenhum achado), `TestRecordedAllocations/go1.26/readall` e `TestRecordedAllocations/go1.27/readall` sem regressão. Medição do exemplo: `problem-mem-read-all` com `go test -count=1`, 5 execuções, `mem.read_all` disparou em 5 de 5; `make examples` (com `-race`) passou em 2 de 2 (revisão da rodada 2).

- **2026-11-27 — supressão de `mem.alloc_churn` sob `mem.read_all` (BE-F1-017, revisão do PR #37, decisão 3).** Quando `mem.read_all` e `mem.alloc_churn` caem no mesmo `Location`, o `mem.alloc_churn` sai: a leitura inteira do arquivo é a causa específica da rotatividade na linha. A regra fica em `fuse` (`fusion.go` do pacote raiz), no lugar onde o pacote já aplica a supressão de `conc.goroutine_leak` sob `io.*` (RFC-0003 §5 R9), porque só o pacote raiz vê os achados de todos os detectores de `mem`. Teste sintético: `TestFuseDropsChurnUnderReadAll` e `TestFuseKeepsChurnWithoutReadAll`. Medido: com a supressão, `mem.read_all` continua saindo em 4 a 5 de 6 execuções do exemplo `problem-mem-read-all`; nas demais sai só `mem.alloc_churn`, porque `mem.read_all` não dispara nessas rodadas. A causa dessas rodadas foi isolada na entrada de 2026-11-27 acima.

- **2026-11-26 — furo dos quadros do runtime, cruzamento com o perfil de CPU, e limiares novos (BE-F1-009, rodada 2).** (1) Furo, conferido no Go 1.26.5 e no Go 1.27.4 com `go tool pprof -traces` no perfil gravado: a pilha de uma amostra de `heap` e de `allocs` começa no primeiro quadro que não é do runtime (`runtime/pprof/protomem.go`, que esconde os quadros `runtime.*` do topo). Sem `runtime.concatstrings`, `runtime.newobject` e `runtime.growslice` na pilha, R5, a folha de R4 e o subtipo de R2 não se leem do heap. (2) Desenho: o heap dá o volume e o local (função e linha do quadro do usuário); o perfil de CPU do mesmo bundle dá o tipo. Para cada local, as amostras de CPU cujo quadro do usuário é o local (`Site`) são contadas pelo quadro logo abaixo dele (o chamado direto), pulando os quadros `runtime.race*` que a instrumentação de `-race` põe entre eles. Classes: concatenação (`runtime.concatstring2` a `concatstring5`, `runtime.concatstrings`) para R5; auxiliar de objeto (`runtime.newobject`, e a família `runtime.mallocgc*`, que no Go 1.27 aparece com o tamanho da classe, como `mallocgcSmallNoScanSC2`) para R4; `runtime.growslice` e `runtime.slicebytetostring`/`runtime.stringtoslicebyte` para os subtipos de R2. A folha de R4 deixa de ser lida: a amostra de qualquer folha conta, e o tipo vem da CPU. (3) Limiar `mem.kind_min_cpu_samples` = 4 amostras (0,04 s de CPU no local, com janela de 1,5 s). Medido: sob `-race`, o local de `growslice` teve 5 a 11 amostras, e sem `-race` 78 a 90; a versão corrigida, sem alocação, teve 0. O padrão é o menor valor com folga sobre o mínimo medido sob `-race`. Abaixo do limiar, R5 e R4 não disparam para o local, e R2 sai como `pool`. (4) Sem perfil de CPU no bundle: `mem.string_concat` e `mem.heap_escape` devolvem `NotEvaluable("cpu profile required to tell allocation kind")`; `mem.alloc_churn` sai com subtipo `pool` e confiança rebaixada de alta para média. Os três rodam a cadeia R6 sem as regras de CPU, de modo que nenhuma amostra fica cobrada por R5 ou R4 sem o tipo. (5) Volume: `mem.churn_min_bytes` = 16 MiB na janela. Medido: o coletor do perfil alocou cerca de 1,1 MB numa janela de 1 s, em que o cobaia corrigido não aloca; 16 MiB dá folga de 14 vezes. Abaixo dele, `mem.alloc_churn` devolve `NotEvaluable`. (6) `mem.read_all`: o limiar não muda. O cobaia `readall` passa a ler um arquivo de 16 MiB com `os.ReadFile` (uma alocação do tamanho do arquivo, média de 16 MiB), e não mais `io.ReadAll` de 8 MiB: sob `-race`, o `io.ReadAll` cresce em passos e a média oscilou de 0,48 a 1,23 MiB com 8 MiB, de 0,03 a 4,6 MiB com 32 MiB e de 0,3 a 53 MiB com 64 MiB, porque em 1,5 s cabem poucas rodadas. (7) Harness: `Pair` passa a valer com o perfil de CPU (a CPU cobre a janela, e o par cobre o intervalo dos retratos), e `LoadRecorded` indexa os arquivos gravados uma vez por binário, porque caminhar o módulo a cada chamada tomava segundos.
- **2026-11-26 — R2 a R6 na BE-F1-009.** (1) R2 a R5 leem a mesma janela: o delta do par quando há dois retratos de heap, senão o retrato único (que conta desde o início do processo, `WindowNS` zero). R6 exige isso: a amostra cobrada por uma regra tem de ser a que a seguinte vê. (2) R6 é calculada a cada `Detect`, sem estado entre execuções: cada regra roda a cadeia R5, R3, R4 sobre a janela e cobra as amostras que as anteriores cobram (`runChain`, `chargedBy`). Assim um bundle dá o mesmo resultado em rodadas repetidas e com qualquer subconjunto de regras; o mapa global de `detector/cpu` não entra (`TestNoDoubleCount`, `TestRulesRepeatable`). (3) Primeira evidência: `alloc_space` em bytes, com o limite `churn_share` vezes o total; `alloc_share` e `retained_ratio` depois. A evidência de R4 traz a nota `go build -gcflags='-m' ./<diretório do arquivo>`. (4) Confiança segue PRJ-04 §3.2: `high` para churn e concat, `medium` para read_all, `low` para heap_escape. O perfil é `heap` (RFC-0005 §3), e não `allocs` como diz PRJ-04 §3.2. (5) Severidade: `medium` para churn, concat e read_all, e `low` para heap_escape; o RFC não fixa severidade para R2 a R5.
- **2026-11-26 — mem.leak (BE-F1-008).** (1) O delta de dois retratos traz o intervalo por `Bundle.DeltaSpan` (RFC-0003 §10.1, mesma data). (2) Os subtipos saem de dois catálogos, `mem.leak_map` (`runtime.mapassign`, `runtime.mapassign_faststr`, `_fast64`, `_fast64ptr`, `_fast32`, `_fast32ptr`) e `mem.leak_slice` (`runtime.growslice`), com nomes exatos: `SymbolEntry` casa prefixo só por pacote, e `runtime.mapassign*` não é um pacote. Uma amostra é lida pelos quadros acima do quadro do usuário (entre a folha e ele), e não só pela folha, porque no Go 1.27.4 observado a folha pode ser o próprio quadro do usuário. (3) A evidência de `mem.leak` põe `inuse_growth` primeiro: o texto do catálogo (RFC-0015) lê o primeiro item como valor principal. (4) Com um só retrato, a confiança é `low` (não há crescimento a afirmar), e a evidência traz os cinco maiores retentores com a métrica `inuse_retained`. (5) Na coleta (`make record`), um cobaia com `Pair` grava dois arquivos por versão: `<prog>.heap.first.<go>.pprof` (primeiro retrato) e `<prog>.heap.<go>.pprof` (último); `tools/record` foi estendido para isso, e os perfis de `go1.26` saem com `GOTOOLCHAIN=go1.26.5 make record`. (6) Achado de teste, não da regra: o subtipo `map_growth` não aparece no perfil de heap do Go 1.27.4 (ver §10 Abertos); o teste ao vivo de `leakmap` não confere o subtipo por isso. Motivo: achados da implementação da BE-F1-008.
- **2026-11-26 — achados da revisão do PR #14 (BE-F1-008, M1 e B2).** (M1) Com aquecimento (`Bundle.Warmup()`, RFC-0003 R11), a confiança dos achados de crescimento de `mem.leak` cai para `low`; fora do aquecimento continua `medium`. Motivo: o heap de um processo recém-iniciado cresce sozinho (caches, pools), e a regra de regime de PRJ-04 §6 regra 4 pede o rebaixamento; a regra não estava implementada. (B2) Dois retratos com o mesmo instante (intervalo `<= 0`) não têm taxa: o detector devolve `detector.NotEvaluable("zero interval between snapshots")` e não emite a evidência `bytes_per_minute` com zero, que o texto leria como taxa nula. Motivo: evidência enganosa num caso de borda.
- **2026-11-29 — calibração dos limiares padrão (BE-F4-006, ADR-0013).** Medida com a cobaia `churn` (par de heap e CPU gravados) e com o serviço de referência (`internal/testprog/reference`, retrato de heap do `make record`). Antes e depois iguais em todas as linhas; nenhum padrão mudou.
  - `mem.churn_share`: antes 0,10; depois mantido 0,10; margem do defeito 10,0 nas duas versões; margem da referência 0,21 (go1.27) e 0,18 (go1.26), abaixo de 1,5. A referência tem um sítio de alocação com fração perto da do defeito e retenção zero, e nenhum padrão separa os dois grupos com 1,5 dos dois lados. **Lacuna PRJ-11** (`PRJ-11/R-DET-05`).
  - `mem.churn_retained_ratio`, `mem.churn_min_bytes` e os demais limiares de `mem.*` não foram medidos nesta revisão; ver `TestMargins` (listados como não calibrados, com o motivo).
  - Verificação: `go test -tags=integration -race -timeout 30s -run 'TestMargins|TestFixedStaysQuiet' ./detector/`.
