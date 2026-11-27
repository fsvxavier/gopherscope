# problem-io-slow-external-call

Eighty goroutines call a server that answers late, with no deadline, so each one waits on the network for the whole time the server takes.

## What it shows

The symptom is a request handler that waits on an outside service: many goroutines pile up in the network wait, and they stay there for as long as the service is slow. The planted code is `fetch` in [main.go](main.go): one round trip through an `http.Transport` with no deadline, whose line the report points to. The library reads the goroutine profile and reports `io.slow_external_call` for the group of goroutines that wait in that call, when there are more than `extcall_min_goroutines` of them (RFC-0007 §5 R1, ADR-0013). The server is a local `net/http/httptest` server, so no network leaves the process (ADR-0021 item 5).

## Run

<!-- verify expect="io\.slow_external_call main\.fetch main\.go:[0-9]+" -->
```sh
./problem-io-slow-external-call
```

<!-- verify expect="^$" reject="io\.slow_external_call" -->
```sh
./problem-io-slow-external-call -fixed
```

With `-fixed` the command prints nothing: each request has a 100 ms deadline, so its goroutine ends before the snapshot.

## Expected output

The defect prints one finding: `io.slow_external_call`, the function `main.fetch` and the line of the round trip in `main.go`. Its confidence is `low`, not the `medium` of RFC-0007 §5 R1: with one snapshot and no minute of wait, a count of goroutines in flight is not yet proof of a slow call. The rule keeps `medium` only with the minutes above `extcall_min_minutes`, or with a pair of snapshots, as RFC-0007 §10.1 (BE-F1-014, 2026-11-26) records. The example takes one snapshot, so the confidence is `low`.

The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in [output/commands.txt](output/commands.txt).

The correction is the diff from `http.NewRequestWithContext(context.Background(), ...)` to `context.WithTimeout(context.Background(), 100 * time.Millisecond)` on the same request: the round trip returns when the deadline passes, instead of waiting for a server that does not answer in time.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-io-slow-external-call
```
