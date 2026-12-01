# problem-rt-gc-latency

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

A loop allocates a new 512-byte buffer on every step while a large live set stays reachable, so the collector runs for most of the time.

## What it shows

The symptom is a service whose latency grows with the garbage collector: a large share of the time goes to collection and to the assists that the goroutines do while the mark phase runs. The planted code is the allocation in `defect` in [main.go](main.go): `keep = make([]byte, 512)` runs about 4096 times per round, with GOGC at 10 and a live set of 65536 objects built by `build`. The library traces the process for two seconds, reads the allocation profile in the same session, and reports `rt.gc_latency` when the share of the time in collection passes `rt.gc_time_share` (0.10) or the share of mark assists passes `rt.gc_assist_share` (0.05). The location comes from the largest user allocator in `alloc_space` (RFC-0008 §5 R1, ADR-0013).

## Read the report

The defect is planted in `main.defect`. The report written by `-record` has its finding in `output/report.json`; the commands below read only its `findings` array and its evidence.

<!-- verify expect="rt\.gc_latency" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a developer can act on.

**Title.** The title gives the share of the trace time that goes to garbage collection: 31%.

<!-- verify expect="Garbage collection takes [0-9]+% of the trace time" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.defect`, the file `main.go` and the line 47, which is the allocation that feeds the collector:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="keep = make\(\[\]byte, 512\)" -->
```sh
sed -n '47p' main.go
```

**Evidence.** `gc_time_share` is 0.3105 of the trace time, against the threshold of 0.10. `gc_assist_share` is 0.2717 of the trace time spent in mark assists by the goroutines of the program, against 0.05.

<!-- verify expect="gc_time_share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The buffer is allocated once and reused by every step, so the loop allocates nothing and the collector has no work to do. It does not use a `sync.Pool`: under the race detector a pool drops part of its puts on purpose, and the corrected version would allocate again (RFC-0008 §10.1, 2026-11-27). `output-fixed/report.json` has no finding of this code, and the command below prints nothing:

<!-- verify expect="^$" reject="rt\.gc_latency" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep 'rt\.gc_latency' || true
```

## Run

<!-- verify expect="rt\.gc_latency main\.defect main\.go:[0-9]+" -->
```sh
./problem-rt-gc-latency
```

<!-- verify expect="^$" reject="rt\.gc_latency" -->
```sh
./problem-rt-gc-latency -fixed
```

With `-fixed` the command prints nothing: the measured shares of the corrected version stay below the thresholds.

The example sets GOGC to 10 while the load runs and puts the previous value back after it. The session takes the trace first and the allocation profile second. Measured in this example: with the profile first, the location was unstable and never the loop: the building of the live set (`main.build main.go:32`) or `(process)`; with the trace first, it is the loop.

## Expected output

The defect prints one finding: `rt.gc_latency`, the function `main.defect` and the line 47 of `main.go`. The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in [output/commands.txt](output/commands.txt).

The correction is the diff from `keep = make([]byte, 512)` inside the loop to one `buf := make([]byte, 512)` before it. The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-rt-gc-latency
```
