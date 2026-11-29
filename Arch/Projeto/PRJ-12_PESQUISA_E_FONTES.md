# PRJ-12 — Pesquisa: possibilidades técnicas e fontes

**Projeto GopherScope** · v0.1 (proposta) · 2026-11-22 · Origem: pesquisa feita para este acervo, seguindo a skill `anti-hallucination` indicada pelo owner

Este documento registra **o que foi verificado, como e com que confiança**, e as alternativas avaliadas por tema. Os demais documentos citam as verificações pelo número (`PRJ-12 §2 V4`).

## 1. Método

| Fonte | Como foi usada | Confiança |
|---|---|---|
| **Código e `go doc` do Go 1.27.4** instalado localmente (`go version go1.27.4 linux/amd64`) | leitura direta de `runtime/pprof`, `net/http/pprof`, `runtime/trace`, `runtime`, `database/sql`, `net/http`, `sync` | **ALTA** |
| **Proxy de módulos do Go** (`go list -m -json <módulo>@latest`), em 2026-11-22 | versão e data da última versão de cada biblioteca | **ALTA** para versão e data |
| **`go doc` dos módulos baixados** | assinaturas de API de bibliotecas de terceiros | **ALTA** |
| **Páginas web lidas** | blog e notas de versão do Go, páginas de ferramentas | **ALTA** se oficial, **MÉDIA** se de terceiro |
| Conhecimento geral, sem conferência | marcado `[não verificado]` no texto | **BAIXA** |

Nenhuma afirmação de API neste acervo vem só de memória; onde não houve conferência, o texto diz.

## 2. Verificações

