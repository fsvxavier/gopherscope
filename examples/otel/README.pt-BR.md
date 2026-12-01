# otel

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

O exemplo otel mostra a integração do GopherScope com o OpenTelemetry: uma sessão de CPU que envia os seus spans, as suas métricas e os seus
registros de log ao SDK do OpenTelemetry, e um perfil cujas amostras carregam o trace da requisição que iniciou o laço (ADR-0016, RFC-0014).

## O que mostra

`otelscope.Observer` transforma os eventos de uma sessão em um span de sessão, um span por passo, os contadores do catálogo e um registro de
log por achado (RFC-0014 §3, Parte A). `otelscope.NewTracerProvider` grava o `trace_id` e o `span_id` de um span de requisição amostrado como
rótulos de pprof nas goroutines que rodam sob ele (RFC-0014 §5 R8, Parte B). A análise lê esses rótulos como exemplares do achado (RFC-0014
§5 R10): o achado `cpu.busy_loop` deste exemplo lista o trace da requisição `GET /spin`. O SDK e os seus exportadores (de stdout e de
OTLP/HTTP) pertencem a este exemplo, não ao módulo (ADR-0016).

## Integrar em 3 passos

A integração são três chamadas, escritas em `scenario` e `newTelemetry` em `main.go`:

1. Construa os três providers do SDK com os seus exportadores, e envolva o provider de tracer com `otelscope.NewTracerProvider`, para que o span
   da requisição rotule as suas goroutines.
2. Crie o `Scope` com `gopherscope.WithObserver(otelscope.Observer(...))`, entregando a ele os três providers do SDK.
3. Execute uma sessão com `Scope.Run` sob o span da requisição. O relatório é o mesmo de sem o módulo; a telemetria segue para os
   exportadores.

```go
tp := otelscope.NewTracerProvider(sdkTracerProvider)
ctx, span := tp.Tracer("example").Start(context.Background(), "GET /spin")
s, err := gopherscope.New(gopherscope.WithObserver(otelscope.Observer(
	otelscope.WithTracerProvider(sdkTracerProvider),
	otelscope.WithMeterProvider(sdkMeterProvider),
	otelscope.WithLoggerProvider(sdkLoggerProvider),
)))
r, err := s.Run(ctx, collector.Recipe{Name: "otel", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
span.End()
```

## Ler o relatório

O defeito deste exemplo é o laço ocupado `spin` em `main.go`. O relatório gravado por `-record` tem o seu achado em `output/report.json`; os
comandos abaixo leem apenas o array `findings`.

<!-- verify expect="cpu\.busy_loop" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

O achado nomeia a requisição cujas amostras caíram no laço. O seu exemplar é o `trace_id` que o span da requisição gravou como rótulo, um
identificador hexadecimal de 32 caracteres:

<!-- verify expect="trace_id" -->
```sh
grep -A2 '"exemplars"' output/report.json
```

<!-- verify expect="[0-9a-f]{32}" -->
```sh
grep -A4 '"exemplars"' output/report.json | grep '"value"'
```

## Executar

Cada achado imprime o seu código, a sua função e o seu arquivo e linha. A telemetria da sessão segue como linhas JSON na mesma saída, uma
linha por span, por registro de log e para as métricas da sessão:

<!-- verify expect="cpu\.busy_loop main\.spin main\.go:[0-9]+" -->
```sh
./otel
```

<!-- verify expect="gopherscope\.session" -->
```sh
./otel | grep -o '"Name":"gopherscope.session"'
```

## Enviar por OTLP

`-otlp <host:porta>` troca os exportadores de saída padrão por exportadores OTLP/HTTP sem TLS, que enviam os três sinais ao endpoint dado
(RFC-0017 §5 R8). O endpoint não tem esquema nem caminho. Para enviar a sessão à stack local de `examples/dashboards`, cujo coletor escuta em
`127.0.0.1:4318`:

