# problem-cpu-hot-path

A loop in one function takes nearly all the CPU of the window, and the report points to its line.

## What it shows

The symptom is a service whose CPU is busy in one user function. The planted code is `Hot` in [main.go](main.go): a multiplicative
generator that runs until the window ends, called through six frames of `deep`. The library reports `cpu.hot_path` on the loop
(RFC-0004 §5 R1, threshold `cpu.hot_path_share`, ADR-0013). The six frames keep the stack deeper than `cpu.busy_max_depth`, so
`cpu.busy_loop` does not claim the same samples (RFC-0004 §5 R6).

## Run

<!-- verify expect="cpu\.hot_path main\.Hot main\.go:[0-9]+" -->
```sh
./problem-cpu-hot-path
```

With `-fixed` the loop runs once in a bounded loop, outside any hot path, and the report has no `cpu.hot_path` in this file:

<!-- verify expect="^$" -->
```sh
./problem-cpu-hot-path -fixed
```

## Expected output

The defect prints one finding: `cpu.hot_path`, the function `main.Hot` and the line of the loop in `main.go`. The report of the
defect is in [output/report.json](output/report.json), and the output of the commands is in [output/commands.txt](output/commands.txt).

The correction is the diff from `Hot` in a loop of `for ctx.Err() == nil` to a bounded loop followed by `<-ctx.Done()`. Its report,
without this code, is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-cpu-hot-path
```
