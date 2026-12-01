# dashboards

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

This folder runs a local stack (OpenTelemetry Collector, Prometheus, Loki, Tempo and Grafana) that receives the telemetry of the examples
and shows it in six dashboards. The stack also links a finding to its trace and to its log record (RFC-0017).

## Local use only

This stack is for local use only. Every port is bound to `127.0.0.1`, there is no credential, and Grafana lets anonymous users view
the dashboards. Do not publish these ports, and do not run this file on a shared host as it is.

## Start the stack

Run these commands from the repository root. They need Docker with the Compose plugin.

```sh
docker compose -f examples/dashboards/compose.yaml up -d --wait
until curl -fsS http://127.0.0.1:3100/ready >/dev/null 2>&1; do sleep 2; done
```

`--wait` does not wait for Loki, because Loki has no healthcheck. On WSL2, Loki answers `/ready` only after 20 to 100 seconds (measured
in BE-F5-003), so the loop waits for it before you send telemetry. Press Ctrl-C to stop the loop.

Grafana is at http://127.0.0.1:3000, and the dashboards are in the GopherScope folder.

To stop the stack and remove its volumes:

```sh
docker compose -f examples/dashboards/compose.yaml down -v
```

## Send telemetry

Build the example binaries from the repository root. They go to `bin/examples/`:

```sh
make examples
```

Send one CPU session from `examples/otel`, and then the demonstration of `examples/otel-demo`, which covers the 22 finding codes, to the
collector:

<!-- verify expect="" -->
```sh
bin/examples/otel -otlp 127.0.0.1:4318
```

<!-- verify expect="" -->
```sh
bin/examples/otel-demo -otlp 127.0.0.1:4318
```

Both commands exit with 0 against the running stack (RFC-0017 T13 and T14).

## Import into another Grafana

1. Import the six JSON files of the `dashboards/` folder with the import screen of your Grafana.
2. Each dashboard reads three data sources through the variables `DS_PROMETHEUS`, `DS_LOKI` and `DS_TEMPO`. After the import, choose
   your Prometheus, Loki and Tempo data sources in those variables.
3. Configure the links between the signals in the data sources. They are not in the dashboard JSON, so the import does not carry them.
   The block below shows the keys of this stack's provisioning (`grafana/provisioning/datasources/datasources.yaml`). Replace the UIDs
   with the UIDs of your data sources. In the provisioning file, the value of `url` is written `$${__value.raw}`, because `$$` is the
   escape for `$` in provisioning files.

```yaml
datasources:
  - name: Prometheus
    type: prometheus
    jsonData:
      exemplarTraceIdDestinations:
        - datasourceUid: tempo
          name: trace_id
  - name: Loki
    type: loki
    jsonData:
      derivedFields:
        - datasourceUid: tempo
          matcherType: label
          matcherRegex: trace_id
          name: trace_id
          url: '$${__value.raw}'
  - name: Tempo
    type: tempo
    jsonData:
      tracesToLogsV2:
        datasourceUid: loki
        filterByTraceID: true
        filterBySpanID: false
```

## From a finding to a trace

- Prometheus: the counter `gopherscope_findings_total` carries an exemplar with the `trace_id` of the request that produced the
  finding. The `exemplarTraceIdDestinations` key of the Prometheus data source turns that value into a link to Tempo.
- Loki: the log record of the finding carries `gopherscope_finding_exemplar_trace_id` and `trace_id` as structured metadata. The
  `derivedFields` key of the Loki data source matches the `trace_id` label and links it to Tempo.
- Tempo: the `tracesToLogsV2` key of the Tempo data source links a trace to the logs with the same trace ID.

The jump from the log record to the trace depends on the label match of `derivedFields`, and BE-F5-008 is the task that checks it
against the live stack. Before you rely on it in your Grafana, open one finding and confirm that the link opens the trace.

## Names by backend

These are the names that the backends show, checked against their output in BE-F5-008 (RFC-0017 §10.1, 2026-12-01).

| Backend | Name | What it is |
|---|---|---|
| Prometheus | `gopherscope_sessions_total` | counter of sessions |
| Prometheus | `gopherscope_session_duration_seconds_bucket`, `_sum`, `_count` | histogram of the session duration |
| Prometheus | `gopherscope_findings_total` | counter of findings, with the label `gopherscope_finding_code` |
| Prometheus | `gopherscope_denied_total` | counter of denied requests, with the label `gopherscope_denied_reason` |
| Prometheus | `gopherscope_finding_evidence_duration_seconds`, `_size_bytes`, `_count`, `_ratio` | evidence of each finding, with the labels `gopherscope_evidence_metric` and `gopherscope_evidence_role` |
| Prometheus | `traces_span_metrics_duration_seconds_bucket`, `traces_span_metrics_calls_total` | span metrics of the collector, with the label `span_name` |
| Prometheus | `job` | the `service.name` of the resource; `unknown_service:otel` for `examples/otel` and `otel-demo` for the demonstration |
| Loki | `service_name` | index label with the service name |
| Loki | `gopherscope_finding_code`, `gopherscope_session_id`, `trace_id`, `span_id`, `gopherscope_finding_exemplar_trace_id` | structured metadata of the log records |
| Tempo | `{ name = "gopherscope.collect" && span.gopherscope.step.skipped != nil }` | TraceQL query for the collect span with a skipped step |

## Limits

- The stack is local. Its ports are fixed (3000, 3100, 3200, 4317, 4318 and 9090), so two stacks on the same host collide.
- Loki takes 20 to 100 seconds to become ready on WSL2, and `up --wait` does not wait for it.
- The rate panels need at least two samples in their window, so they can stay empty during the first minutes after the first telemetry.
- The span metrics come from the collector, not from the application.
- The stack has no TLS and no authentication.
- The panel titles stay in English in all three READMEs.
