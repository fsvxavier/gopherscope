# Custo de coleta e de análise medido

[English](overhead.md) · [Português (Brasil)](overhead.pt-BR.md) · [Español](overhead.es-ES.md)

Este documento traz o método e os números que PRJ-09 §2 e §5 citam (BE-F4-005). Os números são de uma máquina de desenvolvimento, uma VM Linux sobre WSL2. Servem para comparar perfis e receitas entre si e para dizer a ordem de grandeza. Não são garantia de produção: a carga de produção, o hardware e a concorrência do processo mudam o custo. Cada número abaixo vem de `make bench` ou de `tools/overhead`, com o comando e a máquina descritos nas seções seguintes.

Data das medições: 2026-11-29.

## 1. Máquina e versão

| Item | Valor |
|---|---|
| CPU | Intel(R) Core(TM) i7-10750H CPU @ 2.60GHz |
| Núcleos | 8 vCPUs visíveis à VM (não são núcleos físicos); `GOMAXPROCS` = 8 |
| Memória | 15.5 GiB |
| Sistema | linux/amd64, Linux sobre WSL2 (kernel 6.18), VM compartilhada com o host |
| Go | go1.27.4 (`.tool-versions`); `go.mod` declara `go 1.26.0` |
| benchstat | `golang.org/x/perf/cmd/benchstat@v0.0.0-20260929162123-406019bb8b68`, fixado no `Makefile` |

Não houve carga intencional além da própria medição, mas a VM divide o hardware com o host, e a diferença entre o início e o fim de cada lote mostra o ruído (seção 5).

## 2. Como se mede

### 2.1 Benchmarks de análise e de detecção

`make bench` roda cada pacote com `go test -run '^$' -bench . -benchmem -timeout 20m -count 10` e grava a saída bruta; depois roda o benchstat. O benchmark é a única exceção ao `-race` (AGENTS.md §2): a instrumentação distorce o tempo. O `-race` continua rodando com `go test -race -timeout 30s -run '^$' -bench . -benchtime 1x ./...`, que confere que cada benchmark roda sem corrida.

Cada benchmark carrega os dados antes do laço, `for b.Loop()`, e o laço mede só a operação. Antes do laço, cada benchmark de detector roda uma vez e reporta quantos achados o cobaia dá (`findings`), para provar que a regra dispara. Quando o benchmark usa perfil ou relatório de fixture, o tamanho aparece no próprio código ou na seção 4.

Os números abaixo são a **mediana** das 10 execuções de cada benchmark, e a faixa é o mínimo e o máximo das 10 (calculados sobre `docs/overhead/bench.txt`). O benchstat mostra média e intervalo de confiança; o `make bench` o imprime ao final, e a saída não é gravada no arquivo `bench.txt`.

### 2.2 Custo de coleta por perfil e por receita: `tools/overhead`

`go run ./tools/overhead` sobe um serviço de referência no próprio processo (`net/http`, loopback) e manda carga em taxa fixa, 300 requisições por segundo com 16 goroutines. O serviço faz decodificação de JSON, aloca um mapa e uma lista, e pega um mesmo `sync.Mutex` três vezes por requisição, então há serialização, alocação e disputa de lock. A latência de cada requisição é contada a partir do instante agendado, e não do envio, para que uma requisição lenta não reduza a taxa (sem omissão coordenada).

A medição tem estas fases:

- **Aquecimento:** 5 s de carga, sem medir, para abrir as conexões e preencher os caches.
- **Linha de base:** a mesma carga sem sessão, duração de 60 s, medida uma vez por lote, antes da primeira fase. Um segundo bloco de 60 s no fim do lote mede o desvio (`baseline_end`).
- **Com sessão, por receita:** cada uma das sete receitas de PRJ-04 §4, em sessões seguidas durante 60 s.
- **Com sessão, por perfil:** cada um dos nove perfis isolado (`cpu`, `heap`, `allocs`, `block`, `mutex`, `goroutine`, `goroutineleak`, `threadcreate`, `trace`), em sessões seguidas durante 60 s.

Três pontos de método valem para todas as linhas:

1. **Sessão ativa o tempo todo é o pior caso.** Cada fase roda sessões uma após a outra até o fim da janela. Isso dá uma ocupação de quase 100% e não o custo de uma sessão isolada. Para os perfis instantâneos (`heap`, `allocs`, `goroutine`, `goroutineleak`, `threadcreate` e as receitas `stuck`), uma sessão dura milissegundos, então a fase roda milhares de sessões. O custo por sessão, na coluna "CPU por sessão", é a conta sobre essas sessões, e é a grandeza que serve para estimar o uso real.
2. **Janela de sessão de 5 s.** Cada sessão usa janela de 5 s (ou a duração da fase, se menor). Isso é diferente do padrão das receitas (30 s, com intervalo de 60 s no pareamento de `memory-growth`, `goroutine-growth` e `full`). A troca mantém a fase dentro de 60 s, e o intervalo de pareamento fica em metade da janela.
3. **Limites de PRJ-09 §3 levantados até a duração da fase.** `Scope.Run` direto não sofre o `MinInterval` (a sessão não é limitada, RFC-0012 §5 R2). As janelas máximas de CPU e de trace são elevadas para `max(padrão, duração)`, porque uma fase de 60 s não caberia no padrão de 30 s do trace.

As colunas, medidas no processo inteiro (carga e serviço juntos):

- **CPU (%)**: tempo de CPU do processo (usuário e sistema, todas as threads, `syscall.Getrusage`) sobre o tempo de parede, em porcentagem de um núcleo.
- **Δ CPU (pontos)**: CPU com sessão menos CPU sem sessão, em pontos percentuais de um núcleo.
- **p99 e Δ p99 (%)**: latência de cauda da carga, com e sem sessão.
- **CPU por sessão (ms)**: (CPU com sessão − CPU sem sessão × tempo de parede com sessão / tempo de parede sem sessão) ÷ número de sessões.
- **Heap pico (MB)**: `HeapInuse` do processo, com a maior amostra a cada 1 s.
- **Sessões**: sessões completas durante a fase.

