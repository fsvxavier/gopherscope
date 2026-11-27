# analyze-offline

The library analyzes a CPU profile that was taken before, from a file, without collecting anything.

## What it shows

`gopherscope.New` and `Scope.Analyze` take the profiles already taken, as `analysis.Input` values, and return the report (RFC-0001
§4.1, ADR-0020 item 8). Here the input is [input/cpu.pb.gz](input/cpu.pb.gz), a CPU profile of a program with a hot loop in its `main`
package. The profile is a gzip-compressed pprof file, the format that the Go runtime writes. The library reports `cpu.hot_path` on the loop
(RFC-0004 §5 R1), with the function and the line of the profile.

The duration of the profile is not in the file, so the example states it (two seconds): `Analyze` gives the cpu rules the longest duration
of its inputs (RFC-0004 §5 R6).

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
