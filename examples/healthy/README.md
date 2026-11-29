# healthy

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

A service without a defect, under a steady synthetic load, gives a report with no finding.

## What it shows

This is the example of success: the library does not invent a problem where there is none (ADR-0021 item 1, RFC-0016 §5 R4 c). The
service in [main.go](main.go) handles about one request per millisecond. Each request is a short bounded loop over a buffer allocated once, and
the goroutine sleeps in between, so the CPU is idle most of the time. It sleeps instead of waiting on a ticker in a `select`: a goroutine
parked in a channel operation is charged to the block profile, and the rule `conc.channel_block` would fire on a healthy service
(RFC-0006 §5 R5). The session takes the six profiles of the full recipe:
`cpu`, `heap`, `allocs`, `goroutine`, `block` and `mutex`. The heap profile is taken twice, 1 s apart, so `mem.leak` compares two
portraits (RFC-0005 §5 R1). None of the rules of PRJ-04 §3 applies to this program, so the report must be empty.

## Read the report

This example has no finding, and that is its expected result: the report is valid and its `findings` array is empty. The commands
below read it from `output/report.json`.

<!-- verify expect="findings.{1,3}\[\]" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json
```

To read a finding with the same commands, open the section "Read the report" of
[problem-cpu-hot-path](../problem-cpu-hot-path/README.md): its report has one finding, with a code, a title, a location and evidence.

## Run

<!-- verify expect="^no findings\n$" -->
```sh
./healthy
```

## Expected output

The command prints `no findings`. The report, with the six profiles and their top functions but no finding, is in
[output/report.json](output/report.json). The output of the command is in [output/commands.txt](output/commands.txt).

## Regenerate

```sh
make examples-record EXAMPLE=healthy
```
