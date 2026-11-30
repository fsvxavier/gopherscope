# problem-cpu-regex-compile

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

A loop compiles the same regular expression on every round, so the window is spent in `regexp.MustCompile`.

## What it shows

The symptom is a service whose CPU and allocations go to building the same expression again and again. The planted code is `defect` in [main.go](main.go). The library reports `cpu.regex_compile` when `regexp.MustCompile` is on the stack of a profile taken under load (RFC-0004 §5 R3). The rule reads the CPU and the allocations, so the session takes both.

## Read the report

The defect of this example is planted in `main.defect`. The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="cpu\.regex_compile" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title gives the share of the CPU that the compilation takes: 55%, during warm-up. The report has a second finding, `cpu.gc_pressure`, which this section does not cover.

<!-- verify expect="Regex compilation during warm-up uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.defect`, the file `main.go` and the line 31, which is the line that compiles the expression with `regexp.MustCompile` on each pass of the loop:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="regexp\.MustCompile\(pattern\)" -->
```sh
sed -n '31p' main.go
```

**Evidence.** `share` is 0.5549 against the threshold of 0.02. The subtype `warmup` and the confidence `low` say the profile was taken right after the start, as the rule expects.

<!-- verify expect="metric.{1,5}share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The catalog suggests that the fix compiles the expression once, in a package-level variable, when the work repeats; at start-up it can stay as it is. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu\.regex_compile' || true
```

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
