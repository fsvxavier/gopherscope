# problem-cpu-logging

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

A loop writes one log line per item on the hot path, and the time goes to the logger's formatting.

## What it shows

The symptom is CPU spent in `log/slog` on a path that runs for every request. The planted code is `defect` in [main.go](main.go). The arguments are strings and integers, so the cost is the logger and not reflection (RFC-0004 §5 R5). The rule has `medium` confidence and severity, as PRJ-04 §3.1 gives it.

## Read the report

The defect of this example is planted in `main.defect`. The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="cpu\.logging" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title gives the share of the CPU that the logging takes on the critical path: 94%.

<!-- verify expect="Logging on a critical path uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.defect`, the file `main.go` and the line 35, which is the line that writes one log line for each item of the loop, on the path that the program runs most:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="logger\.Info\(.item" -->
```sh
sed -n '35p' main.go
```

**Evidence.** `share` is 0.9439 against the threshold of 0.1: the logging call takes almost all the samples of the loop.

<!-- verify expect="metric.{1,5}share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The catalog suggests that the fix takes the logging out of the loop, uses structured fields instead of `fmt.Sprintf`, and guards expensive messages with a level check. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu.logging' || true
```

## Run

<!-- verify expect="cpu\.logging main\.defect main\.go:[0-9]+" -->
```sh
./problem-cpu-logging
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-logging -fixed
```

With `-fixed` the command prints nothing.

## Expected output

The defect prints one finding: `cpu.logging`, the function `main.defect` and the line of `logger.Info` in `main.go`.

The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in
[output/commands.txt](output/commands.txt).

The correction is the diff from one `logger.Info` per item to one line at the start. The rest of the window does the same CPU work without logging.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-cpu-logging
```