```sh
docker compose -f ../dashboards/compose.yaml up -d
./otel -otlp 127.0.0.1:4318
docker compose -f ../dashboards/compose.yaml down -v
```

Com `-otlp`, a saída mantém só os achados. `-record` ignora `-otlp`. Se uma exportação falhar, por exemplo porque nenhum coletor escuta no
endpoint, os achados são impressos do mesmo jeito, o erro da exportação vai para a saída de erro e o status de saída é 1. O shutdown espera no
máximo cinco segundos pelo último lote; um lote que não sai a tempo se perde. Depois que a stack sobe, o Loki pode levar cerca de 100
segundos para responder 200 em `/ready`, então espere por ele antes de olhar os logs.

## Demonstração

`-demo` troca a sessão única por onze sessões, uma depois da outra, cujas cargas produzem os 22 códigos do catálogo (RFC-0017 §5 R9):
cpu-hot, cpu-logging, alloc, heap-churn, heap-leak, goroutine-conc, goroutine-leak, goroutine-io, block, trace e trace-sched. Cada sessão
roda sob o seu próprio span de requisição, as suas cargas param quando ela termina, e nenhuma goroutine de carga sobrevive a ela. A execução
leva cerca de 20 segundos. Para enviá-la à stack local:

```sh
./otel -otlp 127.0.0.1:4318 -demo
```

As janelas são curtas e algumas cargas dividem a sessão, então alguns limiares mudam na sessão deles pela configuração pública
(ADR-0013):

| Sessão | Limiar | Padrão | Demonstração |
|---|---|---|---|
| heap-churn | `mem.readall_min_bytes` | 32 MiB | 8 MiB |
| heap-churn | `mem.concat_min_objects` | 100000 | 10000 |
| heap-churn | `mem.churn_share` | 0,10 | 0,05 |
| heap-leak | `mem.leak_min_growth_bytes` | 8 MiB | 1 MiB |
| heap-leak | `mem.escape_min_objects` | 1000000 | 100000 |
| goroutine-conc | `conc.stuck_min_minutes` | 1 | 0 |
| trace | `conc.parallel_min_util` | 0,30 | 0,40 |

`mem.churn_share` é menor porque as cargas de read_all e string_concat da mesma sessão contam no total da janela: a fatia do site de churn
mediu de 0,07 a 0,11. `conc.parallel_min_util` é maior porque a carga de GC da mesma sessão
conta no uso dos processadores: o uso mediu de 0,27 a 0,30. Com `conc.stuck_min_minutes` em 0, `conc.deadlock` prova só a forma do problema (RFC-0006 §10.1). `cpu.gc_pressure`,
`rt.gc_latency` e `conc.thread_creation` são do processo inteiro e não têm linha, e `rt.sched_latency` aponta a espera mais próxima do
programa, com confiança baixa.

O teste da demonstração fica atrás da tag de build `demo`, para que a execução padrão do exemplo não pague por ele:

```sh
go test -race -timeout 30s -tags demo -run TestDemo ./...
```

## Saída esperada

As primeiras linhas da execução são os spans da sessão, na ordem em que o exportador os grava: o passo de coleta, o passo de análise e o span
da sessão, cada um com o `trace_id` da sua sessão. O span da requisição `GET /spin` vem da mesma execução e guarda o `trace_id` que o exemplar
lista. A linha seguinte é o registro de log do achado, com `gopherscope.finding` como nome do evento e o trace do span da sessão. As últimas
linhas são as métricas e o recurso. A última linha da saída do terminal é o achado: `cpu.busy_loop main.spin main.go:<linha>`, em que a linha
é a do laço em `spin`.

## Regenerar

A saída do exemplo é gravada com `tools/examples/record.sh otel` (ou `make examples-record EXAMPLE=otel`). A gravação executa o exemplo com
`-record output`, que grava `output/report.json` e não envia telemetria, e depois executa os comandos deste README em `output/commands.txt`.
A saída gravada é um retrato de uma execução; os identificadores dos exemplares mudam a cada execução.
