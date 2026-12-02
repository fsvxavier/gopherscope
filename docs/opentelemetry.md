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
| gauge | `gopherscope.finding.evidence.duration` | `s` | `gopherscope.finding.code`, `gopherscope.evidence.metric`, `gopherscope.evidence.role` |
| gauge | `gopherscope.finding.evidence.size` | `By` | `gopherscope.finding.code`, `gopherscope.evidence.metric`, `gopherscope.evidence.role` |
| gauge | `gopherscope.finding.evidence.count` | `{item}` | `gopherscope.finding.code`, `gopherscope.evidence.metric`, `gopherscope.evidence.role` |
| gauge | `gopherscope.finding.evidence.ratio` | `1` | `gopherscope.finding.code`, `gopherscope.evidence.metric`, `gopherscope.evidence.role` |
| log | `gopherscope.finding` | event | `gopherscope.finding.code`, `gopherscope.finding.severity`, `gopherscope.finding.confidence`, `gopherscope.session.id`, `gopherscope.finding.profile`, `gopherscope.finding.attribution`, `code.function.name`, `code.file.path`, `code.line.number`, `gopherscope.finding.exemplar.trace_id` (only when the first exemplar is a `trace_id`) |

The log row also has `gopherscope.finding.exemplar.trace_id`, which RFC-0017 §5 R6 adds: it is written only when the first exemplar of the problem is labelled `trace_id`, and it is never a metric attribute.

The four evidence gauges (`gopherscope.finding.evidence.*`, one per unit of DER-01 §1 item 3) record, at the end of a session, the value of the evidence of each problem and, when the detector sets it, its threshold. Each point carries `gopherscope.finding.code`, `gopherscope.evidence.metric` and `gopherscope.evidence.role` (`value` or `threshold`). The pairs (code, metric) are a closed list in `integrations/otel/evidence_names.go`, written by hand and checked by a test in `internal/archtest` against the detectors; a pair outside the list records nothing, and so does a unit that differs from the list's. Each pair gives one value per session, from the first problem in report order. A duration is in seconds: nanoseconds divided by 10⁹, without rounding.

RFC-0014 §3 lists `gopherscope.detectors.count` on the analysis span, but the module does not emit it: the event does not carry the detector count (RFC-0014 §4.1), and the module does not invent it (`integrations/otel/traces.go`). This is a recorded difference, not a missing name in the catalog.

The `code.*` attributes follow the OpenTelemetry semantic conventions (version 1.47.0 of the semantic module, PRJ-12 V20). The module writes the keys as text, without importing the semantic package.

## When each signal fires

- Session start: opens the `gopherscope.session` span.
- End of each step: a child span `gopherscope.collect` or `gopherscope.analyze`, with start and end.
- End of the session: closes the span, adds to `gopherscope.sessions`, and records `gopherscope.session.duration`; adds to `gopherscope.findings` one per problem and emits one `gopherscope.finding` per problem.
- End of the session with a report: records the evidence gauges, one point per pair of the closed list (see above).
- Request denied by authorization: adds to `gopherscope.denied` with the reason.

## Link from a finding to a trace

The counter `gopherscope.findings` points each problem to a trace when there is one to point to. The module picks the context of each count in this order (RFC-0017 §5 R5):

1. the request trace, when the first exemplar of the problem is labelled `trace_id` and its value is a valid trace id (32 hexadecimal digits, not all zeros); a value that does not parse falls through to the next rule, without an error;
2. the session span, when it is sampled;
3. the base context, with no exemplar.

The session counter and the session duration use rules 2 and 3 only. The SDK keeps an exemplar only from a sampled context, which is its default exemplar filter. The exemplar carries the `trace_id` and no `span_id`, because the module does not have the span of the request. The application can set another exemplar filter in the SDK; the module does not change it.

The dashboards that read these links, and the local stack that runs them, are in [`examples/dashboards`](../examples/dashboards/README.md).

## What is not done

- Exporting profiles through the OpenTelemetry profiles signal. The signal is in alpha (PRJ-12 V16) and depends on the trigger of ADR-0016; profiles keep leaving through the `profiles/{kind}` route.
- SDK, exporter, collector, and backend configuration: these belong to the application.
- Propagation of trace context in the application's requests: the integration only labels the goroutines of the span that the application opened.
- The `slog` records of the core (RFC-0012 §8) stay as they are.
