# grpc

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

A gRPC server on the standard health service of `google.golang.org/grpc`, with the GopherScope on a diagnostic port in the same process.

## What it shows

A service that answers gRPC and keeps the GopherScope on a diagnostic port (RFC-0016 §3, ADR-0024 item 3). The gRPC server runs the
health service of its module, `google.golang.org/grpc/health`, which needs no generated code of its own. The diagnostic port is an HTTP
port, served with `net/http` and behind the authorizer: without `-token` it answers only `127.0.0.1`, and with `-token` it requires the
bearer token (RFC-0016 §5 R3, ADR-0011). The gRPC module is a dependency of this example only; the root module does not import it
(ADR-0024 item 3). It is pinned at `google.golang.org/grpc v1.85.0` in `go.mod`, the latest stable version on the Go module proxy when it was
checked on 2026-11-27 (`go list -m google.golang.org/grpc@latest`).

<!-- verify expect="google\.golang\.org/grpc v1\.85\.0" -->
```sh
grep 'google.golang.org/grpc ' go.mod
```

The health check plants one problem, `cpu.regex_compile`: `compileService` compiles a regular expression on every `Check` for a service
name. `-fixed` serves the corrected check, which compiles it once (RFC-0016 §10.1, ADR-0021 items 2 and 3).

## Integrate in 3 steps

The integration is three steps, written out in `newService` in `main.go`:

1. Create the `Scope` with `gopherscope.New`. It keeps the sessions, and `WithAuthorizer` decides who may call the API. Without an
   authorizer every request is refused.
2. Serve gRPC: register the health service with `healthpb.RegisterHealthServer` on a `grpc.Server`, and run `gs.Serve` on a listener.
   The checker in the example validates the name before it asks the standard health server.
3. Mount the API under a prefix of the diagnostic port with `mux.Handle` and `s.HandlerAt`, and open the page at
   `/debug/gopherscope/`. The prefix in `mux.Handle` and in `HandlerAt` must be the same.

```go
s, err := gopherscope.New(gopherscope.WithAuthorizer(authorizer(token)))
gs := grpc.NewServer()
healthpb.RegisterHealthServer(gs, checker{Server: hs, fixed: fixed})
mux.Handle("/debug/gopherscope/", s.HandlerAt("/debug/gopherscope"))
// open http://127.0.0.1:<port>/debug/gopherscope/ in a browser
```

## Read the report

The health check of this example plants one problem: `compileService` compiles a regular expression on every call. The report written by
`-record` has its finding, in `output/report.json`. Its findings are the entries of the `findings` array, so the commands below read that
part only.

<!-- verify expect="cpu\.regex_compile" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title names the problem: a regular expression compiled while the program runs, and its share of the CPU.

<!-- verify expect="Regex compilation during warm-up uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.compileService`, the file `main.go` and the line 55, which is the `regexp.MustCompile`
call of the check. The line in the source is the same one:

<!-- verify expect="main\.compileService" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="MustCompile" -->
```sh
sed -n '55p' main.go
```

**Evidence.** `evidence` holds the share of the CPU that the function took in the window of 2 s, and the threshold of the rule,
`cpu.regex_share`, which is 2%. The numbers are the measured ones; the page only rounds them for display.

<!-- verify expect="threshold.{1,4}0\.02" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"threshold"'
```

**Fix.** The fix compiles the expression once, in a package-level variable, and matches with it. In this service the "request" of the
catalog text is a call to `Check`. `-fixed` serves that version, and `output-fixed/report.json` has no finding in `main.go`:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c '"code"' || true
```

The example records right after the process starts, so the report marks the profile as taken during warm-up: the subtype is
`warmup` and the confidence is `low`, as RFC-0003 §5 R11 and RFC-0004 §5 R3 say. Outside warm-up the same rule reports the finding with
high confidence, and the fix does not change.

<!-- verify expect="warmup" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"subtype"'
```

## Run

The first command starts the server on random ports for both protocols and prints the two addresses on its first two lines. `timeout`
stops it after 2 seconds, and the command accepts that as exit status 124.

<!-- verify expect="(?s)listening on 127\.0\.0\.1:[0-9]+.*grpc on 127\.0\.0\.1:[0-9]+" -->
```sh
timeout 2 ./grpc -addr 127.0.0.1:0 -grpc-addr 127.0.0.1:0 || [ $? -eq 124 ]
```

The collection through the API, as a client does it: start the server, POST `/sessions`, GET the session until it is `done`, and open
its report page. The session sees the work of the service only when gRPC clients call it, so the README block starts the server and
goes on to the API; the recorded run has four gRPC clients that call `Check` for the 2 s of the session.

<!-- verify expect="(?s)session [0-9a-f]{32} done.*report page: 200" -->
```sh
log=$(mktemp); ./grpc -addr 127.0.0.1:0 -grpc-addr 127.0.0.1:0 >"$log" 2>&1 &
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

The serving command prints `listening on 127.0.0.1:<port>` for the diagnostic port and `grpc on 127.0.0.1:<port>` for gRPC, as its
first two lines, and serves until it is stopped. The API block prints `session <id> done` and `report page: 200`.

`-record` runs one session over HTTP while four gRPC clients call the health service, and writes the report into the folder given. The
full report of the recorded run is in [output/report.json](output/report.json) and its page in `output/report.html`; the output of each
command is in [output/commands.txt](output/commands.txt). With `-fixed`, `output-fixed/` holds the report of the corrected check, with no
finding in `main.go`. With `-token`, the diagnostic port answers `403` to a request without the bearer token, and `200` with it.

## Regenerate

```sh
make examples-record EXAMPLE=grpc
```
