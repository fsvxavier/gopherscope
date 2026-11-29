# library

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

The library example uses the public API of GopherScope in its smallest form: `New`, `Run` and the JSON report of one CPU session.

## What it shows

`gopherscope.New` builds a `Scope` with the language of the text, and `Scope.Run` collects a CPU profile for two seconds and returns
the report (RFC-0001 §4.1, ADR-0001). The program plants a busy loop in its own `main` package, in the function `spin`. The library
excludes the frames of its own module and keeps the frames of this one, so the loop shows as `cpu.busy_loop` on its line (RFC-0003 §5
R2 and R7, RFC-0004 §5 R6).

## Integrate in 3 steps

The integration is three calls, written out in `scenario` in `main.go`:

1. Create the `Scope` with `gopherscope.New`, with the language of the text. Without `WithAuthorizer` it needs no authorizer: the
   library has no API of its own, and nothing is served.
2. Run one session with `Scope.Run` and a `collector.Recipe`: the window, and the kinds of profile to collect. `Run` returns the report.
3. Read the report: its `Findings` are the problems, each with its code, its function, its file and its line. `exampletest.Record` writes
   the JSON and the page of the example; a service writes the JSON with `json.Marshal`.

```go
s, err := gopherscope.New(gopherscope.WithLang("en-US"))
r, err := s.Run(context.Background(), collector.Recipe{Name: "library", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
for _, f := range r.Findings { fmt.Println(f.Code, f.Location.Function, f.Location.File, f.Location.Line) }
```

## Read the report

The defect of this example is the busy loop `spin` in `main.go`. The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="cpu\.busy_loop" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title gives the CPU that the loop uses with no blocking: 776% of a core, on the spinners of all the cores.

<!-- verify expect="Busy loop with no blocking uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.spin`, the file `main.go` and the line 28, which is the line that runs the arithmetic of the loop body, the busy wait that never blocks:

<!-- verify expect="main\.spin" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="n = n\*6364136223846793005" -->
```sh
sed -n '28p' main.go
```

**Evidence.** `core_fraction` is 7.755 against the threshold of 0.9: the value is summed over the spinners, one per core, so it can be larger than 1.

<!-- verify expect="metric.{1,5}core_fraction" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The fix replaces the busy wait with a blocking channel, a `sync.Cond` or a `time.Ticker`, and respects the context. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu.busy_loop' || true
```

## Run

<!-- verify expect="cpu\.busy_loop main\.spin main\.go:[0-9]+" -->
```sh
./library
```

Each finding prints its code, its function and its file and line.

## Expected output

The command above prints one line: the code `cpu.busy_loop`, the function `main.spin` and the line of the loop in `main.go`. The full
report is in [output/report.json](output/report.json). The output of the command is in [output/commands.txt](output/commands.txt).

## Regenerate

```sh
make examples-record EXAMPLE=library
```