### 2.3 Repetições

`tools/overhead` roda um lote por vez, porque cada lote leva mais que o limite de 600 s de uma chamada de terminal. Cada rodada completa tem 4 lotes: `r1-A` a `r1-D`, `r2-A` a `r2-D` e `r3-A` a `r3-D`, com 3 a 5 fases cada. A rodada inteira leva cerca de 20 min. Feitas as 3 rodadas, `go run ./tools/overhead -merge <lotes> -out overhead.json` calcula a mediana de cada fase entre as rodadas e a faixa (mínimo e máximo) da CPU e do p99.

Comandos das 3 rodadas, cada um com `-duration 60s` (exemplo de `r1`):

```bash
go run ./tools/overhead -duration 60s -run r1 -phases cpu-high,memory-growth,latency-low-cpu,gc-latency -out r1-A.json
go run ./tools/overhead -duration 60s -run r1 -phases goroutine-growth,stuck,full -out r1-B.json
go run ./tools/overhead -duration 60s -run r1 -phases cpu,heap,allocs,block,mutex -out r1-C.json
go run ./tools/overhead -duration 60s -run r1 -phases goroutine,goroutineleak,threadcreate,trace -out r1-D.json
```

A primeira rodada de lote (`r1-A`) foi refeita: a medição original não tinha aquecimento, e a linha de base, tomada logo no começo, saiu mais alta que as fases que vieram depois. O arquivo antigo foi descartado, e as três rodadas usam o mesmo método.

## 3. Resultados de `tools/overhead`

> **Aviso: as linhas com milhares de sessões não são custo de uso.** `heap`, `allocs`, `goroutine`, `goroutineleak`, `threadcreate` e `stuck` aparecem com +190 a +270 pontos de CPU porque a ferramenta repete a sessão sem parar (de 1 185 a 29 196 sessões em 60 s). É um pior caso artificial. O custo de uso real é **CPU por sessão × sessões reais**: com uma sessão por minuto, `heap` custa 69 ms ÷ 60 000 ms ≈ 0,12 ponto de um núcleo, `allocs` 0,16, `goroutine` 0,01 (calculado, não medido). O Δ p99 dessas linhas também é do pior caso; o p99 do uso real não foi medido.

Mediana de 3 rodadas por fase, com a faixa entre as rodadas. Os números brutos estão em `docs/overhead/`: `overhead.json` (a mediana, com as faixas), os doze lotes `r1-A.json` a `r3-D.json` (cada um com a sua linha de base) e `bench.txt` (saída do `make bench`).

Linha de base do lote: CPU 13.8% e p99 1.56 ms no início; CPU 14.6% e p99 1.59 ms no fim.

| Fase | Tipo | CPU sem sessão (%) | CPU com sessão (%) | Δ CPU (pontos) | p99 sem (ms) | p99 com (ms) | Δ p99 (%) | CPU por sessão (ms) | Heap pico com sessão (MB) | Sessões | Faixa CPU com sessão (%) | Faixa p99 com sessão (ms) |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| cpu-high | recipe | 13.8 | 14.3 | +0.5 | 1.56 | 1.56 | -0.2 | 23.19 | 8.3 | 12 | 13.9–14.9 | 1.55–1.65 |
| memory-growth | recipe | 13.8 | 18.0 | +4.2 | 1.56 | 1.69 | +8.3 | 105.72 | 9.1 | 24 | 18.0–19.8 | 1.67–2.07 |
| latency-low-cpu | recipe | 13.8 | 16.0 | +2.1 | 1.56 | 1.64 | +4.9 | 107.33 | 6.5 | 12 | 15.7–16.1 | 1.60–1.66 |
| gc-latency | recipe | 13.8 | 17.0 | +3.2 | 1.56 | 1.60 | +2.6 | 163.58 | 11.4 | 12 | 16.8–17.3 | 1.56–1.67 |
| goroutine-growth | recipe | 13.5 | 15.4 | +2.0 | 1.56 | 1.57 | +0.9 | 49.43 | 7.1 | 24 | 15.3–15.8 | 1.56–1.65 |
| stuck | recipe | 13.5 | 236.7 | +223.2 | 1.56 | 2.00 | +28.5 | 7.86 | 10.3 | 17047 | 233.0–237.5 | 1.90–2.03 |
| full | recipe | 13.5 | 18.2 | +4.7 | 1.56 | 1.63 | +4.9 | 484.44 | 14.2 | 6 | 17.9–18.4 | 1.55–1.67 |
| cpu | profile | 13.7 | 14.1 | +0.4 | 1.56 | 1.57 | +0.4 | 20.81 | 8.4 | 12 | 14.1–14.4 | 1.53–1.66 |
| heap | profile | 13.7 | 209.3 | +195.6 | 1.56 | 2.65 | +69.4 | 69.16 | 14.3 | 1697 | 202.5–210.8 | 1.80–2.80 |
| allocs | profile | 13.7 | 203.4 | +189.7 | 1.56 | 1.87 | +19.8 | 96.08 | 17.1 | 1185 | 199.9–204.5 | 1.83–1.97 |
| block | profile | 13.7 | 15.1 | +1.4 | 1.56 | 1.58 | +1.0 | 69.71 | 6.4 | 12 | 15.1–15.4 | 1.55–1.67 |
| mutex | profile | 13.7 | 14.8 | +1.1 | 1.56 | 1.57 | +0.4 | 54.80 | 6.3 | 12 | 14.7–15.1 | 1.51–1.61 |
| goroutine | profile | 13.5 | 236.0 | +222.5 | 1.55 | 1.88 | +21.7 | 7.89 | 10.3 | 16912 | 233.7–242.1 | 1.85–2.58 |
| goroutineleak | profile | 13.5 | 281.5 | +268.0 | 1.55 | 1.80 | +16.3 | 9.48 | 6.4 | 16971 | 276.9–290.9 | 1.77–1.90 |
| threadcreate | profile | 13.5 | 282.0 | +268.6 | 1.55 | 2.10 | +35.6 | 5.52 | 9.6 | 29196 | 278.4–289.4 | 1.88–2.89 |
| trace | profile | 13.5 | 16.8 | +3.3 | 1.55 | 1.70 | +9.7 | 166.61 | 11.6 | 12 | 16.5–23.4 | 1.55–2.56 |

