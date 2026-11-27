# problem-mem-string-concat

A string grows with `+=` on each step, so each step allocates a copy of the whole string.

## What it shows

The symptom is allocation that grows with the size of the string built in a loop. The planted code is `defect` in [main.go](main.go). The rule names `runtime.concatstrings` on the stack with the allocation count above its threshold (RFC-0005 §5 R5).

## Run

<!-- verify expect="mem\.string_concat main\.defect main\.go:[0-9]+" -->
```sh
./problem-mem-string-concat
```

<!-- verify expect="(?s).*" -->
```sh
./problem-mem-string-concat -fixed
```

With `-fixed` the corrected version runs, and the report has no `mem.string_concat` in this file.

## Expected output

The defect prints one finding: `mem.string_concat`, the function `main.defect` and the line in `main.go` that the defect marks. The
report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from `s += piece` to `strings.Builder.WriteString`, which grows the buffer in place.

The corrected run may print `mem.alloc_churn` and `cpu.gc_pressure`: the builder still allocates while it grows. The test checks that `mem.string_concat` is absent.

The report of the corrected version, without this code, is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-mem-string-concat
```
