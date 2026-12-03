# problem-cpu-busy-loop

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

A loop never waits and keeps one core busy, so the report names the loop as a busy loop.

## What it shows

The symptom is one core at 100% in a function that never blocks. The planted code is `Spin` in [main.go](main.go), called from `defect`. The stack below the loop is shallow, which is the condition of `cpu.busy_loop` (RFC-0004 §5 R6, `cpu.busy_max_depth`): the report points to `Spin`.

## Read the report

The defect of this example is planted in `main.Spin`. The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="cpu\.busy_loop" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title gives the CPU the loop uses with no blocking: 107% of a core.

<!-- verify expect="Busy loop with no blocking uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.Spin`, the file `main.go` and the line 29, which is the line that runs the arithmetic of the loop body, which keeps a core busy until the program stops:

<!-- verify expect="main\.Spin" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="n = n\*6364136223846793005" -->
```sh
sed -n '29p' main.go
```

**Evidence.** `core_fraction` is 1.065 of a core against the threshold of 0.9: the loop never waits, so its samples fill the profile.

<!-- verify expect="metric.{1,5}core_fraction" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The catalog suggests that the fix replaces the busy wait with a blocking channel, a `sync.Cond` or a `time.Ticker`, and respects the context. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu.busy_loop' || true
```

## Run

<!-- verify expect="cpu\.busy_loop main\.Spin main\.go:[0-9]+" -->
```sh
./problem-cpu-busy-loop
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-busy-loop -fixed
```

With `-fixed` the command prints nothing.

## Expected output

The defect prints one finding: `cpu.busy_loop`, the function `main.Spin` and the line of the loop in `main.go`.

The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from a loop with no wait to a ticker: the same arithmetic runs in bounded bursts, and the goroutine waits between them.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-cpu-busy-loop
```