## 4. Resultados de `make bench`

Mediana de 10 execuções. Entre colchetes, mínimo e máximo das 10.

| Benchmark | Pacote | Tempo (ns/op) | Vazão | B/op | allocs/op | Achados |
|---|---|---|---|---|---|---|
| `BenchmarkLoadCPU` | analysis | 85.1 µs [80.7–90.0] | 10.5 MB/s | 94.3 KiB | 571 | – |
| `BenchmarkLoadHeap` | analysis | 69.9 µs [67.2–77.0] | 17.9 MB/s | 77.4 KiB | 376 | – |
| `BenchmarkLoadGoroutine` | analysis | 118.0 µs [110.0–125.6] | 21.0 MB/s | 101.5 KiB | 553 | – |
| `BenchmarkAnalyzeFull` | raiz | 13.42 ms [12.5–14.6] | 1.74 MB/s | 6.57 MiB | 30 341 | – |
| `BenchmarkDetectCPU` | detector/cpu | 5.79 ms [5.52–6.29] | – | 1.00 MiB | 513 | 1 |
| `BenchmarkDetectMem` | detector/mem | 202 µs [194–220] | – | 136 KiB | 682 | 1 |
| `BenchmarkDetectConc` | detector/conc | 560 µs [549–596] | – | 141 KiB | 4 287 | 1 |
| `BenchmarkDetectIO/goroutine` | detector/ioint | 51.6 µs [49.1–57.0] | – | 82.2 KiB | 537 | 1 |
| `BenchmarkDetectIO/cpu` | detector/ioint | 23.4 µs [22.2–26.5] | – | 13.5 KiB | 96 | 1 |
| `BenchmarkDetectRT` | detector/rt | 5.69 µs [5.55–6.03] | – | 2.1 KiB | 21 | 1 |
| `BenchmarkRenderHTML/problemas=7` | render/html | 970 µs [941–1 047] | – | 285 KiB | 5 674 | – |
| `BenchmarkRenderHTML/problemas=500` | render/html | 43.5 ms [42.3–47.6] | – | 13.6 MiB | 278 176 | – |
| `BenchmarkExportCSV/problemas=7` | render/csv | 165 µs [158–168] | – | 78.6 KiB | 831 | – |
| `BenchmarkExportCSV/problemas=500` | render/csv | 10.7 ms [10.5–11.9] | – | 5.17 MiB | 59 097 | – |
| `BenchmarkExportDOCX/problemas=7` | render/docx | 641 µs [555–751] | – | 301 KiB | 1 624 | – |
| `BenchmarkExportDOCX/problemas=500` | render/docx | 22.4 ms [20.3–25.9] | – | 13.4 MiB | 99 455 | – |
| `BenchmarkSummarize` | tracex | 4.81 ms [4.51–5.03] | 14.2 MB/s | 1.35 MiB | 18 100 | – |
| `BenchmarkSpanPlain` | integrations/otel | 463 ns [456–472] | – | 528 B | 2 | – |
| `BenchmarkSpanLabeled` | integrations/otel | 15.7 µs [15.0–16.6] | – | 1 208 B | 14 | – |

"Achados" é a contagem de achados que a regra dá no cobaia; 1 em cada detector mostra que o benchmark exercita a regra que dispara, e não um caminho vazio.

Notas:

- **Análise por megabyte:** os perfis de `testdata` têm entre 0,9 KB e 12,7 KB (`cpu` 891 B, `heap` 1,25 KB, `goroutine` 2,5 KB, `gcpressure` 12,7 KB). Com perfis desse tamanho, o custo é dominado pelo custo fixo de cada carga, e uma taxa por megabyte tiraria a conta de um número que não é linear. A única fixture de tamanho razoável é `mutex-hot.trace` (68 KB), que dá 14,2 MB/s em `Summarize`. Um número de análise por megabyte para perfis de 1 MB ou mais **não foi medido** nesta tarefa (seção 6).
- **Rótulos de pprof do OTel (R8):** cada span raiz amostrado custa, na conta do microbenchmark, cerca de 15,2 µs a mais que o span sem rótulos (15,7 µs contra 0,46 µs), e 12 alocações e 680 B a mais. Por cálculo direto: 1 000 spans raiz amostrados por segundo custam cerca de 15 ms de CPU por segundo, ou 1,5% de um núcleo. Isso vale para esse microbenchmark (span curto, sem exportador, sem processador de span); um span real com atributos, exportação e contenção custa mais.
- **Relatório:** renderizar 500 problemas em HTML leva cerca de 45 vezes o tempo de 7 (43,5 ms contra 0,97 ms), e a exportação de DOCX com 500 problemas leva 22 ms.

## 5. Ruído e limites do método