| Nº | Afirmação | Fonte | Confiança |
|---|---|---|---|
| V1 | O perfil de CPU usa `pprof.StartCPUProfile` e `pprof.StopCPUProfile`, não é um `pprof.Profile`, e amostra a 100 Hz (`const hz = 100`). Um segundo início simultâneo devolve o erro `cpu profiling already in use` | `runtime/pprof/pprof.go` do Go 1.27.4 | ALTA |
| V2 | `heap` e `allocs` são o mesmo dado; muda a visão padrão (`inuse_space` no `heap`, `alloc_space` no `allocs`). O perfil reflete o último GC concluído. `runtime.MemProfileRate` vale `512 * 1024` por padrão e deve ser alterado uma única vez, no início do programa | `go doc runtime/pprof.Profile`, `go doc runtime.MemProfileRate` | ALTA |
| V3 | Perfis predefinidos no Go 1.27: `goroutine`, `goroutineleak`, `allocs`, `heap`, `threadcreate`, `block`, `mutex`. `WriteTo(w, debug)`: `0` grava protobuf comprimido, `1` texto legado, `2` no perfil de goroutines grava no formato de panic não recuperado | `runtime/pprof/pprof.go` do Go 1.27.4 | ALTA |
| V4 | `goroutineleak`: experimental no Go 1.26 (`GOEXPERIMENT=goroutineleakprofile`); presente no Go 1.27.4 sem experimento (não há entrada em `internal/goexperiment/flags.go`). Detecta goroutines bloqueadas em channel, `select`, `sync.Mutex`, `sync.RWMutex`, `sync.WaitGroup`, `sync.Cond` cujo primitivo é inalcançável. **Não detecta** quando o primitivo é alcançável por variável global ou por goroutine executável, nem bloqueio em I/O de arquivo e de rede, chamada de sistema ou primitiva própria. Pode custar O(n²) passos num ciclo de GC no pior caso. Endpoint `/debug/pprof/goroutineleak` | notas de versão do Go 1.26 (https://go.dev/doc/go1.26); blog "Goroutine Leak Profiles", 2026-09-02 (https://go.googlesource.com/website/+/refs/heads/master/_content/blog/goroutine-leak-profiles.md); código do Go 1.27.4 | ALTA |
| V5 | `block`: a pilha é a do ponto que bloqueou; ligado por `runtime.SetBlockProfileRate(rate)`, que amostra em média um evento a cada `rate` nanossegundos bloqueados (`1` = tudo, `<= 0` desliga). `mutex`: a pilha é a do **fim da seção crítica** (`Unlock`); o valor é o tempo que **outras** goroutines esperaram; ligado por `runtime.SetMutexProfileFraction(rate)`, que devolve a taxa anterior (`0` desliga, `< 0` só lê) | `go doc runtime/pprof.Profile`, `go doc runtime.SetBlockProfileRate`, `go doc runtime.SetMutexProfileFraction` | ALTA |
| V6 | `runtime/trace`: `Start(w)`, `Stop()`, tarefas e regiões. `trace.FlightRecorder` (`NewFlightRecorder(cfg)`, `Start`, `Stop`, `WriteTo`, `Enabled`; config `MinAge`, `MaxBytes`) existe na biblioteca padrão desde o Go 1.25; só um gravador ativo por vez | `go doc runtime/trace.FlightRecorder`; doc de `golang.org/x/exp/trace` | ALTA |
| V7 | Leitura de trace por programa: `golang.org/x/exp/trace` tem `NewReader(r)` e `(*Reader).ReadEvent()`; `Event` expõe `Kind`, `Time`, `Goroutine`, `Proc`, `Stack`, `StateTransition`, `Range`, `Metric`. O pacote equivalente da biblioteca padrão é `internal/trace` e não pode ser importado. A versão de 2026-11-21 do módulo exige Go 1.26 | `go doc golang.org/x/exp/trace`; `go list -m -json` | ALTA |
| V8 | `net/http/pprof`: `seconds=N` em `allocs`, `block`, `goroutine`, `goroutineleak`, `heap`, `mutex`, `threadcreate` devolve perfil de diferença; em `profile` e `trace` é a duração (padrão 30 s e 1 s). `seconds` e `debug` são incompatíveis. `gc=N` força um GC antes do heap. Desde o Go 1.22 os caminhos exigem `GET` | `net/http/pprof/pprof.go` do Go 1.27.4 | ALTA |
| V9 | Leitura de perfil por programa: `github.com/google/pprof/profile` tem `Parse`, `ParseData`, `Merge`, `(*Profile).Normalize`; `Sample{Location, Value, Label}`; `Location{Line []Line}`; `Line{Function, Line, Column}`; `Function{Name, SystemName, Filename, StartLine}`. Nomes do runtime conferidos no Go 1.27.4: existem `runtime.mallocgc`, `gcBgMarkWorker`, `gcAssistAlloc`, `gcDrain`, `growslice`, `concatstrings`, `slicebytetostring`, `stringtoslicebyte`, `newobject`, `makeslice`, `chanrecv`, `chansend`, `selectgo`, `gopark`; **não existe** `runtime.scanobject`; `sync.Mutex.Lock` delega a `internal/sync.(*Mutex)`; a espera de rede passa por `internal/poll.runtime_pollWait`; `database/sql.(*DB).conn` e `net/http.(*Transport).getConn`, `queueForIdleConn`, `(*persistConn).roundTrip` existem Go 1.26.5 (BE-F4-007, perfis gravados em 2026-11-29, conferidos com `zcat` nos `.pprof` de `go1.26` e `go1.27`): aparecem nas duas versões `runtime.mallocgc`, `gcBgMarkWorker`, `gcAssistAlloc`, `gcDrain`, `growslice`, `concatstrings`, `slicebytetostring`, `stringtoslicebyte`, `newobject`, `makeslice`, `chanrecv`, `chansend`, `selectgo`, `gopark`, `internal/sync.(*Mutex)`, `internal/poll.runtime_pollWait`, `database/sql.(*DB).conn`, `net/http.(*Transport).getConn` e `net/http.(*persistConn).roundTrip`; `runtime.scanobject` não aparece em nenhuma das duas; `queueForIdleConn` não foi amostrado em nenhuma das duas, e a ausência num perfil não prova ausência no binário. | `go doc github.com/google/pprof/profile`; `grep` no código do Go 1.27.4 | ALTA |
| V10 | Conversores de `http.Handler` por framework (tabela de PRJ-06 §2). Conferido em 2026-11-27 com `go doc` (BE-F2-009): `adaptor.HTTPHandler(h http.Handler) fiber.Handler` no caminho `.../middleware/adaptor` de `github.com/gofiber/fiber/v3` v3.7.0 e de `github.com/gofiber/fiber/v2` v2.52.16; `Router.All(path string, handler any, handlers ...any) Router` na v3 e `Router.All(path string, handlers ...Handler) Router` na v2; `Group.Prefix` (campo, prefixo completo do grupo) nas duas; `fasthttpadaptor.NewFastHTTPHandler(h http.Handler) fasthttp.RequestHandler` em `github.com/valyala/fasthttp` v1.79.0, com `RequestCtx.Path`, `RequestCtx.NotFound` e `Server.Shutdown` | `go doc` de cada módulo na versão indicada | ALTA |
| V11 | A wiki oficial de diagnóstico diz que se pode coletar perfil em produção, que isso pode afetar o desempenho, e recomenda um perfil por vez. Não dá números de custo | https://go.googlesource.com/wiki/+/b1b4f103e6fcb87f856a1ce4e44e7e44ae7bb415/Diagnostics.md | ALTA para o que diz; custo **não medido** |
| V12 | O dump de goroutines traz o tempo de espera em **minutos**, só para goroutines em espera ou em chamada de sistema | `runtime/traceback.go` do Go 1.27.4 | ALTA |
| V13 | No Go 1.26 o coletor Green Tea virou padrão, e `runtime/metrics` ganhou contagem de goroutines por estado em `/sched/goroutines`, `/sched/threads:threads` e `/sched/goroutines-created:goroutines`. Os nomes exatos de cada métrica devem ser conferidos com `metrics.All()` na tarefa que os usa | notas de versão do Go 1.26 | ALTA |
| V14 | Busca de skills públicas para o tema (`npx skills find golang pprof profiling`): nenhuma encontrada em 2026-11-22 | execução do comando, seguindo a skill `find-skills` | ALTA |
| V15 | Tipos de valor de cada perfil no Go 1.27.4: `cpu` = `samples/count`, `cpu/nanoseconds` (período de 10 ms); `heap` e `allocs` = `alloc_objects/count`, `alloc_space/bytes`, `inuse_objects/count`, `inuse_space/bytes` (período de 524288 bytes; só `allocs` declara visão padrão, `alloc_space`); `goroutine/count`; `goroutineleak/count`; `threadcreate/count`; `block` e `mutex` = `contentions/count`, `delay/nanoseconds`. No perfil `mutex`, a pilha de um lock disputado trouxe `sync.(*Mutex).Unlock` e, logo abaixo, a linha do `Unlock` no código do programa | programa de sondagem executado localmente, lendo os perfis com `github.com/google/pprof/profile` | ALTA |
| V16 | `go.opentelemetry.io/otel` v1.47.0 (2026-10-02): o README declara traces, métricas e logs como estáveis; o `go.mod` declara `go 1.26.0`. Existem `trace.TracerProvider`, `metric.MeterProvider`, `log.LoggerProvider`, `log.Logger.Emit(ctx, record)`, `trace.SpanContextFromContext` e `trace.WithLinks`. O módulo não tem pacote de profiles | proxy de módulos; `go doc` na v1.47.0; README do módulo | ALTA |
| V17 | Sinal de profiles do OpenTelemetry: a especificação marca "Status: Alpha"; o pacote Go do protocolo é `go.opentelemetry.io/proto/otlp/profiles/v1development` v0.4.1 | `specification/profiles/README.md` do repositório da especificação (2026-11-23); proxy de módulos | ALTA |
| V18 | Rótulos de pprof (`pprof.Do`, `pprof.WithLabels`, `pprof.SetGoroutineLabels`; goroutine nova herda os rótulos de quem a criou) aparecem nas amostras do perfil de CPU e nos perfis `goroutine` e `goroutineleak`. Os perfis de pilha (`heap`, `allocs`, `block`, `mutex`, `threadcreate`) não carregam rótulo: `stackProfile.Label` devolve `nil` | `go doc runtime/pprof`; `runtime/pprof/pprof.go` e `proto.go` do Go 1.27.4 | ALTA |
| V19 | `github.com/grafana/otel-profiling-go` v0.7.0 (2026-10-06): `NewTracerProvider(tp, ...)` embrulha o `TracerProvider` e grava os rótulos de pprof `span_id` e `span_name`; marca o span com o atributo `pyroscope.profile.id` | `go doc` e código do módulo | ALTA |
| V20 | Convenções semânticas no módulo do OTel v1.47.0 (pacote `semconv/v1.43.0`): `code.function.name`, `code.file.path`, `code.line.number`, `code.stacktrace` | código do módulo | ALTA |
| V21 | Biblioteca decimal do ADR-0018: `github.com/cockroachdb/apd/v3` está na v3.2.3 (2026-03-23) e declara `go 1.17`. A API não foi conferida, porque nenhuma tarefa a usa ainda; confere-se com `go doc` na tarefa que criar `pkg/decimal` | `go list -m -json github.com/cockroachdb/apd/v3@latest` em 2026-11-23 | ALTA para versão e data |

## 3. Possibilidades avaliadas por tema

A decisão de cada tema está no ADR indicado. Versões e datas são do proxy de módulos em 2026-11-22.

### 3.1 Forma do produto (ADR-0001)

| Possibilidade | A favor | Contra |
|---|---|---|
| **Biblioteca embutida** (proposta) | uma linha para adotar; lê o runtime direto; funciona em qualquer framework | roda dentro do processo analisado; uma instância por processo |
| Serviço externo que coleta por `/debug/pprof` | não toca no código; serve vários serviços | precisa de rede até o endpoint, de implantação e de armazenamento; vira profiling contínuo |
| Só CLI | zero risco em produção | a pessoa ainda precisa saber coletar; sem página no serviço |
| Extensão de plataforma existente (Pyroscope, Parca) | reaproveita coleta e histórico | depende de a plataforma estar instalada; fora do alcance de quem não a tem |

A proposta combina a primeira com a terceira: biblioteca e CLI do mesmo código.

### 3.2 Leitura de perfis (ADR-0003)

| Possibilidade | Situação | Avaliação |
|---|---|---|
| **`github.com/google/pprof/profile`** (proposta) | pseudo-versão de 2026-11-18; é o pacote que o próprio `net/http/pprof` usa internamente para a diferença | leitor de referência do formato |
| Chamar `go tool pprof` como subprocesso | exige o toolchain do Go na máquina de produção | descartado |
| Ler o protobuf à mão | sem dependência | reimplementa o que já existe e é mantido |
| Só `debug=1` em texto | sem dependência | perde valores e linhas de inlining |

### 3.3 Execution trace (ADR-0007)

| Possibilidade | Situação | Avaliação |
|---|---|---|
| **`golang.org/x/exp/trace`** (proposta) | experimental; versão de 2026-11-21; exige Go 1.26 | único leitor público do formato atual |
| `go tool trace` como subprocesso | exige toolchain | descartado |
| Só oferecer o download do `trace.out` | nenhuma dependência | não detecta nada; fica como degradação se o leitor quebrar |

### 3.4 Frameworks (PRJ-06)

Além dos da matriz de PRJ-06 §2, existem e tiveram versão recente: `github.com/cloudwego/hertz` v0.10.6 (2026-08), `github.com/beego/beego/v2` v2.3.10 (2026-03), `github.com/zeromicro/go-zero` v1.11.0 (2026-11), `github.com/go-kratos/kratos/v2` v2.9.2 (2025-12), `github.com/gogf/gf/v2` v2.10.5 (2026-11). `github.com/hertz-contrib/pprof` está em v0.1.2 desde 2024-02. Como integram um `http.Handler`: `[não verificado]`.

### 3.5 Exportação (ADR-0010)

| Formato | Possibilidade | Situação | Avaliação |
|---|---|---|---|
| CSV | **`encoding/csv`** (proposta) | biblioteca padrão | sem alternativa necessária |
| DOCX | **gerar o OOXML mínimo com `archive/zip` e `encoding/xml`** (proposta) | biblioteca padrão | o relatório só precisa de títulos, parágrafos e tabelas; viabilidade a provar na primeira tarefa de DOCX |
| DOCX | `github.com/unidoc/unioffice/v2` | v2.15.0, 2026-11-13 | produto comercial `[não verificado: termos de licença]` |
| DOCX | `github.com/gomutex/godocx` | v0.1.5, 2024-09-01 | sem versão há mais de dois anos |
| DOCX | `github.com/fumiama/go-docx` | pseudo-versão de 2025-05-06 | sem versão marcada |
| DOCX | `github.com/nguyenthenguyen/docx` | pseudo-versão de 2023-06-21 | substitui texto em modelo; não cria tabela `[não verificado]` |
| PDF | **`github.com/signintech/gopdf`** (escolhida na BE-F3-003, RFC-0011 §10.1, 2026-11-28) | v0.38.6, 2026-11-21 (reconferida em 2026-11-28) | Go puro (`CGO_ENABLED=0`), MIT; 3 módulos linkados, `go mod graph` de 7 linhas; TTF por bytes com ToUnicode, quebra no meio da palavra, tabela, cabeçalho e rodapé, conferidos com `go doc` e programa de prova; sem fonte padrão; `phpdave11/gofpdi` transitiva em pseudo-versão de 2021 |
| PDF | `github.com/johnfercher/maroto/v2` | v2.4.4, 2026-10-22 (reconferida em 2026-11-28) | MIT, Go puro, API em grade com "página N de M" pronto; 14 módulos linkados, `go mod graph` de 114 linhas; motor `phpdave11/gofpdf` v1.4.3 sem versão desde 2025-05-01; preterida (RFC-0011 §10.1) |
| Fonte do PDF | **Go fonts 2.010** (Go Regular, Go Bold, Go Mono), de `golang.org/x/image@v0.48.0/font/gofont/ttfs` (escolhida na BE-F3-003) | tag de 2026-11-09 | BSD-3 do projeto Go; Latin-1 e Latin Extended-A completos (`sfnt.GlyphIndex`); 473668 bytes as três |
| Fonte do PDF | Noto Sans 2.015 e Noto Sans Mono 2.014 | `github.com/notofonts/notofonts.github.io` | SIL OFL 1.1; mesma cobertura; 1849484 bytes as três; substituta se o owner preferir licença de fonte |
| Fonte do PDF | DejaVu Sans e Sans Mono 2.37 | release `version_2_37` | licença Bitstream Vera e domínio público; mesma cobertura; 1803472 bytes as três |
| Fonte do PDF | Liberation | — | `[não verificado]`: download da release 2.1.5 falhou (404) |
| PDF | `github.com/go-pdf/fpdf` | v0.9.0, 2023-09-13 | sem versão há três anos |
| PDF | `github.com/jung-kurt/gofpdf` | v1.16.2, 2019-11-19 | abandonado |
| PDF | `github.com/chromedp/chromedp` (HTML → PDF) | v0.24.0, 2026-11-18 | fidelidade total ao HTML, mas exige Chrome na máquina; descartado para o padrão |
| PDF | imprimir pelo navegador (CSS de impressão) | sem dependência | boa degradação: a página já traz estilo de impressão |

### 3.6 Ferramentas relacionadas

Dossiês em `Arch/Concorrentes/`. Bibliotecas de apoio vistas: `github.com/felixge/fgprof` v0.9.5 (2024-08), `github.com/arl/statsviz` v0.8.2 (2026-08), `go.uber.org/goleak` v1.3.0 (2023-10), `github.com/mosn/holmes` v1.1.0 (2022-03), `github.com/grafana/pyroscope-go` v1.5.0 (2026-11).

### 3.7 Integração com OpenTelemetry (ADR-0016)

| Possibilidade | O que entrega | Avaliação |
|---|---|---|
| Achados como spans, métricas e logs pela API do OTel, com os provedores da aplicação | diagnóstico visível no backend que a aplicação já usa; alerta por métrica | **adotada**, em módulo separado |
| Correlação por rótulos de pprof `trace_id` e `span_id` | do problema de CPU ou de goroutine ao trace da requisição | **adotada**, opcional; só nos perfis que carregam rótulo (V18) |
| Exportar o perfil pelo sinal de profiles do OTel | perfil no mesmo backend dos outros sinais | **adiada**: sinal em Alpha, sem API no módulo Go (V16, V17) |
| OTel dentro do módulo raiz | uma importação a menos | recusada: dependência para todo usuário |
| Exportador OTLP próprio | funciona sem SDK na aplicação | recusada: duplica a configuração de destino |
| Só `slog` com ponte para logs do OTel (`go.opentelemetry.io/contrib/bridges/otelslog` v0.21.0) | registros de log | possível sem o módulo; não entrega métricas nem spans |
| Depender de `github.com/grafana/otel-profiling-go` | rótulos prontos | recusada como dependência; a técnica e a chave `span_id` são compatíveis (V19) |

## 4. O que ficou sem verificar

| Item | Onde pesa | Quando verificar |
|---|---|---|
| ~~Custo real de cada perfil~~ medido em BE-F4-005 (2026-11-29): mediana de 3 rodadas e linha de base do mesmo lote; método e números em `docs/overhead.md`. Resta `[não verificado]` a parada do mundo do perfil `goroutine` (PRJ-09 §2), que não foi medida à parte | PRJ-09 §2 | — |
| ~~API de `signintech/gopdf` e de `maroto/v2`~~ conferida em 2026-11-28 (BE-F3-003, RFC-0011 §10.1); resta `[não verificado]` o comportamento de acento das fontes core do maroto, que ficou fora da decisão | ADR-0010 | — |
| Se o subconjunto da Go font embutido em cada PDF exige o aviso da BSD-3 no próprio PDF | RFC-0011 §10.1 (2026-11-28) | owner |
| Viabilidade do DOCX mínimo no Word, LibreOffice e Google Docs | ADR-0010 | primeira tarefa de DOCX (F3) |
| Eventos exatos do trace para latência de GC e de escalonador | RFC-0008 | primeira tarefa de trace (F3) |
| Licença de cada dependência | PRJ-07 §5 | tarefa de CI da F0 |
| ~~Custo de gravar rótulos de pprof a cada span~~ medido em BE-F4-005 (2026-11-29): `BenchmarkSpanLabeled` contra `BenchmarkSpanPlain`, mediana de 10 execuções; número e limite em `docs/overhead.md` §4 | PRJ-09 §5; RFC-0014 §10 | — |
| Assinaturas do OTel além das de V16 (instrumentos de métrica, montagem do registro de log) | RFC-0014 §4.1 | tarefas de OpenTelemetry da F3 |
| Como hertz, beego, go-zero, kratos e GoFrame integram `http.Handler` | PRJ-06 §4 | quando houver pedido |
