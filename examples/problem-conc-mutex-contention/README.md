# problem-conc-mutex-contention

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Sixteen workers take one mutex, and the one that holds it sleeps before it unlocks, so the others queue behind it for most of the window.

## What it shows

The symptom is latency that grows with the number of requests in flight, while the CPU stays low: the goroutines wait on the lock, not on the work. The planted code is `critical` in [main.go](main.go): it sleeps 2 ms while it holds the mutex, and its `Unlock` is the line the report points to. The library takes the delta of the mutex profile over the window and reports `conc.mutex_contention` for each place where the accumulated wait per second of window passes `mutex_wait_ratio` (RFC-0006 §5 R4, ADR-0013). The text of the finding says that the line is the `Unlock`, and that the critical section ends there.

## Read the report

The defect of this example is planted in `main.critical`. The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="conc\.mutex_contention" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title gives the time the goroutines waited for the mutex in the window: up to 30 s.

<!-- verify expect="Mutex waiting adds up to [0-9]+ s in the window" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.critical`, the file `main.go` and the line 37, which is the line that releases the mutex after it sleeps while holding it, so the other workers queue behind it:

<!-- verify expect="main\.critical" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="mu\.Unlock\(\)" -->
```sh
sed -n '37p' main.go
```

**Evidence.** `wait_ratio` is 14.98 against the threshold of 0.5, and `contentions` counts 929 times that a goroutine had to wait for the lock.

<!-- verify expect="metric.{1,5}wait_ratio" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The catalog suggests that the fix shortens the critical section, shards the lock by key and uses `sync/atomic` for counters and flags. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'conc\.mutex_contention' || true
```

## Run

<!-- verify expect="conc\.mutex_contention main\.critical main\.go:[0-9]+" -->
```sh
./problem-conc-mutex-contention
```

<!-- verify expect="^$" reject="conc\.mutex_contention" -->
```sh
./problem-conc-mutex-contention -fixed
```

With `-fixed` the command prints nothing: the sleep is outside the lock, and the lock covers only the update, so the workers rarely wait for it.

## Expected output

The defect prints one finding: `conc.mutex_contention`, the function `main.critical` and the line of its `Unlock` in `main.go`. The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in [output/commands.txt](output/commands.txt).

The example turns the mutex profile on, at every contention, before its workers start, and puts it back to 0 when the scenario ends. The reason is an ordering in the library. The window of a mutex profile turns the fraction on when it starts, after the workers are already contending (`collector/contention.go:84-90`, `110-113`), and a wait that was already queued before the fraction was on is not sampled (RFC-0006 §10.1, 2026-11-27, BE-F1-018). Whether the window records any wait then depends on the scheduler, so the example sets the fraction itself. The library keeps a fraction that the application has set (ADR-0006 §3), so the library itself does not change.

The correction is the diff from `mu.Lock(); time.Sleep(hold); mu.Unlock()` to `time.Sleep(hold); mu.Lock(); n.Add(1); mu.Unlock()`: the wait stays outside the critical section, and the section is only the update.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-conc-mutex-contention
```
