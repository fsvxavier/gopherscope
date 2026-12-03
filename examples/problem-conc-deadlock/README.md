# problem-conc-deadlock

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Two goroutines take two mutexes in opposite orders and stay blocked on each other, and fifty more wait for the first mutex behind them.

## What it shows

The symptom is a set of requests that never finish while the process is up, all waiting on the same lock. The planted code is in [main.go](main.go): `deadlock` starts one goroutine that takes `a` then `b` and another that takes `b` then `a`, so each holds the mutex the other needs. Fifty goroutines started by `deadlock` wait for `a` in `wait`. The library reads the goroutine dump and reports `conc.deadlock` for the group that waits longest, when the share of application goroutines in a synchronization wait passes `stuck_fraction` (RFC-0006 §5 R3, ADR-0013).

## Read the report

The defect of this example is planted in `main.wait`. The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="conc\.deadlock" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title says every goroutine of the program is stuck waiting on a lock.

<!-- verify expect="100% of the goroutines are stuck waiting" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.wait`, the file `main.go` and the line 32, which is the line that takes the first lock of a pair, the wait that never returns:

<!-- verify expect="main\.wait" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="a\.Lock\(\)" -->
```sh
sed -n '32p' main.go
```

**Evidence.** `stuck_fraction` is 1 against the threshold of 0.5: all the goroutines of the snapshot are parked on a lock.

<!-- verify expect="metric.{1,5}stuck_fraction" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The catalog suggests that the fix takes the locks in one order, defers each `Unlock` right after its `Lock`, and does no I/O while a lock is held. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'conc\.deadlock' || true
```

## Run

<!-- verify expect="conc\.deadlock main\.wait main\.go:[0-9]+" -->
```sh
./problem-conc-deadlock
```

<!-- verify expect="^$" reject="conc\.deadlock" -->
```sh
./problem-conc-deadlock -fixed
```

With `-fixed` the command prints nothing: every goroutine takes `a` before `b`, so each ends and none stays blocked.

## Expected output

The defect prints one finding: `conc.deadlock`, the function `main.wait` and the line of its `Lock` in `main.go`. The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in [output/commands.txt](output/commands.txt).

The example runs the library with `conc.stuck_min_minutes` set to 0 instead of the default 1. The runtime writes the minutes a goroutine has waited only after a garbage collection has scanned it, and a snapshot taken at once has none, so the default would count nothing. With 0 the rule checks the shape of the problem: the share of goroutines stuck in a synchronization, and the group that waits. The minutes themselves are proved by the recorded fixtures of `detector/conc` (RFC-0006 §10.1), not by this example.

The correction is the diff from `a.Lock(); b.Lock()` in one goroutine and `b.Lock(); a.Lock()` in the other to the same order in all of them, `a` then `b`: no goroutine waits for a mutex that another one holds for good.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

The goroutines of the defect are not released. Go lets a goroutine unlock a mutex that another one locked, so a release is possible in principle, but an `Unlock` from outside the pair leaves the pair's own `Unlock` calls unbalanced, and an unbalanced `Unlock` is a fatal error (`sync: unlock of unlocked mutex`). So the goroutines stay blocked until the process ends, which this example accepts. The test runs the defect in a child process for that reason, so the goroutines of the defect never show in the dump of the test that checks the corrected version, whatever the order of the tests (`-count`, `-shuffle`).

## Regenerate

```sh
make examples-record EXAMPLE=problem-conc-deadlock
```
