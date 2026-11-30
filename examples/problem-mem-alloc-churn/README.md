# problem-mem-alloc-churn

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

A loop builds a slice from empty on each round, so the runtime allocates the arrays of each growth again and again.

## What it shows

The symptom is a high allocation rate in a small function, with little memory kept. The planted code is `defect` in [main.go](main.go). The rule reads the allocation profile and names the subtype `growslice` from the runtime frame (RFC-0005 §5 R2). The session takes the CPU profile too, which gives the subtype.

## Read the report

The defect of this example is planted in `main.defect`. The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="mem\.alloc_churn" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title gives the memory the growth allocates: up to 5.4 GiB. The subtype `growslice` says the slice grows by `append`. The report has a second finding, `cpu.gc_pressure`, which this section does not cover.

<!-- verify expect="Slice growth without preallocation adds up to [0-9.]+ GiB" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.defect`, the file `main.go` and the line 32, which is the line that appends to a slice with no capacity, so it is copied again each time it grows:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="buf = append\(buf, i\)" -->
```sh
sed -n '32p' main.go
```

**Evidence.** `alloc_space` is about 5.8 GB against the threshold of about 583 MB, and `alloc_share` is 0.9995 against 0.1.

<!-- verify expect="metric.{1,5}alloc_space" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The catalog suggests that the fix preallocates the slice with `make([]T, 0, n)` before the loop when `n` is known. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'mem.alloc_churn' || true
```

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
