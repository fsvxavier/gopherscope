# otel-demo

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

O exemplo otel-demo roda os 22 códigos do catálogo com carga real e envia a telemetria de cada sessão ao OpenTelemetry, para que os painéis de
`examples/dashboards` tenham dados para mostrar (RFC-0017 §5 R9). É a demonstração para a qual `examples/otel` aponta; a integração em si
está explicada lá.

## O que mostra

O exemplo roda onze sessões, uma depois da outra: cpu-hot, cpu-logging, alloc, heap-churn, heap-leak, goroutine-conc, goroutine-leak,
goroutine-io, block, trace e trace-sched. Cada sessão roda sob o seu próprio span de requisição, com as cargas da sua área rodando durante a
janela. As cargas ficam nos arquivos `demo_<área>.go`, uma função por código, copiadas dos exemplos `problem-*` ou das cobaias de
`internal/testprog`, com a marcação `// gopherscope:expect <código>` na linha que o achado aponta. Cada carga para quando a sua sessão
termina, e nenhuma goroutine de carga sobrevive a ela.

## Integrar em 3 passos

Cada sessão é a integração de `examples/otel`, escrita em `runDemoSession` em `demo.go`:

1. Construa os três providers do SDK com `newTelemetry` (`main.go`) e envolva o provider de tracer com `otelscope.NewTracerProvider`.
2. Crie o `Scope` com `gopherscope.WithObserver(otelscope.Observer(...))` e, quando a sessão pede, `gopherscope.WithThresholds`.
3. Inicie as cargas sob o span da requisição, rode a receita da sessão com `Scope.Run`, então pare as cargas e desligue os providers.

```go
ctx, span := otelscope.NewTracerProvider(tel.tp).Tracer("example").Start(context.Background(), "GET /demo/"+sess.name)
ctx, cancel := context.WithCancel(ctx)
for _, load := range sess.loads {
	wg.Add(1)
	go load(ctx, wg.Done)
}
r, err := s.Run(context.Background(), sess.recipe)
cancel()
wg.Wait()
span.End()
```

As janelas são curtas e algumas cargas dividem a sessão, então alguns limiares mudam na sessão deles pela configuração pública (ADR-0013):

| Sessão | Limiar | Padrão | Demonstração |
|---|---|---|---|
| alloc | `cpu.gc_share` | 0,25 | 0,20 |
| heap-churn | `mem.readall_min_bytes` | 32 MiB | 8 MiB |
| heap-churn | `mem.concat_min_objects` | 100000 | 10000 |
| heap-churn | `mem.churn_share` | 0,10 | 0,05 |
| heap-leak | `mem.leak_min_growth_bytes` | 8 MiB | 1 MiB |
| heap-leak | `mem.escape_min_objects` | 1000000 | 100000 |
| goroutine-conc | `conc.stuck_min_minutes` | 1 | 0 |
| trace | `conc.parallel_min_util` | 0,30 | 0,40 |

`cpu.gc_share` é menor porque a fatia de GC da sessão alloc mediu de 0,26 a 0,31, perto do padrão. `mem.churn_share` é menor porque as
cargas de read_all e string_concat da mesma sessão contam no total da janela: a fatia do site de churn mediu de 0,069 a 0,116 (RFC-0017 §10.1).
Nessa sessão as cargas param 100 ms antes do fim da janela: uma fatia alocada durante o GC do segundo retrato do heap conta como em uso, e
com as cargas rodando a fração retida do site chegou a 0,17 contra `mem.churn_retained_ratio` 0,05, que fica no padrão.
`conc.parallel_min_util` é maior porque a carga de GC da mesma sessão conta no uso dos processadores: o uso mediu de 0,27 a 0,30. Com
`conc.stuck_min_minutes` em 0, `conc.deadlock` prova só a forma do problema (RFC-0006 §10.1). `cpu.gc_pressure`, `rt.gc_latency` e
`conc.thread_creation` são do processo inteiro e não têm linha, e `rt.sched_latency` aponta a função do programa
que mais esperou por processador, e o teste não compara a linha.

## Ler o relatório

`-record` roda só a sessão cpu-hot, não envia telemetria e grava o relatório dela em `output/report.json`. Os 22 códigos são provados pelo
teste do exemplo (`TestDemoCodes` em `demo_test.go`), não por este arquivo. Os achados da sessão gravada:

<!-- verify expect="cpu\.busy_loop" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

## Executar

Cada achado imprime o seu código, a sua função e o seu arquivo e linha, depois da telemetria da sua sessão, que vai para a saída padrão
como linhas JSON. A execução leva cerca de 20 segundos:

```sh
./otel-demo
```

Para enviar a telemetria à stack local de `examples/dashboards`, cujo coletor escuta em `127.0.0.1:4318`:

```sh
docker compose -f ../dashboards/compose.yaml up -d
./otel-demo -otlp 127.0.0.1:4318
docker compose -f ../dashboards/compose.yaml down -v
```

Com `-otlp`, a saída guarda só os achados. Se uma exportação falha, os achados ainda são impressos, o erro vai para a saída de erro e o
código de saída é 1, como em `examples/otel`.

O teste do exemplo roda as onze sessões uma vez e confere os 22 códigos nas linhas marcadas e que nenhuma goroutine sobrevive à sua sessão:

```sh
go test -race -timeout 30s ./...
```

## Saída esperada

As últimas linhas da saída do terminal são os achados, um por linha, na ordem das sessões: `<código> main.<função>
demo_<área>.go:<linha>`, ou `<código> (process)` para os três códigos do processo inteiro. Cada um dos 22 códigos do catálogo aparece pelo
menos uma vez.

## Regenerar

A saída do exemplo é gravada com `tools/examples/record.sh otel-demo` (ou `make examples-record EXAMPLE=otel-demo`). A gravação roda o
exemplo com `-record output`, que roda a sessão cpu-hot e grava `output/report.json`, e depois roda os comandos deste README em
`output/commands.txt`. A saída gravada é um retrato de uma execução.
