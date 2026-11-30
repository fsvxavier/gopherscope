---
name: go-performance-evidence
description: Investigate or change Go code for CPU, memory, allocation, latency, throughput, contention, goroutine growth, benchmarks, pprof, or execution traces.
---

# Go performance evidence

Use **measure, change, remeasure**. Read [measurement.md](references/measurement.md)
before choosing a profiler or changing synchronization.

1. Define the workload, metric, baseline, and acceptable regression.
2. Capture the smallest relevant benchmark, profile, or trace. Confirm it reflects
   production-like input before assigning a cause.
3. Change one mechanism at a time; preserve behavior and concurrency safety.
4. Re-run the same measurement and relevant tests. Report the delta and variance,
   not a qualitative claim.

Finish only when the claimed improvement has a before/after measurement, or the
investigation explicitly concludes that evidence is insufficient.
