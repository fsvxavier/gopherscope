# worker

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

A service with no HTTP route of its own: a work loop checks its jobs, and the GopherScope reads the process from a diagnostic port, or from a report file.

## What it shows

A worker that has no API for its work (RFC-0016 §3, ADR-0024 item 2). Its loop takes jobs until the program stops; the GopherScope is on a
diagnostic port under `/debug/gopherscope`, behind the authorizer (RFC-0016 §5 R3, ADR-0011). Without `-token` the port answers only
`127.0.0.1`; with `-token` it requires the bearer token. The loop plants one problem, `cpu.regex_compile`: `compileRule` compiles a regular
expression on every job, and `-fixed` runs the corrected check, which compiles it once (RFC-0016 §10.1, ADR-0021 items 2 and 3).

The example shows the two ways to read a report without a page: the file that `-report` writes, and one log line per problem with
`log/slog` (ADR-0024 item 2).

## Integrate in 3 steps

The integration is three calls, written out in `newDiag` and `main` in `main.go`:

1. Create the `Scope` with `gopherscope.New`. It keeps the sessions, and `WithAuthorizer` decides who may call the API. Without an
   authorizer every request is refused.
2. Mount the API under a prefix of your server with `mux.Handle` and `s.HandlerAt`. The prefix in `mux.Handle` and in `HandlerAt` must be
   the same. A service that has no server can call `s.Run` instead and write the report itself, as `-report` does.
3. Open the page at `/debug/gopherscope/`, or read the report file and the log lines that `-report` writes.

```go
s, err := gopherscope.New(gopherscope.WithAuthorizer(authorizer(token)))
mux.Handle("/debug/gopherscope/", s.HandlerAt("/debug/gopherscope"))
// open http://127.0.0.1:<port>/debug/gopherscope/ in a browser
```

## Read the report

The loop of this example plants one problem: `compileRule` compiles a regular expression on every job. The report written by `-record`
has its finding, in `output/report.json`. Its findings are the entries of the `findings` array, so the commands below read that part only.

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

**Where.** `location` gives the function `main.compileRule`, the file `main.go` and the line 51, which is the `regexp.MustCompile` call
of the check. The line in the source is the same one:

<!-- verify expect="main\.compileRule" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="MustCompile" -->
```sh
sed -n '51p' main.go
```

**Evidence.** `evidence` holds the share of the CPU that the function took in the window of 2 s, and the threshold of the rule,
`cpu.regex_share`, which is 2%. The numbers are the measured ones; the page only rounds them for display.

<!-- verify expect="threshold.{1,4}0\.02" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"threshold"'
```

**Fix.** The fix compiles the expression once, in a package-level variable, and matches with it. In a worker the "request" of the
catalog text is a job of the loop. `-fixed` serves that version, and `output-fixed/report.json` has no finding in `main.go`:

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

The first command runs one session of the loop and writes `report.json` into the file given. It logs one line per problem and exits.

<!-- verify expect="level=WARN msg=problem code=cpu\.regex_compile function=main\.compileRule file=main\.go line=51" -->
```sh
./worker -report "$(mktemp -d)/report.json"
```

The second command serves the diagnostic port until it is stopped. `timeout` stops it after 2 seconds, and the command accepts that as
exit status 124.

<!-- verify expect="listening on 127\.0\.0\.1:[0-9]+" -->
```sh
timeout 2 ./worker -addr 127.0.0.1:0 || [ $? -eq 124 ]
```

The collection through the API, as a client does it: start the worker, POST `/sessions`, GET the session until it is `done`, and open
its report page. The worker needs no request of its own: its loop is the work that the session sees.

<!-- verify expect="(?s)session [0-9a-f]{32} done.*report page: 200" -->
```sh
log=$(mktemp); ./worker -addr 127.0.0.1:0 >"$log" 2>&1 &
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

`-report` prints one line for the finding, `level=WARN msg=problem code=cpu.regex_compile function=main.compileRule file=main.go line=51`, and
writes the report into the file given. The full report of the recorded run is in [output/report.json](output/report.json) and its page in
`output/report.html`; the output of each command is in [output/commands.txt](output/commands.txt).

The serving command prints `listening on 127.0.0.1:<port>` as its first line and serves until it is stopped; `timeout` stops it after 2
seconds, and the second command accepts that as exit status 124. The API block prints `session <id> done` and `report page: 200`.

With `-fixed`, `-record` writes the corrected check into `output-fixed/`: the report has no finding in `main.go`. A run without `-token`
serves only 127.0.0.1; with `-token` the port answers `403` to a request without the bearer token, and `200` with it.

## Regenerate

```sh
make examples-record EXAMPLE=worker
```
