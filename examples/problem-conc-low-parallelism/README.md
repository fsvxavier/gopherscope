# problem-conc-low-parallelism

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Sixteen workers each take one global lock before a short step of work, so only one of them runs at a time and the processors stay almost idle.

## What it shows

The symptom is a service with many cores that uses only a fraction of them while it is busy. The planted code is the lock in `work` in [main.go](main.go): every worker calls `mu.Lock()` on the same `sync.Mutex`, so the sixteen workers queue behind it. The library traces the process for two seconds and reports `conc.low_parallelism` when the processor use `u = ProcBusy / (Duration × Procs)` is below `conc.parallel_min_util` (0.30) and one user synchronization point holds more than `conc.parallel_wait_share` (0.50) of the blocked time. That point is the location (RFC-0008 §5 R3, ADR-0013).

## Read the report

The defect is planted in `main.work`. The report written by `-record` has its finding in `output/report.json`; the commands below read only its `findings` array and its evidence.

<!-- verify expect="conc\.low_parallelism" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a developer can act on.

**Title.** The title gives the idle share of the processors while the service is under load: 86% idle.

<!-- verify expect="Processors are [0-9]+% idle under load" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.work`, the file `main.go` and the line 60, which is the lock that every worker waits for:

<!-- verify expect="main\.work" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="mu\.Lock\(\)" -->
```sh
sed -n '60p' main.go
```

**Evidence.** `utilization` is 0.1387 of the processors, against the threshold of 0.30; `wait_share` is 0.8728 of the blocked time on that lock, against 0.50. `idle_share` is 1 minus the utilization: 0.8613.

<!-- verify expect="utilization" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** Each worker gets its own lock, so the steps of different workers no longer wait for each other. `output-fixed/report.json` has no finding of this code, and the command below prints nothing:

<!-- verify expect="^$" reject="conc\.low_parallelism" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep 'conc\.low_parallelism' || true
```

## Run

<!-- verify expect="conc\.low_parallelism main\.work main\.go:[0-9]+" -->
```sh
./problem-conc-low-parallelism
```

<!-- verify expect="^$" reject="conc\.low_parallelism" -->
```sh
./problem-conc-low-parallelism -fixed
```

With `-fixed` the command prints nothing: the processors are busy enough, so the rule does not fire.

The example fixes GOMAXPROCS at 16 before the trace starts and puts the previous value back after the load ends, so the trace reads the same value on every machine. The session runs only the load of this example. In BE-F5-005 (examples/otel-demo), a GC load in the same window took the use to 0.285 to 0.299 against 0.30, which is why this example has a session of its own.

## Expected output

The defect prints one finding: `conc.low_parallelism`, the function `main.work` and the line 60 of `main.go`. The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in [output/commands.txt](output/commands.txt).

The correction is the diff from one `sync.Mutex` shared by all the workers to one `sync.Mutex` per worker (`var own sync.Mutex` inside each goroutine). The work of one step is the same; only the lock changes, so the workers run in parallel. The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-conc-low-parallelism
```
