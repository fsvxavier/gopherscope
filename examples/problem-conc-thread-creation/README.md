# problem-conc-thread-creation

`readers` goroutines block in raw system calls (max of 200 and 25 times `GOMAXPROCS`), so the runtime creates a system thread for each one.

## What it shows

The symptom is a process whose thread count grows with the number of blocking calls in flight, while its goroutines look idle. The planted code is `block` in [main.go](main.go): a `read` on a raw pipe descriptor with `syscall.Read`, where each call holds its system thread until the pipe is written. The library reads the `threadcreate` profile and reports `conc.thread_creation` when the threads created pass both `GOMAXPROCS` times `threads_factor` and `threads_min` (RFC-0006 §5 R6, ADR-0013).

This finding has no location. The stacks of the `threadcreate` profile are empty (every frame is `0x0`), so the library reports the process as a whole, with the place `(process)`. The check of the example is therefore by code, as `cpu.gc_pressure` is (RFC-0016 §10.1, 2026-11-27 item 1, and RFC-0004 §10.1).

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
