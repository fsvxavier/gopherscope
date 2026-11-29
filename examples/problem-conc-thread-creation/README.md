# problem-conc-thread-creation

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

`readers` goroutines block in raw system calls (max of 200 and 25 times `GOMAXPROCS`), so the runtime creates a system thread for each one.

## What it shows

The symptom is a process whose thread count grows with the number of blocking calls in flight, while its goroutines look idle. The planted code is `block` in [main.go](main.go): a `read` on a raw pipe descriptor with `syscall.Read`, where each call holds its system thread until the pipe is written. The library reads the `threadcreate` profile and reports `conc.thread_creation` when the threads created pass both `GOMAXPROCS` times `threads_factor` and `threads_min` (RFC-0006 §5 R6, ADR-0013).

This finding has no location. The stacks of the `threadcreate` profile are empty (every frame is `0x0`), so the library reports the process as a whole, with the place `(process)`. The check of the example is therefore by code, as `cpu.gc_pressure` is (RFC-0016 §10.1, 2026-11-27 item 1, and RFC-0004 §10.1).

## Read the report

The report written by `-record` has its finding in `output/report.json`; the commands below read its `findings` array only.

<!-- verify expect="conc\.thread_creation" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

A finding has four parts that a junior developer can act on.

**Title.** The title counts the operating system threads the program created: 169, above the expected.

<!-- verify expect="System threads add up to [0-9]+, above the expected" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Where.** this code has no function in its `location`: the rule reads the runtime's thread count, not a frame of your code. The evidence below is the measure that the rule used.

<!-- verify expect="function.{1,4}\x22\x22" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

**Evidence.** `threadcreate_total` is 169 against the threshold of 80, with `gomaxprocs` at 8. The threads come from blocking calls that leave the Go scheduler, so the code to read is the one that makes them.

<!-- verify expect="metric.{1,5}threadcreate_total" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Fix.** The catalog suggests that the fix puts a semaphore around the cgo calls and the bulk file I/O, and reviews the use of `runtime.LockOSThread`. `output-fixed/report.json` has no finding of this code:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'conc\.thread_creation' || true
```

## Run

<!-- verify expect="conc\.thread_creation \(process\)" -->
```sh
./problem-conc-thread-creation
```

<!-- verify expect="^$" reject="conc\.thread_creation" -->
```sh
./problem-conc-thread-creation -fixed
```

With `-fixed` the command prints nothing: the readers go through the network poller of `os.File`, which parks each goroutine without a thread.

## Expected output

The defect prints one finding: `conc.thread_creation` at `(process)`, because the profile has no user frame to name. The report of the defect is in [output/report.json](output/report.json), and the output of the commands is in [output/commands.txt](output/commands.txt).

The example waits until the runtime has created the threads of the readers before the session starts, so the snapshot counts them. The count of the profile is the total since the process started, and the wait stops when the threads of this example are three quarters of `readers` above the count before them (150 with 200 readers), which clears both thresholds: threads_min (100) and GOMAXPROCS times threads_factor (10). The readers are released after the session.

The correction is the diff from `syscall.Read(fd, ...)` on a raw descriptor to `f.Read(...)` on an `os.File` made by `os.Pipe`: the file is non-blocking, the network poller parks the goroutine, and no thread waits in the kernel.

The report of the corrected version is in [output-fixed/report.json](output-fixed/report.json).

## Regenerate

```sh
make examples-record EXAMPLE=problem-conc-thread-creation
```