- **Ruído entre lotes.** A linha de base do início e a do fim de um mesmo lote diferem em até 1,7 ponto de CPU e 0,1 ms de p99 nas rodadas normais. Em `r3-D`, a linha de base do fim saiu em 23,8% de CPU contra 13,4% do início, e a fase `trace` daquele lote tem Δ p99 alto por isso. A mediana de três rodadas e a faixa mostram a variação, e a faixa de `trace` é a mais larga: 16,5% a 23,4% de CPU com sessão.
- **Baixo sinal em latência.** O p99 da linha de base fica em 1,5 a 1,7 ms. Nas fases com sessão ele vai a até 2,7 ms na mediana e a 2,9 ms no pior caso de uma rodada. Uma diferença de até uns 10% no p99 cabe no ruído do método; acima disso, só conta se a faixa entre rodadas não a cobrir.
- **Carga e serviço no mesmo processo.** O CPU medido inclui a carga e o serviço, não só o custo da sessão. O custo do serviço é o mesmo com e sem sessão; a diferença é o que a sessão adiciona.
- **Troca do cliente de requisição depois das medições.** As três rodadas usaram `http.Client.Post` para a carga. Depois, para cumprir a regra r6 do `archtest` (que proíbe `http.Client` fora de `cmd/gopherscope/pkg/httpclient`), a carga passou a usar `http.Transport.RoundTrip` sobre o mesmo transporte, com o mesmo keep-alive. A diferença é o que o `http.Client` acrescenta (tempo limite e redirecionamento, que não ocorrem em respostas 200 a POST). As rodadas não foram refeitas com o código novo; uma verificação de 6 s com o código novo deu 1 800 requisições e nenhum erro. Se o owner quiser o número exato do código atual, a rodada inteira precisa de nova medição.
- **Só Linux e macOS.** `syscall.Getrusage` não existe no Windows, então `tools/overhead` não compila lá. A CI roda só em `ubuntu-latest`.
- **Loopback.** A carga não passa pela rede, então o custo de E/S real não aparece.
- **Fases instantâneas com sessão contínua.** Ver seção 2.2, ponto 1. As linhas com milhares de sessões não são o custo de uma sessão.
- **Sem meta de custo no acervo.** O PRJ-09 não fixa limite. Em 2026-11-29 o owner decidiu a leitura A (pontos de um núcleo) para o limite de 5%, e que o p99 de 10% não cumprido no trace vai para uma tarefa da F5, antes da v1. As medições e o veredito por fase estão na seção 7.1.

## 6. Pendências para o owner e lacunas

- **Limiar de destaque.** A entrega pediu destacar linha acima de 5% de CPU ou 10% de latência no p99. A palavra "CPU" tem duas leituras. **Decidido pelo owner em 2026-11-29: leitura A.** A leitura relativa B não está decidida. **Leitura A, pontos de um núcleo** (o "%CPU" de `top`; `CPU com sessão` menos `CPU sem sessão`): não depende da carga de referência e se compara com o custo por sessão × frequência. **Leitura B, aumento relativo** (Δ ÷ CPU sem sessão): depende da carga de referência (a linha de base de 13,5% é fruto de 300 req/s deste serviço), então o mesmo custo absoluto passaria ou não de 5% conforme a carga. Pela leitura A, decidida, aplicada ao uso real estimado (custo por sessão × sessões por minuto), e não sobre a sessão contínua; nesse critério nenhuma linha passa de 1 ponto com uma sessão por minuto, e `full` (484 ms) chega a 0,8 ponto. Na leitura B, `full` a uma sessão por minuto seria 0,8 ÷ 13,5 ≈ 6%, acima de 5%. As listas abaixo são da sessão contínua (pior caso), não do uso real. Em pontos de um núcleo, passam de 5 pontos: `goroutine`, `goroutineleak`, `threadcreate`, `heap`, `allocs` e `stuck`, todos com sessão contínua. Em aumento relativo à linha de base, passam de 5%: `full` (+35%), `memory-growth` (+30%), `trace` (+24%), `gc-latency` (+23%), `latency-low-cpu` (+15%), `goroutine-growth` (+15%), `block` (+10%) e `mutex` (+8%), além das seis de sessão contínua. Abaixo de 5%, só `cpu-high` (+3,6%) e `cpu` (+2,9%). Em p99, passam de 10%: `heap` (+69%), `threadcreate` (+36%), `stuck` (+29%), `goroutine` (+22%), `allocs` (+20%) e `goroutineleak` (+16%). `trace` (+9,7%) fica no limite, com faixa entre rodadas de 0% a +67%.
- **Otimização.** Está fora de escopo desta tarefa e vira tarefa nova se o owner decidir que o custo é alto.
- **Análise por megabyte de perfil grande.** Medida na seção 7 (perfil pprof sintético de 1,28 MB e os dois traces gravados de 1,39 MB e 1,80 MB).
- **Conjunto de nove perfis de um só cobaia.** `BenchmarkAnalyzeFull` usa só o `cpu` e o `allocs` de `gcpressure`, o maior conjunto gravado de um mesmo cobaia nas fixtures. O conjunto completo de nove perfis só existe na coleta ao vivo de `tools/overhead`, e não nos benchmarks.
- **Pausa do mundo do `goroutine`.** Medida na seção 7.

- **Decisão do owner (2026-11-29): o limite de 5% do PRJ-09 §2 é lido em pontos de um núcleo, sobre o uso real.** O candidato de 10% de p99 continua relativo e não é cumprido pelo trace na rodada r3 (seção 7.1); esse item vai para uma tarefa da F5, antes da v1. O veredito por fase e por rodada, com a deriva de cada uma, está na seção 7.1; a leitura relativa (B) aparece lá só para referência e não está decidida.

## 7. Medições fechadas no BE-F4-008 (gate da v1.0.0)

