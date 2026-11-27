# problem-mem-string-concat

A string grows with `+=` on each step, so each step allocates a copy of the whole string.

## What it shows

The symptom is allocation that grows with the size of the string built in a loop. The planted code is `defect` in [main.go](main.go). The rule names `runtime.concatstrings` on the stack with the allocation count above its threshold (RFC-0005 §5 R5).

## Run

<!-- verify expect="mem\.string_concat main\.defect main\.go:[0-9]+" -->
```sh
./problem-mem-string-concat
```

<!-- verify expect="^$" -->
```sh
./problem-mem-string-concat -fixed
```

With `-fixed` the command prints nothing.

## Expected output

The defect prints `mem.string_concat` on the `+=` line of `main.go`. The same run also prints `cpu.gc_pressure (process)`: the copies are collector work.

The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from `s += piece` to appends into a byte slice allocated once, which is restarted at the same bound.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-mem-string-concat
```
