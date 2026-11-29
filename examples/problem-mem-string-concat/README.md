# problem-mem-string-concat

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

A string grows with `+=` on each step, so each step allocates a copy of the whole string.

## What it shows

The symptom is allocation that grows with the size of the string built in a loop. The planted code is `defect` in [main.go](main.go). The rule names `runtime.concatstrings` on the stack with the allocation count above its threshold (RFC-0005 §5 R5).

## Read the report

The defect of this example is planted in `main.defect`. The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="mem\.string_concat" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title counts the allocations of the concatenation in the loop: 180,586.

<!-- verify expect="String concatenation in a loop makes [0-9,]+ allocations" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.defect`, the file `main.go` and the line 37, which is the line that adds one piece to a string on each pass of the loop, which copies the whole string each time:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="s \+= piece" -->
```sh
sed -n '37p' main.go
```

**Evidence.** `alloc_objects` is 180586 against the threshold of 10000: each `+=` allocates a new string.

<!-- verify expect="metric.{1,5}alloc_objects" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The catalog suggests that the fix uses `strings.Builder`, with `Grow` when the size is predictable, or `strings.Join` for a list. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'mem.string_concat' || true
```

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
