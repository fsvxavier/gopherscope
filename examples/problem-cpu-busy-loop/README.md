# problem-cpu-busy-loop

A loop never waits and keeps one core busy, so the report names the loop as a busy loop.

## What it shows

The symptom is one core at 100% in a function that never blocks. The planted code is `Spin` in [main.go](main.go), called from `defect`. The stack below the loop is shallow, which is the condition of `cpu.busy_loop` (RFC-0004 §5 R6, `cpu.busy_max_depth`): the report points to `Spin`.

## Run

<!-- verify expect="cpu\.busy_loop main\.Spin main\.go:[0-9]+" -->
```sh
./problem-cpu-busy-loop
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-busy-loop -fixed
```

With `-fixed` the corrected version runs, and the report has no `cpu.busy_loop` in this file.

## Expected output

The defect prints one finding: `cpu.busy_loop`, the function `main.Spin` and the line in `main.go` that the defect marks. The
report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from a loop with no wait to a ticker: the same arithmetic runs in bounded bursts, and the goroutine waits between them.

The report of the corrected version, without this code, is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-cpu-busy-loop
```
