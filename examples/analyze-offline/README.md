# analyze-offline

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

The library analyzes a CPU profile that was taken before, from a file, without collecting anything.

## What it shows

`gopherscope.New` and `Scope.Analyze` take the profiles already taken, as `analysis.Input` values, and return the report (RFC-0001
§4.1, ADR-0020 item 8). Here the input is [input/cpu.pb.gz](input/cpu.pb.gz), a CPU profile of a program with a hot loop in its `main`
package. The profile is a gzip-compressed pprof file, the format that the Go runtime writes. The library reports `cpu.hot_path` on the
loop (RFC-0004 §5 R1), with the function and the line of the profile.

The duration of the profile is not in the file, so the example states it (two seconds): `Analyze` gives the cpu rules the longest duration
of its inputs (RFC-0004 §5 R6).

## Read the report

The profile of this example has one finding, the hot loop of `main.Hot`. The report written by `-record` has it in `output/report.json`;
the commands below read the `findings` array only.

<!-- verify expect="cpu\.hot_path" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title gives the share of the CPU that the function takes: 99%.

<!-- verify expect="Function uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.Hot`, the file `main.go` and the line 39, which is the arithmetic of the hot loop:

<!-- verify expect="main\.Hot" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="x = x\*6364136223846793005" -->
```sh
sed -n '39p' main.go
```

**Evidence.** `flat_share` is 0.9862 against the threshold of 0.15: the time is spent in the function's own code, not in the functions it
calls. The profile is read from `input/cpu.pb.gz`; nothing was collected.

<!-- verify expect="metric.{1,5}flat_share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The fix looks for nested loops, linear searches and repeated conversions in this code; the guide shows how to confirm it with a
benchmark. This example has no corrected version, so it has no `output-fixed/`.

## Run

<!-- verify expect="cpu\.hot_path main\.Hot main\.go:[0-9]+" -->
```sh
./analyze-offline
```

Each finding prints its code, its function and its file and line.

## Expected output

The command prints one finding: `cpu.hot_path`, the function `main.Hot` and the line of the loop in `main.go`. The report is in
[output/report.json](output/report.json). The output of the command is in [output/commands.txt](output/commands.txt).

To take the profile again, run `./analyze-offline -collect input` from this directory. The collection is the only step that uses the
Go CPU profiler; the analysis reads the file.

## Regenerate

```sh
make examples-record EXAMPLE=analyze-offline
```

The regeneration takes a new profile, so the numbers of `input/` and `output/` change on each run. The finding does not change.
