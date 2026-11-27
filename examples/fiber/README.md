# fiber

A small fiber v3 service with the GopherScope mounted under `/debug/gopherscope` through the fiber adapter, behind a real authorizer.

## What it shows

The API served under a public prefix on fiber v3 through the adapter `adapters/fiber` (RFC-0009 §4.1, §5 R5, ADR-0002). `gsfiber.Mount` registers
the prefix and its `/*` wildcard on the fiber router, and hands the requests to the handler of the Scope through `adaptor.HTTPHandler`; the
handler strips the prefix, and the links of the page and the `Location` headers carry it. The bare prefix redirects to the prefix with a
slash. fiber is a dependency of this example module and of the adapter only, not of the library (ADR-0002). Without `-token` the server
answers only `127.0.0.1`; with `-token` it requires the bearer token (RFC-0016 §5 R3, ADR-0011). No problem is planted here: the example
shows the mount, so its report has no finding.

## Integrate in 3 steps

The integration is three calls, written out in `newService` in `main.go`:

1. Create the `Scope` with `gopherscope.New`. It keeps the sessions, and `WithAuthorizer` decides who may call the API. Without an
   authorizer every request is refused.
2. Mount the API under a prefix of your fiber app with `gsfiber.Mount`. The prefix is the one the Scope serves, and the adapter
   registers the prefix and its wildcard for you.
3. Open the page at `/debug/gopherscope/`. The home page lists the recipes and has the form that starts a session.

```go
s, err := gopherscope.New(gopherscope.WithAuthorizer(authorize))
gsfiber.Mount(app, "/debug/gopherscope", s)
// open http://127.0.0.1:8080/debug/gopherscope/ in a browser
```

## Read the report

This example plants no problem, so its own report has no finding. To show what a finding looks like, this is a real one from the
recorded report of `problem-cpu-busy-loop` (`../problem-cpu-busy-loop/output/report.json`):

<!-- verify expect="cpu\.busy_loop" -->
```sh
grep '"code"' ../problem-cpu-busy-loop/output/report.json
```

A finding has four parts that a junior developer can act on:

- **Title:** `Busy loop with no blocking uses 100% of the CPU`. It names the problem in one line.
- **Where:** `location` gives the function `main.Spin`, the file `main.go` and the line 29. Start there.
- **Evidence:** `core_fraction` is 0.995 against the threshold 0.9 over a 2 s window, so the function held almost a whole core during
  the window. The number is measured; the page only rounds it for display.
- **Fix:** `Replace the busy wait with a blocking channel, sync.Cond or time.Ticker, and respect the context.` The `why` field says what
  the spin costs: one core is lost per goroutine in this state.

## Run

<!-- verify expect="listening on 127\.0\.0\.1:[0-9]+" -->
```sh
./fiber -record "$(mktemp -d)"
```

<!-- verify expect="listening on 127\.0\.0\.1:[0-9]+" -->
```sh
timeout 2 ./fiber -addr 127.0.0.1:0 || [ $? -eq 124 ]
```

The collection through the API, as a client does it: start the server, POST `/sessions`, GET the session until it is `done`, and open
its report page.

<!-- verify expect="(?s)session [0-9a-f]{32} done.*report page: 200" -->
```sh
log=$(mktemp); ./fiber -addr 127.0.0.1:0 >"$log" 2>&1 &
pid=$!; trap 'kill $pid' EXIT
for i in $(seq 1 50); do grep -q '^listening on' "$log" && break; sleep 0.1; done
base="http://$(sed -n 's/^listening on //p' "$log")/debug/gopherscope"
# 1. POST /sessions starts the session and answers 202 with its id
id=$(curl -s -X POST -H 'Content-Type: application/json' -d '{"recipe":"cpu-high","window":"2s"}' "$base/sessions" | sed 's/.*"id":"\([0-9a-f]*\)".*/\1/')
# 2. GET /sessions/{id} until the state is done
for i in $(seq 1 100); do curl -s "$base/sessions/$id" | grep -q '"state":"done"' && break; sleep 0.2; done
echo "session $id done"
# 3. the report page of the session opens
curl -s -o /dev/null -w 'report page: %{http_code}\n' -H 'Accept: text/html' "$base/sessions/$id/report"
```

## Expected output

`-record` prints `listening on 127.0.0.1:<port>`, runs one session over HTTP and writes `report.json` and `report.html` into the
directory given; the commands of this README write into a temporary directory, so `output/` changes only by `make examples-record`. The
output of each command is in `output/commands.txt`. Without `-record` the server prints the same first line and serves
until it is stopped; `timeout` stops it after 2 seconds, and the second command accepts that as exit status 124. The API block prints
`session <id> done` and `report page: 200`.

## Next to the pprof middleware

fiber has a middleware, `github.com/gofiber/fiber/v3/middleware/pprof`, that serves the raw Go profiles over HTTP under
`/debug/pprof`. GopherScope does not need it: it reads the profiles inside the process and serves the analysis, with the location and the
evidence of each finding, under `/debug/gopherscope`. The two can run side by side. The pprof middleware gives the raw data to whoever
reads it with `go tool pprof`; GopherScope gives the reading. This example does not mount the pprof middleware.

The adapter `adapters/fiber` hands the requests to the handler of the Scope through `adaptor.HTTPHandler`, because the core is a
`net/http` handler (ADR-0002). `net/http` stays inside the adapter and in the type of the authorizer. The client that this example uses to
call its own API is the fiber client.

## Regenerate

```sh
make examples-record EXAMPLE=fiber
```
