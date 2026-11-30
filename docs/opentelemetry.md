# OpenTelemetry integration

[English](opentelemetry.md) · [Português (Brasil)](opentelemetry.pt-BR.md) · [Español](opentelemetry.es-ES.md)

The `integrations/otel` module (package `otelscope`) connects GopherScope to OpenTelemetry in two parts (ADR-0016, RFC-0014):

- **Observer (part A):** `otelscope.Observer` receives the events of each session and turns them into a session span, one span per step (collection and analysis), the counters and histograms of the catalog, and a log record per problem.
- **pprof labels (part B):** `otelscope.NewTracerProvider` writes the `trace_id` and `span_id` of a request span as pprof labels on the goroutines that run under it. The analysis reads those labels and points, for each problem, to the trace of the request that caused it (exemplars).

The module uses only the OpenTelemetry API. The SDK and the exporters stay in the application, not in the module: the example [`examples/otel`](../examples/otel/README.md) is the one that assembles them.

## Installation

```bash
go get github.com/fsvxavier/gopherscope/integrations/otel
```

The module has its own `go.mod`. The instrumentation scope version is `otelscope.ScopeVersion` (`1.0.0` in the v1.0.0 line), and the scope name is `github.com/fsvxavier/gopherscope/integrations/otel`.

## Setup in three steps

1. Create the SDK providers (traces, metrics, and logs) with their exporters.
2. Wrap the trace provider with `otelscope.NewTracerProvider`, so that the request spans label the goroutines.
3. Pass the observer to the `Scope` with `gopherscope.WithObserver`.

The excerpt below is from `examples/otel/main.go` (`TestDocsMatchExamples` checks that it remains in the file):

<!-- example: otel -->
```go
	s, err := gopherscope.New(
		gopherscope.WithLang(lang),
		gopherscope.WithObserver(otelscope.Observer(
			otelscope.WithTracerProvider(tel.tp), otelscope.WithMeterProvider(tel.mp), otelscope.WithLoggerProvider(tel.lp))),
	)
	ctx, span := otelscope.NewTracerProvider(tel.tp).Tracer("example").Start(context.Background(), "GET /spin")
```

Running the example, from the root of the repository:

```bash
make examples
bin/examples/otel
```

The output shows the report and the telemetry that the SDK exports to the standard output (`-lang` chooses the text language, `en-US` by default).

## Options

All checked with `go doc` of the `otelscope` package. Without any option, `otelscope.Observer()` uses the global providers of the OpenTelemetry API (the ones that `otel.SetTracerProvider` and its siblings set).

| Option | Applies to | What it does |
|---|---|---|
| `WithTracerProvider(tp)`, `WithMeterProvider(mp)`, `WithLoggerProvider(lp)` | `Observer` | uses the given provider in place of the global one |
| `WithoutTraces()`, `WithoutMetrics()`, `WithoutLogs()` | `Observer` | turns off that signal; the others stay on |
| `WithMinSeverity(s)` | `Observer` | lowest severity that becomes a log record (default `info`, all); does not change the counters |
| `WithAllSpans()` | `NewTracerProvider` | labels every sampled span, not only the local root of the trace |

## Name catalog

The names the module emits are fixed in `integrations/otel/catalog.go`. The RFC-0014 §9 T7 rubric checks that every emitted name is in the table of §3, which this section copies:

| Signal | Name | Unit | Attributes |
|---|---|---|---|
| span | `gopherscope.session` | internal | `gopherscope.session.id`, `gopherscope.recipe`, `gopherscope.trigger`, `gopherscope.session.state`, `gopherscope.findings.count`, `gopherscope.max_severity` |
| span | `gopherscope.collect` | internal | `gopherscope.profile.kind`, `gopherscope.step.skipped` |
| span | `gopherscope.analyze` | internal | `gopherscope.step.skipped`, when the step is skipped |
| counter | `gopherscope.sessions` | `{session}` | `gopherscope.recipe`, `gopherscope.session.state`, `gopherscope.trigger` |
| histogram | `gopherscope.session.duration` | `s` | `gopherscope.recipe`, `gopherscope.session.state` |
| counter | `gopherscope.findings` | `{finding}` | `gopherscope.finding.code`, `gopherscope.finding.severity`, `gopherscope.finding.confidence` |
| counter | `gopherscope.denied` | `{request}` | `gopherscope.denied.reason` |
| log | `gopherscope.finding` | event | `gopherscope.finding.code`, `gopherscope.finding.severity`, `gopherscope.finding.confidence`, `gopherscope.session.id`, `gopherscope.finding.profile`, `gopherscope.finding.attribution`, `code.function.name`, `code.file.path`, `code.line.number` |

RFC-0014 §3 lists `gopherscope.detectors.count` on the analysis span, but the module does not emit it: the event does not carry the detector count (RFC-0014 §4.1), and the module does not invent it (`integrations/otel/traces.go`). This is a recorded difference, not a missing name in the catalog.

The `code.*` attributes follow the OpenTelemetry semantic conventions (version 1.47.0 of the semantic module, PRJ-12 V20). The module writes the keys as text, without importing the semantic package.

## When each signal fires

- Session start: opens the `gopherscope.session` span.
- End of each step: a child span `gopherscope.collect` or `gopherscope.analyze`, with start and end.
- End of the session: closes the span, adds to `gopherscope.sessions`, and records `gopherscope.session.duration`; adds to `gopherscope.findings` one per problem and emits one `gopherscope.finding` per problem.
- Request denied by authorization: adds to `gopherscope.denied` with the reason.

## What is not done

- Exporting profiles through the OpenTelemetry profiles signal. The signal is in alpha (PRJ-12 V16) and depends on the trigger of ADR-0016; profiles keep leaving through the `profiles/{kind}` route.
- SDK, exporter, collector, and backend configuration: these belong to the application.
- Propagation of trace context in the application's requests: the integration only labels the goroutines of the span that the application opened.
- The `slog` records of the core (RFC-0012 §8) stay as they are.
