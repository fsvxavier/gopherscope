# healthy

A service without a defect, under a steady synthetic load, gives a report with no finding.

## What it shows

This is the example of success: the library does not invent a problem where there is none (ADR-0021 item 1, RFC-0016 §5 R4 c). The
service in [main.go](main.go) handles one request per millisecond. Each request is a short bounded loop over a buffer allocated once, and
the goroutine waits on a ticker in between, so the CPU is idle most of the time. The session takes five profiles: `cpu`, `allocs`,
`goroutine`, `block` and `mutex`. The `heap` profile is left out on purpose: with a single heap snapshot, `mem.leak` lists the largest
retainers as an info finding (RFC-0005 §6), which would be a finding on a service with no problem. This is a decision to register with the
owner (see the delivery of BE-F1-017), not a limit of the example. None of the other rules of PRJ-04 §3 applies to this program, so the
report must be empty.

## Run

<!-- verify expect="^no findings\n$" -->
```sh
./healthy
```

## Expected output

The command prints `no findings`. The report, with the five profiles and their top functions but no finding, is in
[output/report.json](output/report.json). The output of the command is in [output/commands.txt](output/commands.txt).

## Regenerate

```sh
make examples-record EXAMPLE=healthy
```
