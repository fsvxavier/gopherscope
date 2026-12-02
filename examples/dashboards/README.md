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

Send the demonstration of `examples/otel-demo`, which runs the 22 finding codes, to the collector:

<!-- verify expect="" -->
```sh
bin/examples/otel-demo -otlp 127.0.0.1:4318
```

The example `examples/otel` sends a single CPU session with the same `-otlp` flag. Both commands run against the stack above.

## Live test (for maintainers)

This section is for the live test of the repository, not for using the stack. `make live-dashboards` builds the test programs, starts a
separate stack with the Compose project `gs-f5-008-live`, keeps a synthetic feed running,
runs the tests against the backends, and removes the stack. It needs Docker and `make examples`. Without Docker, the tests skip with the
reason; with `LIVE_REQUIRED=1`, the target fails instead.

The live stack publishes the same fixed ports as the stack you started by hand, so stop that stack first with `docker compose -f examples/dashboards/compose.yaml down -v`, the command of *Start the stack*. If it is still running, the target fails with `Bind for 127.0.0.1:9090 failed: port is already allocated`.

<!-- verify expect="" -->
```sh
make live-dashboards
```

Ctrl-C and SIGTERM run the trap of the recipe, which stops the feed and removes the stack. Only a kill -9 leaves the stack on the host. In
that case, remove it with:

```sh
docker compose -p gs-f5-008-live -f examples/dashboards/compose.yaml down -v
```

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

The live test of BE-F5-008 checks the names in the table below, but it does not confirm the label match of `derivedFields`. Before you
rely on the jump from a log record to its trace in your Grafana, open one finding and confirm that the link opens the trace.

## Names by backend

These are the names that the backends show. They were checked against their output by the live tests T9 to T14 on 2026-12-01 (RFC-0017
§4.2 and §10.1).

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

- The stack is local. Its ports are fixed (3000, 3100, 3200, 4317, 4318 and 9090), so two stacks on the same host collide, and `make live-dashboards` collides with the stack you started by hand.
- Loki takes 20 to 100 seconds to become ready on WSL2, and `up --wait` does not wait for it.
- The collector flushes the span metrics every 15 seconds, not every 60 seconds (the default of the connector). The rate panels need two
  samples in their window, and with a 60-second flush the window almost never had two.
- The span metrics come from the collector, not from the application.
- The stack has no TLS and no authentication.
- The panel titles stay in English in all three READMEs.