São os três itens que estavam abertos na seção 6. A tarefa BE-F4-008 os mediu ([Arch/Plano/Backend/Tarefas/F4/BE-F4-008.md](../Arch/Plano/Backend/Tarefas/F4/BE-F4-008.md)). Dados brutos: `docs/overhead/uso-r1.json`, `docs/overhead/stw-goroutine.txt`, `docs/overhead/large-analysis.txt`, `docs/overhead/large-trace.txt`. Mesma máquina da seção 1; o processo rodou sozinho, sem outra suíte.

### 7.1 Custo de uso real (fases `uso-cpu` e `uso-trace` de `tools/overhead`)

As fases usam a janela padrão de cada perfil e iniciam uma sessão a cada `DefaultLimits().MinInterval` (60 s, PRJ-09 §3), e não em sequência. Cada fase dura 120 s, com 2 sessões. Foram medidas três rodadas, uma após a outra, em máquina ociosa (`uso-r1`, `uso-r2`, `uso-r3`, 2026-11-29). Cada rodada é um lote: baseline, as duas fases e o baseline final. A **deriva** de uma rodada é o baseline final menos o inicial, em pontos de CPU e em p99.

| Rodada | Fase | CPU sem sessão (%) | CPU com sessão (%) | Δ CPU (pontos) | p99 sem (ms) | p99 com (ms) | Δ p99 | Deriva da rodada (pontos de CPU / p99) |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| r1 | `uso-cpu` (janela 30 s) | 15,99 | 16,47 | +0,47 | 1,603 | 1,666 | +3,9% | +4,7 / +43% |
| r1 | `uso-trace` (janela 5 s) | 15,99 | 20,52 | +4,53 | 1,603 | 1,760 | +9,7% | +4,7 / +43% |
| r2 | `uso-cpu` | 19,02 | 21,67 | +2,65 | 1,636 | 2,580 | +57,7% | +6,0 / +67% |
| r2 | `uso-trace` | 19,02 | 19,45 | +0,44 | 1,636 | 1,978 | +20,9% | +6,0 / +67% |
| r3 | `uso-cpu` | 18,11 | 18,22 | +0,11 | 1,688 | 1,626 | −3,7% | +1,0 / −5% |
| r3 | `uso-trace` | 18,11 | 18,56 | +0,45 | 1,688 | 2,233 | +32,3% | +1,0 / −5% |

Faixa nas três rodadas: Δ de CPU de `uso-cpu` de +0,11 a +2,65 (mediana +0,47); de `uso-trace` de +0,44 a +4,53 (mediana +0,45). Δ de p99 de `uso-cpu` de −3,7% a +57,7%; de `uso-trace` de +9,7% a +32,3%. Brutos por rodada: `docs/overhead/uso-r1.json`, `uso-r2.json`, `uso-r3.json`.

**Valor atípico de CPU por sessão.** O +4,53 do `uso-trace` da r1 vem com CPU por sessão de 2.719 ms (calculada como na seção 2.2: (CPU com − CPU sem × wall com ÷ wall sem) ÷ sessões). A mesma fase tem 262 ms na r2 e 269 ms na r3, cerca de dez vezes menos. Não encontrei a causa nos dados. O `uso-cpu` também varia muito entre rodadas (284, 1.593 e 64 ms por sessão). O custo por sessão, portanto, não é estável entre rodadas, e a mediana (+0,45 ponto para o `uso-trace`) é a leitura representativa, não o máximo.

**Veredito por fase, pela leitura decidida pelo owner (2026-11-29): o limite de 5% é lido em pontos de um núcleo, sobre o uso real (seção 6).**

- **CPU, 5 pontos: cumprido nas três rodadas, nas duas fases.** O maior Δ é +4,53 (`uso-trace`, r1). Cada Δ está dentro da deriva da própria rodada, então o resultado é "abaixo de 5 pontos" e não se separa do ruído deste método.
- **p99, limite candidato de 10% (seção 6): não cumprido por `uso-trace` na r3** (+32,3%) e ultrapassado por ele na r2 (+20,9%) e por `uso-cpu` na r2 (+57,7%). Os casos da r2 estão dentro da deriva daquela rodada (+67%). O caso da r3 **não** é explicado pela deriva (−5%). O limite de p99 é relativo, porque p99 não tem pontos de um núcleo; o owner decidiu que será investigado em tarefa da F5, antes da v1.

Só para referência, o aumento relativo de CPU (leitura B, não decidida) é +28% (`uso-trace` r1), +2,3% (`uso-trace` r2), +2,5% (`uso-trace` r3), +2,9% (`uso-cpu` r1), +13,9% (`uso-cpu` r2) e +0,6% (`uso-cpu` r3).

### 7.2 Pausa do mundo de uma sessão de `goroutine`

`BenchmarkGoroutineSessionSTW` (`tools/overhead/stw_test.go`) roda uma sessão do tipo `goroutine` pela API pública `Scope.Run`, com 1 mil, 10 mil e 100 mil goroutines vivas, lendo `/sched/pauses/total/other:seconds` antes e depois de 20 operações. O histograma dá só buckets: cada linha mostra o limite inferior e o superior do tempo total de pausa por operação. Comando: `go test -run '^$' -bench 'GoroutineSessionSTW|GoroutineControlSTW' -benchtime 20x -count 3 ./tools/overhead`. Três rodadas; as faixas são o mínimo e o máximo das três.

| Goroutines vivas | Tempo por sessão (ms) | Pausas por sessão | Total de pausa, limite inferior (ms) | Total de pausa, limite superior (ms) |
|---:|---:|---:|---:|---:|
| 1 000 | 10,9 a 11,6 | 3,1 | 2,23 a 2,39 | 2,66 a 2,89 |
| 10 000 | 130 a 135 | 5,1 | 67,1 a 72,1 | 80,5 a 86,0 |
| 100 000 | 1 584 a 1 839 | 9,1 | 1 075 a 1 271 | 1 310 a 1 524 |

