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

`make live-dashboards` runs, in order: `cmd/down` removes any stack left by an earlier run (counters of an old run in Prometheus
would change what the feed waits for, RFC-0017 §10.1 2026-12-01); `go test ./pkg/stack/` proves that a `stack.Up` that fails leaves no container (`make live` runs neither it nor `./dashboards`, because both need or share this stack); `cmd/up` starts the stack of `examples/dashboards/compose.yaml`
(project `gs-f5-008-live`, with the module `compose`), waits until Loki answers `/ready`, and runs `bin/examples/otel` and
`bin/examples/otel-demo` with `-otlp 127.0.0.1:4318`; `cmd/feed` starts in the background and sends the synthetic feed of `dashboards/feed`
(one round every 5 s: a done session with the 22 codes, a session with a skipped step, a failed session and the three refusals) until it
is stopped. `cmd/feed` creates the ready file when Prometheus holds the sessions and the refusals, the collector has flushed the span
metrics twice and the rate expressions of O4 and O8 have points. Then `go test -race -timeout 30s ./dashboards/...` reads the backends
only, each test repeating its query until a deadline of 20 s, and a `trap` of the make recipe stops the feed (SIGTERM) and runs `cmd/down`
whatever the result. The feed keeps sending while the tests run, so no test depends on an activity having happened inside the window of
a rate at the instant of the query. The start of the stack and the wait for the ready file do not count against `-timeout 30s`.

Without a stack (`go test -tags=live ./dashboards/...` by hand, or Docker missing), the tests skip with the reason. With
`LIVE_REQUIRED=1` they fail. `cmd/up` exits 0 when the stack is ready, 2 when Docker is missing and `LIVE_REQUIRED` is not set (the tests
then skip), and 1 when the stack or a command fails (the make target still runs `cmd/down`).

Two decisions of this run are recorded in RFC-0017 §10.1 (2026-12-01): the Ryuk of testcontainers is disabled only for `cmd/up` and
`cmd/down` (with it, the reaper removes the stack when `cmd/up` exits), and the project has the fixed name `gs-f5-008-live`.

**Limit: a kill of make leaves the stack.** Ctrl-C (SIGINT) and SIGTERM run the `trap` of the recipe, which stops the feed and runs
`cmd/down`; SIGKILL does not. The next `make live-dashboards` removes what was left; by hand:
`cd tests/live && TESTCONTAINERS_RYUK_DISABLED=true go run ./dashboards/cmd/down`, or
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
- `dashboards/feed`: the continuous synthetic telemetry (RFC-0017 T9) through `otelscope.Observer` and the OTLP/HTTP exporters, with the
  gates of readiness; `feed_test.go` checks its tables and one round without Docker.
- `dashboards/panels.go` (no tag) and `panels_test.go`: the helpers of T11 (targets, frames, the panels that need a value), unit-tested
  without Docker.
- `dashboards/cmd/up`, `dashboards/cmd/feed` and `dashboards/cmd/down`: start the stack, keep the feed running and remove the stack for
  `make live-dashboards`.
- `dashboards/*_live_test.go` (tag `live`): T9, T10, T11, T12, T13 and T14, which only read the backends.

## Limits

- The containers of `pkg/ctr` start in `TestMain`, outside the `-timeout 30s` alarm, which starts with `m.Run`. The collection windows are 2 s each.
- The stack of the dashboards does not start in a test: `make live-dashboards` starts it, so `go test` never waits for Loki (about 35 s
  to 100 s). The start, the feed and the wait for the ready file together took about 3 min in the measured runs (RFC-0017 §10.1 2026-12-01), outside the `-timeout 30s` of `go test`. The ports 3000, 3100, 3200, 4318 and 9090 are fixed on `127.0.0.1`: two runs at the same time on one host collide.
- Ryuk (`testcontainers/ryuk:0.14.0`) is the reaper of testcontainers-go. The harness terminates its containers itself; Ryuk is the
  fallback.
- The slow server accepts any client that reaches its mapped port. The host port is bound to `127.0.0.1`.
