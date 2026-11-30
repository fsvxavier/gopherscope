---
name: go-concurrency-safety
description: Change or review concurrent Go code involving goroutines, channels, mutexes, atomics, context cancellation, shutdown, races, leaks, or backpressure.
---

# Go concurrency safety

Use an **ownership map** before editing: list each goroutine, its owner, its stop
signal, resources it owns, and who closes each channel. Read
[checks.md](references/checks.md) for edge cases.

1. Trace every goroutine from creation to termination. Make the termination path
   explicit through `context`, channel closure, or a bounded wait.
2. Identify shared mutable state. Use one synchronization mechanism with a clear
   invariant; do not add `atomic` before measuring contention.
3. Add or update the smallest deterministic test that proves termination or the
   protected invariant. Avoid time-based polling as the correctness mechanism.
4. Run `go test -race ./...` when the repository supports it; otherwise run the
   narrowest affected package with `-race` and state the limitation.

Finish only when every started goroutine has an owner and exit condition, channel
closure ownership is unambiguous, and the relevant race check passes.