O controle sem sessão (`BenchmarkGoroutineControlSTW`) dá 0,1 pausa por operação, ou seja, 2 pausas por rodada de 20 operações, e menos de 0,04 ms por operação: o harness contribui quase nada. **Com 100 mil goroutines, uma sessão para o mundo por cerca de 1,1 a 1,5 s, a maior parte dos 1,6 a 1,8 s de duração.** Isso passa do limiar do aviso da página (PRJ-09 §2). O número de pausas por sessão (3, 5, 9) foi observado, não decomposto por parada; o perfil segue o caminho concorrente e o dump `debug=2`, que param o mundo (`runtime/mprof.go`).

- **Pausa do perfil `goroutine` com 100 mil goroutines (aviso, registrado em 2026-11-29).** Uma sessão de goroutine para o mundo por cerca de 1,1 a 1,5 s, a maior parte dos seus 1,6 a 1,8 s (seção 7.2). Coletar `goroutine` com esse número de goroutines vivas custa caro para o serviço; a página já avisa acima de 100 mil (PRJ-09 §2).

### 7.3 Análise de perfis de 1 MB ou mais

Nenhuma fixture `.pprof` gravada chega a 1 MB. Foram medidas duas entradas, que não são a mesma coisa:

- **`analysis.Load` sobre um perfil cpu sintético de 1.278.476 bytes** (`analysis/analysis_large_benchmark_test.go`, montado em memória com `github.com/google/pprof/profile`; 60 mil amostras, 12 quadros cada, 2 mil funções). Cinco rodadas de cinco operações: 361 a 380 ms por operação (mediana 370 ms), 3,4 a 3,5 MB/s, 281 MB e 2,71 M alocações por operação. É sintético: mede o parser nessa escala, não a forma de um programa real.
- **`tracex.Summarize` sobre os dois traces gravados de 1 MB ou mais** de `detector/rt` (`tracex/tracex_benchmark_test.go`, `BenchmarkSummarizeMegabyte`). Cinco rodadas de dez operações:

| Trace | Tamanho | Tempo por operação (ms) | Vazão (MB/s) |
|---|---:|---:|---:|
| `serial.trace` (go1.27) | 1,39 MB | 119,8 a 131,4 (mediana 125) | 10,6 a 11,6 |
| `gcheavy.trace` (go1.27) | 1,80 MB | 72,7 a 79,7 (mediana 76) | 22,6 a 24,8 |

O `analysis.Load` não parseia trace: guarda os bytes para o `tracex` (`analysis/bundle.go`), então o custo do trace é o do `tracex` acima. Um `.pprof` gravado de 1 MB ou mais continua faltando nas fixtures; o perfil sintético cobre o parser, não uma gravação real.

### 7.4 p99 de `uso-trace` medido de novo com deriva controlada (BE-F5-010, 2026-12-01)

A tarefa BE-F5-010 mediu de novo o p99 de `uso-trace`, sob a decisão do owner de 2026-11-29 (seção 7.1). Método: cada segmento dura 90 s, e não 120 s, para que cinco rodadas de duas fases caibam no limite de 600 s de um comando do shell. Uma rodada roda `-interleave -phases uso-cpu,uso-trace -duration 90s`: base, `uso-cpu`, base, `uso-trace`, base, a 300 requisições por segundo e 16 trabalhadores (seção 2.2). Cada fase é lida contra a linha de base logo antes dela. A deriva da rodada é a variação do p99 da linha de base do início ao fim da rodada (`drift_p99_pct`); acima de 5% a rodada é descartada e repetida (`discarded`). Cada segmento tem cerca de 27 000 requisições, que é a amostra do seu p99 (`requests` no JSON). Nada mais rodou durante a medição. As rodadas são `docs/overhead/uso-trace-r1.json` a `uso-trace-r5.json` (cada um com o seu `.md`); o log de cada rodada, com as sessões, é `docs/overhead/diag/sessoes-r1.log` a `sessoes-r5.log`.

Tentativas: cinco, e as cinco foram aceitas; nenhuma foi descartada.

| Rodada | Deriva do p99 (%) | Δ p99 `uso-trace` (%) | Δ p99 `uso-cpu` (%) | CPU por sessão `uso-trace` (ms) | CPU por sessão `uso-cpu` (ms) |
|---|---:|---:|---:|---:|---:|
| r1 | 0,69 | −0,1 | −1,3 | −354 | 187 |
| r2 | 3,94 | −0,0 | −3,3 | −43 | 23 |
| r3 | 0,68 | +2,2 | −1,6 | 55 | 648 |
| r4 | 3,22 | −1,1 | +0,1 | 224 | 671 |
| r5 | 1,85 | +3,0 | +0,0 | 136 | −16 |

- **p99 de `uso-trace`:** Δ por rodada de −1,1% a +3,0%, mediana −0,0%. A mediana das rodadas, pelo `-merge` (mediana do p99 sem e com sessão), é 1,63 ms sem e 1,66 ms com: **+1,9%**, abaixo do limite candidato de 10%. As duas leituras diferem porque uma toma a mediana do Δ de cada rodada e a outra a mediana de cada coluna; as duas estão nos JSON.
- **CPU por sessão de `uso-trace`:** mínimo −354 ms (r1), máximo +224 ms (r4), mediana +55 ms. **`uso-cpu`:** mínimo −16 ms (r5), máximo +671 ms (r4), mediana +187 ms. Δ de CPU de `uso-trace` por rodada de −0,8 a +0,5 pontos, mediana +0,0 pontos.
- **Por que a CPU por sessão é ruidosa:** ela subtrai da CPU de uma fase a CPU da linha de base vizinha. O ruído dessa diferença é de cerca de um ponto de um núcleo, e o custo de uma sessão é de 0,1 a 0,3 ponto, então a estimativa pode dar negativa. Este método não resolve a CPU por sessão; o perfil abaixo dá o custo.
- **Sessões:** os logs de sessão dão 5 067,9 a 5 089,2 ms de duração para `uso-trace` (10 sessões) e 30 014,0 a 30 031,7 ms para `uso-cpu` (10 sessões), sem atípico. Comando: `grep "sessão uso-trace" docs/overhead/diag/sessoes-r*.log`.

