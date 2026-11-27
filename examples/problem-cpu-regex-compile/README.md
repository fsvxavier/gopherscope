# problem-cpu-regex-compile

A loop compiles the same regular expression on every round, so the window is spent in `regexp.MustCompile`.

## What it shows

The symptom is a service whose CPU and allocations go to building the same expression again and again. The planted code is `defect` in [main.go](main.go). The library reports `cpu.regex_compile` when `regexp.MustCompile` is on the stack of a profile taken under load (RFC-0004 §5 R3). The rule reads the CPU and the allocations, so the session takes both.

## Run

<!-- verify expect="cpu\.regex_compile main\.defect main\.go:[0-9]+" -->
```sh
./problem-cpu-regex-compile
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-regex-compile -fixed
```

With `-fixed` the corrected version runs, and the report has no `cpu.regex_compile` in this file.

## Expected output

The defect prints one finding: `cpu.regex_compile`, the function `main.defect` and the line in `main.go` that the defect marks. The
report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from `regexp.MustCompile` inside the loop to a package variable compiled once, and `MatchString` in the loop. The loop then does no compilation.

The report of the corrected version, without this code, is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-cpu-regex-compile
```
