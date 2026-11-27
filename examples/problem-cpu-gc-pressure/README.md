# problem-cpu-gc-pressure

A loop allocates on every step while a large set stays reachable, so the collector has to mark it again and again.

## What it shows

The symptom is CPU spent in `runtime.mallocgc` and in the collector, with a large live set. The planted code is `defect` in [main.go](main.go): a loop allocates a 256-byte slice on each step, beside 1<<18 live objects. The library reports `cpu.gc_pressure` with the share of the collector and of `mallocgc`, and names the largest allocator in its evidence (RFC-0004 §5 R4).

## Run

<!-- verify expect="cpu\.gc_pressure \(process\)" -->
```sh
./problem-cpu-gc-pressure
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-gc-pressure -fixed
```

With `-fixed` the command prints nothing.

## Expected output

The defect prints `cpu.gc_pressure (process)`. This finding is process-wide: it has no function, file or line by design, because the cost is the collector's and not one line's (RFC-0004 §5 R4 and §10.1). Its evidence names the largest allocator, in the report.

The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from `make([]byte, 256)` inside the loop to one buffer allocated before the loop, which is sorted on each round. The loop allocates nothing.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-cpu-gc-pressure
```