**Perfis (rodada de diagnóstico, fora das cinco rodadas).** Comando: `overhead -duration 90s -phases uso-trace -profile <prefixo> -run diag-d1 -out diag.json`, com o binário de `go build ./tools/overhead`, sozinho na máquina. Cada segmento tem perfil de CPU e de bloqueio: `docs/overhead/diag/cpu-00-base.pprof`, `cpu-01-uso-trace.pprof`, `cpu-02-base.pprof` e `block-00-base.pprof`, `block-01-uso-trace.pprof`, `block-02-base.pprof` (2 a 44 KB cada), com o texto de cada um em `*.top.txt`. O registro da rodada é `diag.json` e `diag.md`; o log das sessões é `sessoes-diag.log`.

- **Amostras nos 90 s:** 13,10 s na primeira linha de base (`go tool pprof -top -unit=ms docs/overhead/diag/cpu-00-base.pprof`, linha "Total samples"), 12,77 s no segmento com sessão (`cpu-01-uso-trace.pprof`) e 14,11 s na segunda linha de base (`cpu-02-base.pprof`). As duas linhas de base diferem em 1,0 s entre si, então a diferença de 0,33 s do segmento com sessão está dentro da variação deste método.
- **CPU da sessão:** 190 ms de CPU sob `main.pacedLoop`, cerca de 95 ms por sessão (2 sessões). Comando: `go tool pprof -top -cum -focus=pacedLoop -unit=ms docs/overhead/diag/cpu-01-uso-trace.pprof`, salvo em `cpu-01-session-focus.txt`. Toda ela está em `Scope.Run`, `analysis.Bundle.readTrace`, `tracex.Summarize` e `detector.Run`. O controle, o mesmo foco na primeira linha de base, não tem amostras (`cpu-00-focus-check.txt`). Nenhum quadro de `collector.collectTrace` ou de `runtime/trace` aparece acima do limiar do perfil.
- **Diferença com e sem sessão:** `go tool pprof -top -unit=ms -diff_base docs/overhead/diag/cpu-00-base.pprof docs/overhead/diag/cpu-01-uso-trace.pprof`, salvo em `cpu-diff-01-vs-00.txt`. As maiores variações estão na espera ociosa das threads: `syscall/linux.Syscall6` −3,7% e `runtime.futex` +2,9% dos 13,10 s da base. Na decodificação do JSON da carga (`consumeValue`) a diferença é de 1,6% acumulado. Correção de um rascunho anterior: esta seção dizia que a diferença era menor que 0,5% do total; a saída mostra até 3,7%, e a resolução fica declarada aqui como ela é.
- **Resolução:** diferenças de 1,6% a 3,7% das amostras, entre duas execuções, são o piso de ruído deste perfil. Um custo do trace do runtime abaixo de cerca de 2% a 4% da CPU não apareceria aqui.
- **Perfil de bloqueio:** `runtime.chanrecv2`, os trabalhadores de carga esperando os seus ticks, é 85,13%, 84,36% e 84,15% do tempo bloqueado nos três segmentos. Comando: `go tool pprof -top -unit=ms docs/overhead/diag/block-01-uso-trace.pprof` (e os outros dois). Nenhum evento da sessão se destaca.

**Hipóteses, com o perfil:**

- **H1, custo do runtime com o trace ligado:** não confirmada na resolução deste perfil (acima). Nenhum quadro do trace do runtime aparece acima do limiar, e a CPU das goroutines de requisição varia menos que o piso de ruído.
- **H2, custo da biblioteca (buffer, cópia, análise):** a CPU da sessão está na análise (`tracex` e detectores), cerca de 95 ms por sessão, e não na cópia do buffer. Ela não aparece como mudança de p99 além do ruído (mediana +1,9%). Não foi alterada: o custo é pequeno, não há ganho mensurável de p99, e `collector/` e `tracex/` não foram tocados. Se o owner quiser menos CPU por sessão, a análise do `tracex` é o lugar a olhar.

**Valor atípico da BE-F4-008 (2 719 ms por sessão em `uso-trace` r1).** Não reproduzido: em dez sessões de `uso-trace` nestas rodadas, a CPU por sessão fica dentro do ruído do método, e a duração de cada sessão é de 5,07 a 5,09 s. **Causa desconhecida**; fica declarado aqui sem causa, como o critério permite.

**Também não reproduzido:** os +32,3% de `uso-trace` na r3 da seção 7.1. Em cinco rodadas com deriva controlada, o maior Δ de p99 de uma rodada é +3,0%. As rodadas não foram rodadas com o método antigo, então esta seção não separa o método do estado da máquina.

**Veredito:** a mediana do Δ p99 de `uso-trace` é +1,9%, dentro do limite candidato de 10%, com deriva controlada (5 rodadas, 0 descartadas; a maior deriva aceita é 3,94%). A causa da variação do p99 não foi encontrada além do ruído; o custo de CPU por sessão é a análise de trace da biblioteca (cerca de 95 ms por sessão), e o runtime não foi confirmado como causa na resolução deste perfil.

### 7.5 Custo da análise do trace: `tracex.Summarize` (BE-F5-015, 2026-12-02)

