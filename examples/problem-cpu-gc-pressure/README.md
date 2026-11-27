# problem-cpu-gc-pressure

A loop allocates a new slice on each step while a large working set stays reachable, so the time goes to the allocator and the collector.

## What it shows

The symptom is CPU spent in `runtime.mallocgc` and in the collector, with a large live set. The planted code is `defect` in [main.go](main.go). The library reports `cpu.gc_pressure` with the share of the collector and of `mallocgc`, and the largest allocator in its evidence (RFC-0004 §5 R4).

## Run

<!-- verify expect="cpu\.gc_pressure" -->
```sh
./problem-cpu-gc-pressure
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-gc-pressure -fixed
```

With `-fixed` the corrected version runs, and the report has no `cpu.gc_pressure` in this file.

## Expected output

The defect prints one finding: `cpu.gc_pressure`. The rule gives no location for it (see below). The
report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

**Gap:** the finding has no function, file or line, so the command prints no location and the test checks the code and the allocator only. An
empty location is a detector gap that the owner must decide (AGENTS.md §3, a problem needs a location). The correction is the diff from `make([]byte, 256)` inside the loop to one buffer allocated before the loop, which is sorted on each round. The loop allocates nothing.

The report of the corrected version, without this code, is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-cpu-gc-pressure
```
