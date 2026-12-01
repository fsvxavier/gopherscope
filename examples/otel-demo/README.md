# otel-demo

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

The otel-demo example runs the 22 codes of the catalogue with real loads and sends the telemetry of each session to OpenTelemetry, so that
the dashboards of `examples/dashboards` have data to show (RFC-0017 §5 R9). It is the demonstration that `examples/otel` points to; the
integration itself is explained there.

## What it shows

The example runs eleven sessions, one after the other: cpu-hot, cpu-logging, alloc, heap-churn, heap-leak, goroutine-conc, goroutine-leak,
goroutine-io, block, trace and trace-sched. Each session runs under its own request span, with the loads of its area running during the
window. The loads are in the `demo_<area>.go` files, one function per code, copied from the `problem-*` examples or from the samples of
`internal/testprog`, with the marker `// gopherscope:expect <code>` on the line the finding points to. Each load stops when its session
ends, and no goroutine of a load outlives it.

## Integrate in 3 steps

Each session is the integration of `examples/otel`, written in `runDemoSession` in `demo.go`:

1. Build the three providers of the SDK with `newTelemetry` (`main.go`), and wrap the tracer provider with `otelscope.NewTracerProvider`.
2. Create the `Scope` with `gopherscope.WithObserver(otelscope.Observer(...))` and, when the session needs it, `gopherscope.WithThresholds`.
3. Start the loads under the request span, run the recipe of the session with `Scope.Run`, then stop the loads and shut the providers down.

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

The windows are short and some loads share a session, so some thresholds change for their session through the public configuration
(ADR-0013):

| Session | Threshold | Default | Demonstration |
|---|---|---|---|
| alloc | `cpu.gc_share` | 0.25 | 0.20 |
| heap-churn | `mem.readall_min_bytes` | 32 MiB | 8 MiB |
| heap-churn | `mem.concat_min_objects` | 100000 | 10000 |
| heap-churn | `mem.churn_share` | 0.10 | 0.05 |
| heap-leak | `mem.leak_min_growth_bytes` | 8 MiB | 1 MiB |
| heap-leak | `mem.escape_min_objects` | 1000000 | 100000 |
| goroutine-conc | `conc.stuck_min_minutes` | 1 | 0 |
| trace | `conc.parallel_min_util` | 0.30 | 0.40 |

`cpu.gc_share` is lower because the GC share of the alloc session measured 0.26 to 0.31, close to the default. `mem.churn_share` is lower
because the read_all and string_concat loads of the same session count in the total of the window: the share of the churn site measured 0.069
to 0.116 (RFC-0017 §10.1). In that session the loads stop 100 ms before the window ends: a slice allocated during the GC of the second heap snapshot counts
as in use, and with the loads running the retained fraction of the site reached 0.17 against `mem.churn_retained_ratio` 0.05, which stays
at its default. `conc.parallel_min_util` is higher because the GC load of the same session counts in the use of the processors: the use measured
0.27 to 0.30. With `conc.stuck_min_minutes` at 0, `conc.deadlock` proves only the shape of the problem (RFC-0006 §10.1). `cpu.gc_pressure`,
`rt.gc_latency` and `conc.thread_creation` belong to the whole process and have no line, and `rt.sched_latency` points to the function of
the program that waited longest for a processor, and the test does not compare its line.

## Read the report

`-record` runs only the session cpu-hot, sends no telemetry, and writes its report to `output/report.json`. The 22 codes are proved by the
test of the example (`TestDemoCodes` in `demo_test.go`), not by this file. The findings of the recorded session:

<!-- verify expect="cpu\.busy_loop" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

## Run

Each finding prints its code, its function and its file and line, after the telemetry of its session, which goes to the standard output as
JSON lines. The run takes about 20 seconds:

```sh
./otel-demo
```

To send the telemetry to the local stack of `examples/dashboards`, whose collector listens on `127.0.0.1:4318`:

```sh
docker compose -f ../dashboards/compose.yaml up -d
./otel-demo -otlp 127.0.0.1:4318
docker compose -f ../dashboards/compose.yaml down -v
```

With `-otlp` the output keeps only the findings. If an export fails, the findings are still printed, the error goes to the standard error,
and the exit status is 1, as in `examples/otel`.

The test of the example runs the eleven sessions once and checks the 22 codes on their marked lines and that no goroutine outlives its
session:

```sh
go test -race -timeout 30s ./...
```

## Expected output

The last lines of the terminal output are the findings, one per line, in the order of the sessions: `<code> main.<function>
demo_<area>.go:<line>`, or `<code> (process)` for the three codes of the whole process. Each of the 22 codes of the catalogue appears at
least once.

## Regenerate

The output of the example is recorded with `tools/examples/record.sh otel-demo` (or `make examples-record EXAMPLE=otel-demo`). The
recording runs the example with `-record output`, which runs the session cpu-hot and writes `output/report.json`, and then runs the commands
of this README into `output/commands.txt`. The recorded output is a snapshot of one run.
