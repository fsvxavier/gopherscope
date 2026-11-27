# problem-cpu-logging

A loop writes one log line per item on the hot path, and the time goes to the logger's formatting.

## What it shows

The symptom is CPU spent in `log/slog` on a path that runs for every request. The planted code is `defect` in [main.go](main.go). The arguments are strings and integers, so the cost is the logger and not reflection (RFC-0004 §5 R5). The rule has `medium` confidence and severity, as PRJ-04 §3.1 gives it.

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
