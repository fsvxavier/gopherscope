# problem-mem-alloc-churn

A loop builds a slice from empty on each round, so the runtime allocates the arrays of each growth again and again.

## What it shows

The symptom is high allocation rate in a small function, with little memory kept. The planted code is `defect` in [main.go](main.go). The rule reads the allocation profile and names the subtype `growslice` from the runtime frame (RFC-0005 §5 R2).

## Run

<!-- verify expect="mem\.alloc_churn main\.defect main\.go:[0-9]+" -->
```sh
./problem-mem-alloc-churn
```

<!-- verify expect="(?s).*" -->
```sh
./problem-mem-alloc-churn -fixed
```

With `-fixed` the corrected version runs, and the report has no `mem.alloc_churn` in this file.

## Expected output

The defect prints one finding: `mem.alloc_churn`, the function `main.defect` and the line in `main.go` that the defect marks. The
report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from a slice built from `var buf []int` on each round to one `make([]int, 0, size)` before the loop, with the length reset on each round.

The corrected run may print other codes: the loop that refills the buffer is a busy loop of its own (`cpu.busy_loop`). The verified part of this command is that it runs; the test checks that `mem.alloc_churn` is absent from the corrected report.

The report of the corrected version, without this code, is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-mem-alloc-churn
```
