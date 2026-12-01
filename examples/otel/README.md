# otel

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

The otel example shows the OpenTelemetry integration of GopherScope: one CPU session that sends its spans, its metrics and its log records
to the OpenTelemetry SDK, and a profile whose samples carry the trace of the request that started the loop (ADR-0016, RFC-0014).

## What it shows

`otelscope.Observer` turns the events of a session into a session span, one span per step, the counters of the catalogue and one log record
per finding (RFC-0014 §3, Parte A). `otelscope.NewTracerProvider` writes the `trace_id` and the `span_id` of a sampled request span as pprof
labels on the goroutines that run under it (RFC-0014 §5 R8, Parte B). The analysis reads those labels as exemplars of the finding
(RFC-0014 §5 R10): the `cpu.busy_loop` finding of this example lists the trace of the request `GET /spin`. The SDK and its exporters (stdout and
OTLP/HTTP) belong to this example, not to the module (ADR-0016).

## Integrate in 3 steps

The integration is three calls, written out in `scenario` and `newTelemetry` in `main.go`:

1. Build the three providers of the SDK with their exporters, and wrap the tracer provider with `otelscope.NewTracerProvider`, so that the
   request span labels its goroutines.
2. Create the `Scope` with `gopherscope.WithObserver(otelscope.Observer(...))`, giving it the three providers of the SDK.
3. Run one session with `Scope.Run` under the request span. The report is the same as without the module; the telemetry goes to the
   exporters.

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

## Read the report

The defect of this example is the busy loop `spin` in `main.go`. The report written by `-record` has its finding in `output/report.json`; the
commands below read its `findings` array only.

<!-- verify expect="cpu\.busy_loop" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

The finding names the request whose samples fell in the loop. Its exemplar is the `trace_id` that the request span wrote as a label, a
32-character hexadecimal identifier:

<!-- verify expect="trace_id" -->
```sh
grep -A2 '"exemplars"' output/report.json
```

<!-- verify expect="[0-9a-f]{32}" -->
```sh
grep -A4 '"exemplars"' output/report.json | grep '"value"'
```

## Run

Each finding prints its code, its function and its file and line. The telemetry of the session follows as JSON lines on the same output, one
line per span, per log record and for the metrics of the session:

<!-- verify expect="cpu\.busy_loop main\.spin main\.go:[0-9]+" -->
```sh
./otel
```

<!-- verify expect="gopherscope\.session" -->
```sh
./otel | grep -o '"Name":"gopherscope.session"'
```

## Send by OTLP

`-otlp <host:port>` replaces the standard exporters with OTLP/HTTP exporters without TLS, which send the three signals to the endpoint
given (RFC-0017 §5 R8). The endpoint has no scheme and no path. To send the session to the local stack of `examples/dashboards`, whose
collector listens on `127.0.0.1:4318`:

```sh
docker compose -f ../dashboards/compose.yaml up -d
./otel -otlp 127.0.0.1:4318
docker compose -f ../dashboards/compose.yaml down -v
```

With `-otlp` the output keeps only the findings. `-record` ignores `-otlp`. If an export fails, for example because no collector listens on
the endpoint, the findings are still printed, the export error goes to the standard error, and the exit status is 1. The shutdown waits at
most five seconds for the last batch; a batch that does not leave in time is lost. After the stack starts, Loki can take about 100 seconds
to answer 200 on `/ready`, so wait for it before you look at the logs.

## Demonstration

`-demo` replaces the single session with eleven sessions, one after the other, whose loads produce the 22 codes of the catalogue
(RFC-0017 §5 R9): cpu-hot, cpu-logging, alloc, heap-churn, heap-leak, goroutine-conc, goroutine-leak, goroutine-io, block, trace and
trace-sched. Each session runs under its own request span, its loads stop when it ends, and no goroutine of a load outlives it. The run
takes about 20 seconds. To send it to the local stack:

```sh
./otel -otlp 127.0.0.1:4318 -demo
```

The windows are short and some loads share a session, so some thresholds change for their session through the public configuration
(ADR-0013):

| Session | Threshold | Default | Demonstration |
|---|---|---|---|
| heap-churn | `mem.readall_min_bytes` | 32 MiB | 8 MiB |
| heap-churn | `mem.concat_min_objects` | 100000 | 10000 |
| heap-churn | `mem.churn_share` | 0.10 | 0.05 |
| heap-leak | `mem.leak_min_growth_bytes` | 8 MiB | 1 MiB |
| heap-leak | `mem.escape_min_objects` | 1000000 | 100000 |
| goroutine-conc | `conc.stuck_min_minutes` | 1 | 0 |
| trace | `conc.parallel_min_util` | 0.30 | 0.40 |

`mem.churn_share` is lower because the read_all and string_concat loads of the same session count in the total of the window: the share
of the churn site measured 0.07 to 0.11. `conc.parallel_min_util` is higher because the GC load of the same session counts in the use
of the processors: the use measured 0.27 to 0.30. With `conc.stuck_min_minutes` at 0, `conc.deadlock` proves only the shape of the
problem (RFC-0006 §10.1). `cpu.gc_pressure`, `rt.gc_latency` and `conc.thread_creation` belong to the whole process and have no line, and
`rt.sched_latency` points to the nearest wait of the program, with low confidence.

The test of the demonstration is behind the build tag `demo`, so the default run of the example does not pay for it:

```sh
go test -race -timeout 30s -tags demo -run TestDemo ./...
```

## Expected output

The first lines of the run are the spans of the session, in the order the exporter writes them: the collect step, the analyze step and the
session span, each with the `trace_id` of its session. The request span `GET /spin` comes from the same run and holds the `trace_id` that the
exemplar lists. The next line is the log record of the finding, with `gopherscope.finding` as its event name and the trace of the session
span. The last lines are the metrics and the resource. The last line of the terminal output is the finding:
`cpu.busy_loop main.spin main.go:<line>`, where the line is the one of the loop in `spin`.

## Regenerate

The output of the example is recorded with `tools/examples/record.sh otel` (or `make examples-record EXAMPLE=otel`). The recording runs the
example with `-record output`, which writes `output/report.json` and sends no telemetry, and then runs the commands of this README into
`output/commands.txt`. The recorded output is a snapshot of one run; the exemplar identifiers change on every run.
