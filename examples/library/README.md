# library

The library example uses the public API of GopherScope in its smallest form: `New`, `Run` and the JSON report of one CPU session.

## What it shows

`gopherscope.New` builds a `Scope` with the language of the text, and `Scope.Run` collects a CPU profile for two seconds and returns
the report (RFC-0001 §4.1, ADR-0001). The program plants a busy loop in its own `main` package, in the function `spin`. The library
excludes the frames of its own module and keeps the frames of this one, so the loop shows as `cpu.busy_loop` on its line (RFC-0003 §5
R2 and R7, RFC-0004 §5 R6).

## Run

<!-- verify expect="cpu\.busy_loop main\.spin main\.go:[0-9]+" -->
```sh
./library
```

Each finding prints its code, its function and its file and line.

## Expected output

The command above prints one line: the code `cpu.busy_loop`, the function `main.spin` and the line of the loop in `main.go`. The full
report, as it was recorded, is in [output/report.json](output/report.json). The output of the command is in
[output/commands.txt](output/commands.txt).

## Regenerate

```sh
make examples-record EXAMPLE=library
```
