# problem-conc-goroutine-leak

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Goroutines are started at a steady pace and each one stays blocked on a send that nothing receives, so their count grows with the window.

## What it shows

The symptom is a process whose goroutine count keeps rising while the service is up. The planted code is `send` in [main.go](main.go): a goroutine that sends on an unbuffered channel that no goroutine receives, started once every 5 ms by `leak`. The library takes two snapshots of the goroutine profile one second apart and reports `conc.goroutine_leak` for the group of goroutines that stack at the same line, when the growth between them passes `leak_min_growth` and the final count passes `leak_min_count` (RFC-0006 §5 R2, ADR-0013). The pair of snapshots is the only evidence used here: the runtime leak profile is not needed.

## Read the report

The defect of this example is planted in `main.send`. The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="conc\.goroutine_leak" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title counts the goroutines that pile up between the two snapshots: 193 more.

<!-- verify expect="Goroutines pile up: [0-9]+ more between snapshots" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.send`, the file `main.go` and the line 27, which is the line that sends on a channel nobody receives, so the goroutine stays blocked after the window ends:

<!-- verify expect="main\.send" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="ch <- 1" -->
```sh
sed -n '27p' main.go
```

**Evidence.** `growth` is 193 goroutines between the two snapshots, against the threshold of 50. `goroutines_first` and `goroutines_second` show the count at each snapshot.

<!-- verify expect="metric.{1,5}growth" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The catalog suggests that the fix gives every goroutine a way out: a cancellable context in each `select`, and a sender that closes the channel. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'conc\.goroutine_leak' || true
```

## Run

<!-- verify expect="conc\.goroutine_leak main\.send main\.go:[0-9]+" -->
```sh
./problem-conc-goroutine-leak
```

<!-- verify expect="^$" reject="conc\.goroutine_leak" -->
```sh
./problem-conc-goroutine-leak -fixed
```

With `-fixed` the command prints nothing: the goroutines leave before the second snapshot, so there is no growth to report.

## Expected output

The defect prints one finding: `conc.goroutine_leak`, the function `main.send` and the line of the send in `main.go`. The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in [output/commands.txt](output/commands.txt).

The correction is the diff from `make(chan int)` to `make(chan int, 1)`: the channel has room for the one value, so the send completes and the goroutine ends before the next step. Nothing stays blocked, so the second snapshot does not grow. The buffer is right here because there is one send and the value is not needed after it. With several sends, or a receiver that may be gone, a buffer only postpones the block: use a `select` with `ctx.Done()` on the send, or guarantee that a receiver exists.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

The example releases the goroutines of the defect after the window, so the test and the program end with the goroutine count they started with.

## Regenerate

```sh
make examples-record EXAMPLE=problem-conc-goroutine-leak
```
