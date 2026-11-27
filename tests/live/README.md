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

## Layout

- `pkg/ctr`: the harness. `Main` starts Postgres and the slow server once per package and terminates them at the end; `decide` is the
  pure rule of skip and failure (`decide_test.go` covers its table).
- `pkg/pgdb`: the only file that imports the Postgres driver (`github.com/jackc/pgx/v5/stdlib`). It returns `DB`, an alias of `*sql.DB`.
- `slowsrv/`: the slow server. `?delay=<duration>` sets the answer time, capped at 10 s. `Dockerfile` builds it in two stages.
- `*_live_test.go` (tag `live`): T1 to T5. `idle_live_test.go` ignores the leftovers of the other samples, so the tests do not depend on their order.

## Limits

- The containers start in `TestMain`, outside the `-timeout 30s` alarm, which starts with `m.Run`. The collection windows are 2 s each.
- Ryuk (`testcontainers/ryuk:0.14.0`) is the reaper of testcontainers-go. The harness terminates its containers itself; Ryuk is the
  fallback.
- The slow server accepts any client that reaches its mapped port. The host port is bound to `127.0.0.1`.
