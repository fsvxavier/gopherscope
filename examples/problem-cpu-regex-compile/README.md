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

With `-fixed` the command prints nothing.

## Expected output

The defect prints `cpu.regex_compile` on the call of `regexp.MustCompile` in `main.go`. Some runs also print `cpu.gc_pressure (process)`: the compilations allocate, and the collector share sits near the 25% limit (RFC-0004 §5 R4), so that finding comes and goes between runs. It has no location, by design (RFC-0004 §10.1). The recorded files below are of a run without it.

The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from `regexp.MustCompile` inside the loop to a package variable compiled once, and `MatchString` in the loop.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-cpu-regex-compile
```