A tarefa BE-F5-015 reduziu a CPU de `tracex.Summarize` sem mudar o resultado. Antes, as tabelas de espera montavam a chave com `fmt` numa string nova a cada bloqueio e a cada despertar, e copiavam a pilha a cada bloqueio mesmo quando a espera já estava na tabela. Agora a chave é escrita com `strconv.AppendInt` num buffer que o acumulador reaproveita; a string só é criada na entrada nova; o despertar de uma goroutine bloqueada encontra a sua entrada pela chave guardada no bloqueio; e a pilha só é copiada na entrada nova. A chave tem os mesmos bytes de antes, então a ordem de `TopWaits` e de `TopRunnable` não muda. `Summarize` devolve o mesmo `Summary` nos 16 traces gravados de Go 1.26 e 1.27 (teste de golden `TestSummaryGolden`, arquivos em `tracex/testdata/golden/`). Nenhum identificador exportado mudou.

**Método, corrigido em 2026-12-02 por decisão do owner.** A parcela P das chaves de espera na CPU é (`tracex.tableWait` acumulado + `tracex.copyFrames` acumulado) dividido por `tracex.summarize` acumulado, a partir de um perfil de CPU do commit de linha de base `2e2b2af`, rodado sem `-test.memprofilerate`: três execuções de 20 s por benchmark, cerca de 2 400 a 3 000 amostras por execução a 100 Hz. A parcela A das alocações é a mesma razão em `alloc_objects`, a partir de um perfil de memória com `-test.memprofilerate=1`, cuja contagem é exata. A primeira medição pôs o profiler de memória na mesma execução do perfil de CPU; o custo dele caía em `mallocgc` sob `waitKey` e `tableWait`, o que inflou P para 93,5% (Summarize), 97,1% (serial) e 85,4% (gcheavy). Essa medição não entra nas metas. Benchmarks: `go test -run '^$' -bench -benchmem -count=10 -timeout 20m ./tracex`, comparados com o `benchstat` fixado, na mesma máquina (Intel i7-10750H, 8 threads), sem outra carga.

| Benchmark | P, três execuções (%) | Mediana de P (%) | A (%) |
|---|---|---:|---:|
| `BenchmarkSummarize` | 51,2; 50,7; 49,9 | 50,7 | 96,9 |
| `BenchmarkSummarizeMegabyte/serial.trace` | 58,8; 60,3; 60,5 | 60,3 | 99,9 |
| `BenchmarkSummarizeMegabyte/gcheavy.trace` | 21,0; 19,8; 19,9 | 19,9 | 95,4 |

**Metas, fixadas nas medianas:** com P de 20% ou mais, sec/op cai pelo menos P/2 (Summarize: pelo menos 25,4%; serial: pelo menos 30,2%); com P abaixo de 20% (gcheavy), basta uma queda com p < 0,05. allocs/op cai pelo menos A/2 (Summarize pelo menos 48,5%; serial pelo menos 49,9%; gcheavy pelo menos 47,7%).

**Resultado (benchstat, `-count=10`, base `2e2b2af` contra a mudança; p = 0,000 em todas as comparações):**

| Benchmark | sec/op antes | sec/op depois | Δ sec/op | allocs/op antes | allocs/op depois | Δ allocs/op | Δ B/op |
|---|---:|---:|---:|---:|---:|---:|---:|
| `Summarize` | 9,307 ms | 6,549 ms | −29,6% | 44 613 | 5 298 | −88,1% | −77,5% |
| `serial.trace` | 328,0 ms | 149,3 ms | −54,5% | 1 348 700 | 103 400 | −92,3% | −89,9% |
| `gcheavy.trace` | 98,76 ms | 73,69 ms | −25,4% | 177 484 | 9 874 | −94,4% | −69,3% |

Todas as metas são cumpridas: sec/op de Summarize (−29,6%, contra pelo menos −25,4%), de serial (−54,5%, contra pelo menos −30,2%) e de gcheavy (−25,4%, com p = 0,000); allocs/op dos três benchmarks. O arquivo do benchstat é `docs/overhead/summarize-benchstat.txt`; as execuções brutas são `summarize-base.txt` e `summarize-novo.txt`. O benchstat foi lido antes de calcular as medianas de P; o veredito vale nas duas ordens, porque o resultado de gcheavy (−25,4%) passa nos dois ramos da regra (P/2 fica perto de 10%) e a folga de Summarize é de cerca de 4 pontos.

**Limite:** a maior parte da CPU que sobra é a decodificação de `golang.org/x/exp/trace` (`ReadEvent`, cerca de 40% do perfil novo, ADR-0007). Ela não muda aqui.

**Fronteira e conferência independente (revisão do PR #109, 2026-12-02).** (i) O P de gcheavy (19,9% acima) fica na fronteira de 20%: o revisor mediu 20,0% no mesmo commit de linha de base, em uma execução de 20 s. A meta vale nos dois regimes (P/2 é cerca de 10%, e exige-se queda com p < 0,05), então o veredicto não depende de o valor cair de um lado ou do outro dos 20%. (ii) Benchstat independente do revisor (`-count=10`, execuções intercaladas, máquina livre): sec/op de Summarize de 7,840 ms para 4,931 ms (−37,1%), de serial de 256,1 ms para 123,5 ms (−51,8%), de gcheavy de 85,96 ms para 71,61 ms (−16,7%), p = 0,000; allocs/op e B/op idênticos aos da tabela acima. O sec/op varia entre rodadas (base ±12 a 18%), então as duas medições dão a faixa: Summarize −29,6% a −37,1%, serial −51,8% a −54,5%, gcheavy −16,7% a −25,4%. Os números de alocação são os mesmos nas duas. Fonte: `docs/pr-review/gopherscope/109/2026-12-02_13-51-28/report.md`.
