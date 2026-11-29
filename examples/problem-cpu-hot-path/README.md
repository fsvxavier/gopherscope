# problem-cpu-hot-path

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

A loop in one function takes nearly all the CPU of the window, and the report points to its line.

## What it shows

The symptom is a service whose CPU is busy in one user function. The planted code is `Hot` in [main.go](main.go): a multiplicative generator that runs until the window ends, called through six frames of `deep`. The library reports `cpu.hot_path` on the loop (RFC-0004 §5 R1, threshold `cpu.hot_path_share`, ADR-0013). The six frames keep the stack deeper than `cpu.busy_max_depth`, so `cpu.busy_loop` does not claim the same samples (RFC-0004 §5 R6).

## Read the report

The defect of this example is planted in `main.Hot`. The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="cpu\.hot_path" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title gives the share of the CPU that the function takes: 100%.

<!-- verify expect="Function uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.Hot`, the file `main.go` and the line 30, which is the line that runs the arithmetic of the hot loop, the function that takes the whole CPU:

<!-- verify expect="main\.Hot" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="x = x\*6364136223846793005" -->
```sh
sed -n '30p' main.go
```

**Evidence.** `flat_share` is 0.9953 against the threshold of 0.15: the time is spent in this function's own code, not in the functions it calls.

<!-- verify expect="metric.{1,5}flat_share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The catalog suggests that the fix looks for nested loops, linear searches and repeated conversions in this code; the guide shows how to confirm it with a benchmark. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu.hot_path' || true
```

## Run

<!-- verify expect="cpu\.hot_path main\.Hot main\.go:[0-9]+" -->
```sh
./problem-cpu-hot-path
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-hot-path -fixed
```

With `-fixed` the report has no `cpu.hot_path` in this file, and the command prints nothing.

## Expected output

The defect prints one finding: `cpu.hot_path`, the function `main.Hot` and the line of the loop in `main.go`.

The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from `Hot` in a loop of `for ctx.Err() == nil` to a bounded loop followed by `<-ctx.Done()`.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-cpu-hot-path
```
