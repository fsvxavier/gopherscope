# fiber

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

A small fiber v3 service with the GopherScope mounted under `/debug/gopherscope` through the fiber adapter, behind a real authorizer.

## What it shows

The API served under a public prefix on fiber v3 through the adapter `adapters/fiber` (RFC-0009 §4.1, §5 R5, ADR-0002). `gsfiber.Mount` registers
the prefix and its `/*` wildcard on the fiber router, and hands the requests to the handler of the Scope through `adaptor.HTTPHandler`; the
handler strips the prefix, and the links of the page and the `Location` headers carry it. The bare prefix redirects to the prefix with a
slash. fiber is a dependency of this example module and of the adapter only, not of the library (ADR-0002). Without `-token` the server
answers only `127.0.0.1`; with `-token` it requires the bearer token (RFC-0016 §5 R3, ADR-0011). The route `/slug` plants one problem, `cpu.regex_compile`: it compiles a regular expression on every request, and
`-fixed` serves the corrected route that compiles it once (RFC-0016 §10.1, ADR-0021 items 2 and 3).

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

The route `/slug` of this example plants one problem: it compiles a regular expression on every request. The report written by
`-record` has its finding, from `output/report.json`:

<!-- verify expect="cpu\.regex_compile" -->
```sh
grep '"code"' output/report.json
```

A finding has four parts that a junior developer can act on.

**Title.** The title names the problem: a regular expression compiled while the program runs, and its share of the CPU.

<!-- verify expect="Regex compilation" -->
```sh
grep '"title"' output/report.json
```

**Where.** `location` gives the function `main.compileSlug`, the file `main.go` and the line 100, which is the `regexp.MustCompile`
call of the route. The line in the source is the same one:

<!-- verify expect="main\.compileSlug" -->
```sh
grep -A4 '"location"' output/report.json
```

<!-- verify expect="MustCompile" -->
```sh
sed -n '100p' main.go
```

**Evidence.** `evidence` holds the share of the CPU that the function took in the window of 2 s, and the threshold of the rule,
`cpu.regex_share`, which is 2%. The numbers are the measured ones; the page only rounds them for display.

<!-- verify expect="threshold[^0-9]*0\.02" -->
```sh
grep '"threshold"' output/report.json
```

**Fix.** The fix compiles the expression once, in a package-level variable, and matches with it. `-fixed` serves that version, and
`output-fixed/report.json` has no finding with this code:

<!-- verify expect="(?m)^0$" -->
```sh
grep -c '"cpu.regex_compile"' output-fixed/report.json || true
```

The example records right after the process starts, so the report marks the profile as taken during warm-up: the subtype is
`warmup` and the confidence is `low`, as RFC-0003 §5 R11 and RFC-0004 §5 R3 say. Outside warm-up the same rule reports the finding with
high confidence, and the fix does not change.

<!-- verify expect="warmup" -->
```sh
grep '"subtype"' output/report.json
```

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

With `-fixed`, `-record` writes the corrected route into `output-fixed/`: `report.json` and `report.html` with no finding of
`cpu.regex_compile`. The route is hit by the recording client for the 2 s of the session, so the finding comes from the request work.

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
