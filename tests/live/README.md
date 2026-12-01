# tests/live

Live tests of RFC-0007 §9 (T1 to T5) against real servers in Docker: Postgres `postgres:18.7-alpine` for the database samples
(`sqlpool`, `nplus`) and a slow HTTP server built from `slowsrv/` for the HTTP samples (`slowhttp`, `httppool`). ADR-0022 decides the
scope and the module; this file says how to run it.

This is a satellite module with its own `go.mod` (`replace github.com/fsvxavier/gopherscope => ../../`). The root module does not
import it and keeps only the standard library and the two dependencies of PRJ-05 §3.

## Run

```bash
make live                                  # from the repository root: pulls the images, builds slowsrv, runs the tests
LIVE_REQUIRED=1 make live                  # fails instead of skipping when Docker is not there (the CI job runs this way)
```

Without Docker, each live test skips with `Docker indisponível: <reason>` and `make live` lists the skipped tests.

### Dashboards (RFC-0017 §9 T9 to T14)

```bash
make live-dashboards                       # from the repository root: needs make examples (it runs it first)
LIVE_REQUIRED=1 make live-dashboards       # fails instead of skipping when Docker is not there
```

`make live-dashboards` runs, in order: `cmd/up` starts the stack of `examples/dashboards/compose.yaml` (project `gs-f5-008-live`, with
the module `compose`), waits until Loki answers `/ready`, runs `bin/examples/otel` and `bin/examples/otel-demo` with `-otlp
127.0.0.1:4318`, and sends the synthetic feed of `dashboards/feed` (two batches, because the rates of O4 and O8 need two samples and the
the feed sends three batches, each exported before the next one, and waits in Prometheus and in the rate panels before it ends; the span
metrics come from the collector, which flushes about once a minute). Then `go test -race -timeout 30s ./dashboards/...` reads the backends
only, and `cmd/down` removes the stack, with its volumes, whatever the result of the tests. The commands and the feed run before the tests, so each test
package stays under the `-timeout 30s` alarm; the start of the stack does not count against it.

Without a stack (`go test -tags=live ./dashboards/...` by hand, or Docker missing), the tests skip with the reason. With
`LIVE_REQUIRED=1` they fail. `cmd/up` exits 0 when the stack is ready, 2 when Docker is missing and `LIVE_REQUIRED` is not set (the tests
then skip), and 1 when the stack or a command fails (the make target still runs `cmd/down`).

Two decisions of this run are recorded in RFC-0017 §10.1 (2026-12-01): the Ryuk of testcontainers is disabled only for `cmd/up` and
`cmd/down` (with it, the reaper removes the stack when `cmd/up` exits), and the project has the fixed name `gs-f5-008-live`.

**Limit: Ctrl-C does not run `cmd/down`.** Interrupting `make live-dashboards` can leave the stack on the host. Remove it with
`cd tests/live && TESTCONTAINERS_RYUK_DISABLED=true go run ./dashboards/cmd/down`, or with
`docker compose -p gs-f5-008-live -f examples/dashboards/compose.yaml down -v`.

`pkg/stack` is the only package that imports the `compose` module and the only one that calls the HTTP APIs of the backends (`client.go`).

## Layout

- `pkg/ctr`: the harness. `Main` starts Postgres and the slow server once per package and terminates them at the end; `decide` is the
  pure rule of skip and failure (`decide_test.go` covers its table).
- `pkg/pgdb`: the only file that imports the Postgres driver (`github.com/jackc/pgx/v5/stdlib`). It returns `DB`, an alias of `*sql.DB`.
- `slowsrv/`: the slow server. `?delay=<duration>` sets the answer time, capped at 10 s. `Dockerfile` builds it in two stages.
- `*_live_test.go` (tag `live`): T1 to T5. `idle_live_test.go` ignores the leftovers of the other samples, so the tests do not depend on their order.
- `pkg/stack`: `Up` and `Remove` for the compose project (`compose.StackIdentifier`), and `client.go`: the HTTP client of Prometheus,
  Loki, Tempo and Grafana, on the fixed `127.0.0.1` ports, plus `Poll`, the only wait for ingestion (a repeated query with a deadline).
- `dashboards/feed`: the synthetic telemetry (RFC-0017 T9) through `otelscope.Observer` and the OTLP/HTTP exporters; `feed_test.go` checks
  its tables without Docker.
- `dashboards/panels.go` (no tag) and `panels_test.go`: the helpers of T11 (targets, frames, the panels that need a value), unit-tested
  without Docker.
- `dashboards/cmd/up` and `dashboards/cmd/down`: start and remove the stack for `make live-dashboards`.
- `dashboards/*_live_test.go` (tag `live`): T9, T10, T11, T12, T13 and T14, which only read the backends.

## Limits

- The containers of `pkg/ctr` start in `TestMain`, outside the `-timeout 30s` alarm, which starts with `m.Run`. The collection windows are 2 s each.
- The stack of the dashboards does not start in a test: `make live-dashboards` starts it, so `go test` never waits for Loki (about 35 s
  to 100 s). The start and the feed together took 282 s in the last measured run, outside the `-timeout 30s` of `go test`. The ports 3000, 3100, 3200, 4318 and 9090 are fixed on `127.0.0.1`: two runs at the same time on one host collide.
- Ryuk (`testcontainers/ryuk:0.14.0`) is the reaper of testcontainers-go. The harness terminates its containers itself; Ryuk is the
  fallback.
- The slow server accepts any client that reaches its mapped port. The host port is bound to `127.0.0.1`.
