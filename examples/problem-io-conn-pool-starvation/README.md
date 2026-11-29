# problem-io-conn-pool-starvation

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Thirty requests share one connection to a host, so twenty-nine of them wait in the transport for that connection.

## What it shows

The symptom is a service whose outbound calls queue up even though the remote host is healthy: the goroutines are not slow, they wait for a free connection. The planted code is the transport of the defect in [main.go](main.go): `MaxConnsPerHost` set to 1, with thirty goroutines that call `fetch` through it. The library reads the goroutine dump and reports `io.conn_pool_starvation` for the group waiting in `net/http.(*Transport).getConn`, when more than `pool_min_waiters` goroutines wait there (RFC-0007 §5 R2, ADR-0013). Waiting for a connection means none was free, so the confidence is high. The server is a local `net/http/httptest` server (ADR-0021 item 5).

## Read the report

The defect of this example is planted in `main.fetch`. The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="io\.conn_pool_starvation" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title counts the goroutines that wait for a free connection: 29. The subtype `http` says the wait is on HTTP connections.

<!-- verify expect="[0-9]+ goroutines wait for a free connection" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.fetch`, the file `main.go` and the line 46, which is the line that gets a response from the transport, the line where the goroutines queue for a connection:

<!-- verify expect="main\.fetch" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="tr\.RoundTrip\(req\)" -->
```sh
sed -n '46p' main.go
```

**Evidence.** `waiting_goroutines` is 29 against the threshold of 10.

<!-- verify expect="metric.{1,5}waiting_goroutines" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The catalog suggests that the fix tunes `SetMaxOpenConns`, `SetMaxIdleConns` and `MaxConnsPerHost` to the real concurrency, and closes each response body with `defer`. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'io.conn_pool_starvation' || true
```

## Run

<!-- verify expect="io\.conn_pool_starvation main\.fetch main\.go:[0-9]+" -->
```sh
./problem-io-conn-pool-starvation
```

<!-- verify expect="^$" reject="io\.conn_pool_starvation" -->
```sh
./problem-io-conn-pool-starvation -fixed
```

With `-fixed` the command prints nothing: the transport keeps one connection for each request, so no goroutine waits for a connection.

## Expected output

The defect prints one finding: `io.conn_pool_starvation`, the function `main.fetch` and the line of the round trip in `main.go`. The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in [output/commands.txt](output/commands.txt).

The correction is the diff from `&http.Transport{MaxConnsPerHost: 1}` to `&http.Transport{MaxConnsPerHost: requests}`: each request can have its own connection, so none waits in the pool. The suggested fix of the rule is the same limit, and checking that the response bodies are closed, which the example does.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-io-conn-pool-starvation
```
