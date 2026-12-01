# problem-rt-sched-latency

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Sixty-four goroutines of CPU work compete for two processors, so each one waits a long time for its turn to run.

## What it shows

The symptom is a service whose requests wait to run: the goroutines are ready to work and wait for a processor, and the latency grows with the load. The planted code is the loop in `churn` in [main.go](main.go), started 64 times by `defect` on GOMAXPROCS 2. The library traces the process for two seconds and reports `rt.sched_latency` when the 99th percentile of the time that a ready goroutine waits for a processor passes `rt.sched_p99` (10 ms). The location is the user function whose ready waits add up to the most time (RFC-0008 §5 R2, BE-F5-013).

## Read the report

The defect is planted in `main.churn`. The report written by `-record` has its finding in `output/report.json`; the commands below read only its `findings` array and its evidence.

<!-- verify expect="rt\.sched_latency" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a developer can act on.

**Title.** The title gives the wait of the ready goroutines: 907 ms at the 99th percentile.

<!-- verify expect="Ready goroutines wait [0-9]+ ms for a processor" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** `location` gives the function `main.churn` and the line 36, which is the work that keeps each goroutine running:

<!-- verify expect="main\.churn" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="s = s\*6364136223846793005" -->
```sh
sed -n '36p' main.go
```

**Evidence.** `runnable_wait_p99` is the 99th percentile of the ready waits, against the threshold of 10 ms; `gomaxprocs` is 2.

<!-- verify expect="runnable_wait_p99" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The corrected version runs one worker less than the processors, so one processor stays free for the goroutines of the session and of the runtime, which would otherwise wait for a processor that the two workers never give up. `output-fixed/report.json` has no finding of this code, and the command below prints nothing:

<!-- verify expect="^$" reject="rt\.sched_latency" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep 'rt\.sched_latency' || true
```

## Run

<!-- verify expect="rt\.sched_latency main\.churn main\.go:[0-9]+" -->
```sh
./problem-rt-sched-latency
```

<!-- verify expect="^$" reject="rt\.sched_latency" -->
```sh
./problem-rt-sched-latency -fixed
```

With `-fixed` the command prints nothing: the measured wait of the corrected version stays below the threshold. The corrected version is not a free pass: the wait depends on the processors that the host gives the process, and it was measured with the machine free (BE-F5-013, RFC-0008 §10.1, 2026-12-01).

## Expected output

The defect prints one finding: `rt.sched_latency`, the function `main.churn` and the line 36 of `main.go`. The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in [output/commands.txt](output/commands.txt). The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

Note on the environment: in a container with a CPU quota lower than the GOMAXPROCS the example fixes (one CPU for GOMAXPROCS 2), the defect still reports `rt.sched_latency` and the corrected version still reports nothing, measured in 10 runs each (RFC-0008 §10.1, 2026-12-01). The latency is real in that case: the pod is undersized.

## Regenerate

```sh
make examples-record EXAMPLE=problem-rt-sched-latency
```
