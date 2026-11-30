---
name: go-benchmark-pprof
description: Investigate or optimize Go CPU time, allocations, memory retention, contention, latency, throughput, or a performance regression. Use for benchmarks, pprof, trace, benchstat, or claims that code is slow.
---

# Go benchmarks and profiles

Read [method.md](references/method.md). Define workload, metric, and baseline before touching implementation.

1. Add or find a representative benchmark.
2. Run baseline repeatedly and save output outside source control.
3. Profile CPU, heap, block, mutex, or trace according to the suspected bottleneck.
4. Change one measured mechanism.
5. Re-run the same benchmark and report before/after with variance.

Do not optimize from intuition or a single benchmark run.
