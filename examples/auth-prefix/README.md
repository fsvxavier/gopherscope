# auth-prefix

A `net/http` service whose GopherScope is published behind a reverse proxy under `/svc/gs`, with a bearer token in front of it.

## What it shows

Two things a service must get right before it exposes the GopherScope (ADR-0011, RFC-0009 §5 R3, RFC-0016 §7):

- **Authorization.** The API refuses a request without the token with `403 unauthorized`, and serves one with it. Without `-token` it serves only `127.0.0.1`, and `serve` refuses to start on any other public address without a token.
- **Prefix behind a proxy.** The GopherScope listens on an internal address under `/internal/gs`, and a reverse proxy publishes it under `/svc/gs`. The proxy sets `X-Forwarded-Prefix: /svc/gs`, and the API reads it only because `WithTrustProxy` is set on that handler. The `Location` of `POST /sessions` then carries `/svc/gs`, so a client behind the proxy follows it. Without `WithTrustProxy` the header is ignored and the `Location` is relative: it still resolves from the public page, but it no longer names the prefix.

The API has no `HandlerAt` here. `HandlerAt` makes its mount the base path, and the forwarded prefix would never be read. The internal prefix is stripped with `http.StripPrefix` instead.

## Integrate in 3 steps

The integration is three calls, written out in `newBackend` and `newProxy` in `main.go`:

1. Create the `Scope` with `gopherscope.New`, with `WithAuthorizer` and, only behind a proxy that sets the header itself, `WithTrustProxy`. Without an authorizer every request is refused.
2. Serve `s.Handler()` under the internal prefix with `http.StripPrefix`, and put a reverse proxy in front of it that strips the public prefix, sets `X-Forwarded-Prefix` (overwriting any value the client sent) and forwards the `Authorization` header.
3. Open the page at `/svc/gs/` through the proxy. Its home page lists the recipes and has the form that starts a session.

```go
s, err := gopherscope.New(gopherscope.WithAuthorizer(authorize), gopherscope.WithTrustProxy())
mux.Handle("/internal/gs/", http.StripPrefix("/internal/gs", s.Handler()))
// the proxy publishes it: /svc/gs/... -> /internal/gs/..., with X-Forwarded-Prefix: /svc/gs
```

## Read the report

This example plants no problem, so its own report has no finding. To show what a finding looks like, this is a real one from the recorded report of `problem-cpu-busy-loop` (`../problem-cpu-busy-loop/output/report.json`):

<!-- verify expect="cpu\.busy_loop" -->
```sh
grep '"code"' ../problem-cpu-busy-loop/output/report.json
```

A finding has four parts that a junior developer can act on:

- **Title:** `Busy loop with no blocking uses 100% of the CPU`. It names the problem in one line.
- **Where:** `location` gives the function `main.Spin`, the file `main.go` and the line 29. Start there.
- **Evidence:** `core_fraction` is 0.995 against the threshold 0.9 over a 2 s window, so the function held almost a whole core during the window. The number is measured; the page only rounds it for display.
- **Fix:** `Replace the busy wait with a blocking channel, sync.Cond or time.Ticker, and respect the context.` The `why` field says what the spin costs: one core is lost per goroutine in this state.

## Run

Without a token, the public address must be loopback. `timeout` stops the server after 2 seconds, and the command accepts that as exit status 124. The first line is the public proxy and the second is the internal listener:

<!-- verify expect="(?s)listening on 127\.0\.0\.1:[0-9]+.*internal on 127\.0\.0\.1:[0-9]+" -->
```sh
timeout 2 ./auth-prefix -addr 127.0.0.1:0 || [ $? -eq 124 ]
```

With a token, the server refuses a request without it and serves one that sends it. The token is generated for each run, so the commands never print it:

<!-- verify expect="(?s)without token: 403.*with token: 200" -->
```sh
tok=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
log=$(mktemp); ./auth-prefix -addr 127.0.0.1:0 -token "$tok" >"$log" 2>&1 &
pid=$!; trap 'kill $pid' EXIT
for i in $(seq 1 50); do grep -q '^listening on' "$log" && break; sleep 0.1; done
base="http://$(sed -n 's/^listening on //p' "$log")/svc/gs"
curl -s -o /dev/null -w 'without token: %{http_code}\n' "$base/"
curl -s -o /dev/null -w 'with token: %{http_code}\n' -H "Authorization: Bearer $tok" "$base/"
```

The collection through the proxy, as a client does it: start the server, POST `/sessions`, GET the session until it is `done`, and open its report page. Every request carries the token and goes through `/svc/gs`:

<!-- verify expect="(?s)session [0-9a-f]{32} done.*report page: 200" -->
```sh
tok=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
log=$(mktemp); ./auth-prefix -addr 127.0.0.1:0 -token "$tok" >"$log" 2>&1 &
pid=$!; trap 'kill $pid' EXIT
for i in $(seq 1 50); do grep -q '^listening on' "$log" && break; sleep 0.1; done
base="http://$(sed -n 's/^listening on //p' "$log")/svc/gs"
auth="Authorization: Bearer $tok"
# 1. POST /sessions starts the session and answers 202 with its id
id=$(curl -s -X POST -H "$auth" -H 'Content-Type: application/json' -d '{"recipe":"cpu-high","window":"2s"}' "$base/sessions" | sed 's/.*"id":"\([0-9a-f]*\)".*/\1/')
# 2. GET /sessions/{id} until the state is done
for i in $(seq 1 100); do curl -s -H "$auth" "$base/sessions/$id" | grep -q '"state":"done"' && break; sleep 0.2; done
echo "session $id done"
# 3. the report page of the session opens through the proxy
curl -s -o /dev/null -w 'report page: %{http_code}\n' -H "$auth" -H 'Accept: text/html' "$base/sessions/$id/report"
```

## Expected output

`auth-prefix -addr 127.0.0.1:0` prints `listening on 127.0.0.1:<port>` and `internal on 127.0.0.1:<port>`, then serves until it is stopped. `-record <dir>` runs one session through the proxy with a random token, and writes `report.json` and `report.html` into `<dir>`; the token is never printed.

The token blocks print `without token: 403` and `with token: 200`. The collection block prints `session <id> done` and `report page: 200`.

The real output of every verified block is in `output/commands.txt`. The report of the recorded run is in `output/report.json` and `output/report.html`. The report page links resolve through `/svc/gs`, and the test `TestLinksBehindProxy` checks them.

The commands of this README write nothing into the example directory, so `output/` changes only by `make examples-record`.

## Regenerate

```sh
make examples-record EXAMPLE=auth-prefix
```
