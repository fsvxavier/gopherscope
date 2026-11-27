# problem-mem-alloc-churn

A loop builds a slice from empty on each round, so the runtime allocates the arrays of each growth again and again.

## What it shows

The symptom is a high allocation rate in a small function, with little memory kept. The planted code is `defect` in [main.go](main.go). The rule reads the allocation profile and names the subtype `growslice` from the runtime frame (RFC-0005 §5 R2). The session takes the CPU profile too, which gives the subtype.

## Run

<!-- verify expect="mem\.alloc_churn main\.defect main\.go:[0-9]+" -->
```sh
./problem-mem-alloc-churn
```

<!-- verify expect="(?s).*" reject="mem\.alloc_churn" -->
```sh
./problem-mem-alloc-churn -fixed
```

With `-fixed` the command may print other codes, and the test checks that `mem.alloc_churn` is absent. The corrected loop is a busy loop of its own, so `cpu.busy_loop` on `corrected` is expected and is not a problem of this example.

## Expected output

The defect prints `mem.alloc_churn` on the `append` line of `main.go`. The same run also prints `cpu.gc_pressure (process)`: the growth of the slice is also collector work.

The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from a slice built from `var buf []int` on each round to one `make([]int, 0, size)` before the loop, with the length reset on each round.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-mem-alloc-churn
```
