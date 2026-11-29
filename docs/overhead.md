# Measured cost of collection and analysis

[English](overhead.md) · [Português (Brasil)](overhead.pt-BR.md) · [Español](overhead.es-ES.md)

This document presents the method and the numbers that PRJ-09 §2 and §5 cite (BE-F4-005). The numbers come from a development machine, a Linux VM on WSL2. They serve to compare profiles and recipes with each other and to give the order of magnitude. They are not a production guarantee: production load, hardware, and the process's concurrency change the cost. Each number below comes from `make bench` or from `tools/overhead`, with the command and the machine described in the following sections.

Measurement date: 2026-11-29.

## 1. Machine and version

| Item | Value |
|---|---|
| CPU | Intel(R) Core(TM) i7-10750H CPU @ 2.60GHz |
| Cores | 8 vCPUs visible to the VM (not physical cores); `GOMAXPROCS` = 8 |
| Memory | 15.5 GiB |
| System | linux/amd64, Linux on WSL2 (kernel 6.18), VM shared with the host |
| Go | go1.27.4 (`.tool-versions`); `go.mod` declares `go 1.26.0` |
| benchstat | `golang.org/x/perf/cmd/benchstat@v0.0.0-20260929162123-406019bb8b68`, pinned in the `Makefile` |

There was no intentional load beyond the measurement itself, but the VM shares the hardware with the host, and the difference between the start and the end of each batch shows the noise (section 5).

## 2. How it is measured

### 2.1 Analysis and detection benchmarks

`make bench` runs each package with `go test -run '^$' -bench . -benchmem -timeout 20m -count 10` and saves the raw output; then it runs benchstat. The benchmark is the only exception to `-race` (AGENTS.md §2): the instrumentation distorts the time. `-race` keeps running with `go test -race -timeout 30s -run '^$' -bench . -benchtime 1x ./...`, which checks that each benchmark runs without a race.

Each benchmark loads its data before the loop, `for b.Loop()`, and the loop measures only the operation. Before the loop, each detector benchmark runs once and reports how many findings the test program gives (`findings`), to prove that the rule fires. When the benchmark uses a profile or report fixture, the size appears in the code itself or in section 4.

The numbers below are the **median** of the 10 runs of each benchmark, and the range is the minimum and maximum of the 10 (computed over `docs/overhead/bench.txt`). benchstat shows the mean and the confidence interval; `make bench` prints it at the end, and the output is not saved in the `bench.txt` file.

### 2.2 Collection cost per profile and per recipe: `tools/overhead`

`go run ./tools/overhead` starts a reference service in the process itself (`net/http`, loopback) and sends load at a fixed rate, 300 requests per second with 16 goroutines. The service decodes JSON, allocates a map and a list, and takes the same `sync.Mutex` three times per request, so there is serialization, allocation, and lock contention. The latency of each request is counted from the scheduled instant, not from the send, so that a slow request does not reduce the rate (no coordinated omission).

The measurement has these phases:

- **Warm-up:** 5 s of load, not measured, to open the connections and fill the caches.
- **Baseline:** the same load without a session, 60 s long, measured once per batch, before the first phase. A second 60 s block at the end of the batch measures the drift (`baseline_end`).
- **With session, per recipe:** each of the seven PRJ-04 §4 recipes, in back-to-back sessions for 60 s.
- **With session, per profile:** each of the nine profiles in isolation (`cpu`, `heap`, `allocs`, `block`, `mutex`, `goroutine`, `goroutineleak`, `threadcreate`, `trace`), in back-to-back sessions for 60 s.

Three method points apply to all rows:

1. **A session active all the time is the worst case.** Each phase runs sessions one after another until the end of the window. This gives an occupancy of almost 100%, not the cost of an isolated session. For the instant profiles (`heap`, `allocs`, `goroutine`, `goroutineleak`, `threadcreate`, and the `stuck` recipes), a session lasts milliseconds, so the phase runs thousands of sessions. The cost per session, in the "CPU per session" column, is the calculation over those sessions, and it is the quantity that serves to estimate actual use.
2. **Session window of 5 s.** Each session uses a 5 s window (or the phase duration, if shorter). This differs from the recipes' default (30 s, with a 60 s interval in the pairing of `memory-growth`, `goroutine-growth`, and `full`). The change keeps the phase within 60 s, and the pairing interval stays at half the window.
3. **PRJ-09 §3 limits raised to the phase duration.** A direct `Scope.Run` is not subject to `MinInterval` (the session is not limited, RFC-0012 §5 R2). The maximum CPU and trace windows are raised to `max(default, duration)`, because a 60 s phase would not fit in the default 30 s for the trace.

The columns, measured across the whole process (load and service together):

- **CPU (%)**: CPU time of the process (user and system, all threads, `syscall.Getrusage`) over wall time, as a percentage of one core.
- **Δ CPU (points)**: CPU with session minus CPU without session, in percentage points of one core.
- **p99 and Δ p99 (%)**: tail latency of the load, with and without session.
- **CPU per session (ms)**: (CPU with session − CPU without session × wall time with session / wall time without session) ÷ number of sessions.
- **Peak heap (MB)**: `HeapInuse` of the process, with the largest sample every 1 s.
- **Sessions**: complete sessions during the phase.

### 2.3 Repetitions

`tools/overhead` runs one batch at a time, because each batch takes longer than the 600 s limit of a terminal call. Each complete round has 4 batches: `r1-A` to `r1-D`, `r2-A` to `r2-D`, and `r3-A` to `r3-D`, with 3 to 5 phases each. The whole round takes about 20 min. After the 3 rounds, `go run ./tools/overhead -merge <batches> -out overhead.json` computes the median of each phase across the rounds and the range (minimum and maximum) of the CPU and the p99.

Commands for the 3 rounds, each with `-duration 60s` (example of `r1`):

```bash
go run ./tools/overhead -duration 60s -run r1 -phases cpu-high,memory-growth,latency-low-cpu,gc-latency -out r1-A.json
go run ./tools/overhead -duration 60s -run r1 -phases goroutine-growth,stuck,full -out r1-B.json
go run ./tools/overhead -duration 60s -run r1 -phases cpu,heap,allocs,block,mutex -out r1-C.json
go run ./tools/overhead -duration 60s -run r1 -phases goroutine,goroutineleak,threadcreate,trace -out r1-D.json
```

The first batch of the round (`r1-A`) was redone: the original measurement had no warm-up, and the baseline, taken right at the beginning, came out higher than the phases that followed. The old file was discarded, and the three rounds use the same method.

## 3. Results of `tools/overhead`

> **Warning: the rows with thousands of sessions are not usage cost.** `heap`, `allocs`, `goroutine`, `goroutineleak`, `threadcreate`, and `stuck` appear with +190 to +270 CPU points because the tool repeats the session non-stop (from 1,185 to 29,196 sessions in 60 s). It is an artificial worst case. The real usage cost is **CPU per session × actual sessions**: with one session per minute, `heap` costs 69 ms ÷ 60,000 ms ≈ 0.12 point of one core, `allocs` 0.16, `goroutine` 0.01 (calculated, not measured). The Δ p99 of these rows is also from the worst case; the p99 of real usage was not measured.

Median of 3 rounds per phase, with the range across the rounds. The raw numbers are in `docs/overhead/`: `overhead.json` (the median, with the ranges), the twelve batches `r1-A.json` to `r3-D.json` (each with its own baseline), and `bench.txt` (output of `make bench`).

Batch baseline: CPU 13.8% and p99 1.56 ms at the start; CPU 14.6% and p99 1.59 ms at the end.

| Phase | Type | CPU without session (%) | CPU with session (%) | Δ CPU (points) | p99 without (ms) | p99 with (ms) | Δ p99 (%) | CPU per session (ms) | Peak heap with session (MB) | Sessions | CPU range with session (%) | p99 range with session (ms) |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| cpu-high | recipe | 13.8 | 14.3 | +0.5 | 1.56 | 1.56 | -0.2 | 23.19 | 8.3 | 12 | 13.9–14.9 | 1.55–1.65 |
| memory-growth | recipe | 13.8 | 18.0 | +4.2 | 1.56 | 1.69 | +8.3 | 105.72 | 9.1 | 24 | 18.0–19.8 | 1.67–2.07 |
| latency-low-cpu | recipe | 13.8 | 16.0 | +2.1 | 1.56 | 1.64 | +4.9 | 107.33 | 6.5 | 12 | 15.7–16.1 | 1.60–1.66 |
| gc-latency | recipe | 13.8 | 17.0 | +3.2 | 1.56 | 1.60 | +2.6 | 163.58 | 11.4 | 12 | 16.8–17.3 | 1.56–1.67 |
| goroutine-growth | recipe | 13.5 | 15.4 | +2.0 | 1.56 | 1.57 | +0.9 | 49.43 | 7.1 | 24 | 15.3–15.8 | 1.56–1.65 |
| stuck | recipe | 13.5 | 236.7 | +223.2 | 1.56 | 2.00 | +28.5 | 7.86 | 10.3 | 17,047 | 233.0–237.5 | 1.90–2.03 |
| full | recipe | 13.5 | 18.2 | +4.7 | 1.56 | 1.63 | +4.9 | 484.44 | 14.2 | 6 | 17.9–18.4 | 1.55–1.67 |
| cpu | profile | 13.7 | 14.1 | +0.4 | 1.56 | 1.57 | +0.4 | 20.81 | 8.4 | 12 | 14.1–14.4 | 1.53–1.66 |
| heap | profile | 13.7 | 209.3 | +195.6 | 1.56 | 2.65 | +69.4 | 69.16 | 14.3 | 1,697 | 202.5–210.8 | 1.80–2.80 |
| allocs | profile | 13.7 | 203.4 | +189.7 | 1.56 | 1.87 | +19.8 | 96.08 | 17.1 | 1,185 | 199.9–204.5 | 1.83–1.97 |
| block | profile | 13.7 | 15.1 | +1.4 | 1.56 | 1.58 | +1.0 | 69.71 | 6.4 | 12 | 15.1–15.4 | 1.55–1.67 |
| mutex | profile | 13.7 | 14.8 | +1.1 | 1.56 | 1.57 | +0.4 | 54.80 | 6.3 | 12 | 14.7–15.1 | 1.51–1.61 |
| goroutine | profile | 13.5 | 236.0 | +222.5 | 1.55 | 1.88 | +21.7 | 7.89 | 10.3 | 16,912 | 233.7–242.1 | 1.85–2.58 |
| goroutineleak | profile | 13.5 | 281.5 | +268.0 | 1.55 | 1.80 | +16.3 | 9.48 | 6.4 | 16,971 | 276.9–290.9 | 1.77–1.90 |
| threadcreate | profile | 13.5 | 282.0 | +268.6 | 1.55 | 2.10 | +35.6 | 5.52 | 9.6 | 29,196 | 278.4–289.4 | 1.88–2.89 |
| trace | profile | 13.5 | 16.8 | +3.3 | 1.55 | 1.70 | +9.7 | 166.61 | 11.6 | 12 | 16.5–23.4 | 1.55–2.56 |

## 4. Results of `make bench`

Median of 10 runs. In brackets, the minimum and maximum of the 10.

| Benchmark | Package | Time (ns/op) | Throughput | B/op | allocs/op | Findings |
|---|---|---|---|---|---|---|
| `BenchmarkLoadCPU` | analysis | 85.1 µs [80.7–90.0] | 10.5 MB/s | 94.3 KiB | 571 | – |
| `BenchmarkLoadHeap` | analysis | 69.9 µs [67.2–77.0] | 17.9 MB/s | 77.4 KiB | 376 | – |
| `BenchmarkLoadGoroutine` | analysis | 118.0 µs [110.0–125.6] | 21.0 MB/s | 101.5 KiB | 553 | – |
| `BenchmarkAnalyzeFull` | root | 13.42 ms [12.5–14.6] | 1.74 MB/s | 6.57 MiB | 30,341 | – |
| `BenchmarkDetectCPU` | detector/cpu | 5.79 ms [5.52–6.29] | – | 1.00 MiB | 513 | 1 |
| `BenchmarkDetectMem` | detector/mem | 202 µs [194–220] | – | 136 KiB | 682 | 1 |
| `BenchmarkDetectConc` | detector/conc | 560 µs [549–596] | – | 141 KiB | 4,287 | 1 |
| `BenchmarkDetectIO/goroutine` | detector/ioint | 51.6 µs [49.1–57.0] | – | 82.2 KiB | 537 | 1 |
| `BenchmarkDetectIO/cpu` | detector/ioint | 23.4 µs [22.2–26.5] | – | 13.5 KiB | 96 | 1 |
| `BenchmarkDetectRT` | detector/rt | 5.69 µs [5.55–6.03] | – | 2.1 KiB | 21 | 1 |
| `BenchmarkRenderHTML/problemas=7` | render/html | 970 µs [941–1,047] | – | 285 KiB | 5,674 | – |
| `BenchmarkRenderHTML/problemas=500` | render/html | 43.5 ms [42.3–47.6] | – | 13.6 MiB | 278,176 | – |
| `BenchmarkExportCSV/problemas=7` | render/csv | 165 µs [158–168] | – | 78.6 KiB | 831 | – |
| `BenchmarkExportCSV/problemas=500` | render/csv | 10.7 ms [10.5–11.9] | – | 5.17 MiB | 59,097 | – |
| `BenchmarkExportDOCX/problemas=7` | render/docx | 641 µs [555–751] | – | 301 KiB | 1,624 | – |
| `BenchmarkExportDOCX/problemas=500` | render/docx | 22.4 ms [20.3–25.9] | – | 13.4 MiB | 99,455 | – |
| `BenchmarkSummarize` | tracex | 4.81 ms [4.51–5.03] | 14.2 MB/s | 1.35 MiB | 18,100 | – |
| `BenchmarkSpanPlain` | integrations/otel | 463 ns [456–472] | – | 528 B | 2 | – |
| `BenchmarkSpanLabeled` | integrations/otel | 15.7 µs [15.0–16.6] | – | 1,208 B | 14 | – |

"Findings" is the count of findings the rule gives on the test program; 1 in each detector shows that the benchmark exercises the rule that fires, and not an empty path.

Notes:

- **Analysis per megabyte:** the `testdata` profiles are between 0.9 KB and 12.7 KB (`cpu` 891 B, `heap` 1.25 KB, `goroutine` 2.5 KB, `gcpressure` 12.7 KB). With profiles of this size, the cost is dominated by the fixed cost of each load, and a per-megabyte rate would make a number that is not linear out of the calculation. The only fixture of reasonable size is `mutex-hot.trace` (68 KB), which gives 14.2 MB/s in `Summarize`. A per-megabyte analysis number for profiles of 1 MB or more **was not measured** in this task (section 6).
- **pprof labels of OTel (R8):** each sampled root span costs, in the microbenchmark's accounting, about 15.2 µs more than the span without labels (15.7 µs against 0.46 µs), and 12 more allocations and 680 B more. By direct calculation: 1,000 sampled root spans per second cost about 15 ms of CPU per second, or 1.5% of one core. This holds for this microbenchmark (short span, no exporter, no span processor); a real span with attributes, export, and contention costs more.
- **Report:** rendering 500 problems in HTML takes about 45 times the time of 7 (43.5 ms against 0.97 ms), and the DOCX export with 500 problems takes 22 ms.

## 5. Noise and limits of the method

- **Noise between batches.** The baseline at the start and the one at the end of the same batch differ by up to 1.7 CPU points and 0.1 ms of p99 in the normal rounds. In `r3-D`, the baseline at the end came out at 23.8% CPU against 13.4% at the start, and the `trace` phase of that batch has a high Δ p99 because of it. The median of three rounds and the range show the variation, and the range of `trace` is the widest: 16.5% to 23.4% CPU with session.
- **Low signal in latency.** The p99 of the baseline is between 1.5 and 1.7 ms. In the phases with session it goes up to 2.7 ms at the median and to 2.9 ms in the worst case of a round. A difference of up to about 10% in p99 falls within the method's noise; above that, it only counts if the range between rounds does not cover it.
- **Load and service in the same process.** The measured CPU includes the load and the service, not only the cost of the session. The cost of the service is the same with and without session; the difference is what the session adds.
- **Switch of the request client after the measurements.** The three rounds used `http.Client.Post` for the load. Afterward, to comply with the `archtest` r6 rule (which forbids `http.Client` outside `cmd/gopherscope/pkg/httpclient`), the load now uses `http.Transport.RoundTrip` over the same transport, with the same keep-alive. The difference is what `http.Client` adds (timeout and redirect handling, which do not occur in 200 responses to POST). The rounds were not redone with the new code; a 6 s check with the new code gave 1,800 requests and no errors. If the owner wants the exact number for the current code, the whole round needs a new measurement.
- **Only Linux and macOS.** `syscall.Getrusage` does not exist on Windows, so `tools/overhead` does not compile there. CI runs only on `ubuntu-latest`.
- **Loopback.** The load does not go through the network, so the cost of real I/O does not appear.
- **Instant phases with continuous session.** See section 2.2, point 1. Rows with thousands of sessions are not the cost of one session.
- **No cost target in the corpus.** PRJ-09 says the values are "to be measured", with no limit. The thresholds below are those the owner asked to highlight (section 6), and the decision about them belongs to the owner.

## 6. Pending items for the owner and gaps

- **Highlight threshold.** The deliverable asked to highlight rows above 5% CPU or 10% latency at p99. The word "CPU" has two readings, and the decision about which one applies belongs to the owner. **Reading A, points of one core** (the "%CPU" of `top`; `CPU with session` minus `CPU without session`): it does not depend on the reference load and can be compared with the cost per session × frequency. **Reading B, relative increase** (Δ ÷ CPU without session): it depends on the reference load (the 13.5% baseline is the product of this service at 300 req/s), so the same absolute cost would or would not exceed 5% depending on the load. Proposed reading, without deciding for the owner: use A, on the estimated actual use (cost per session × sessions per minute), and not on the continuous session; under this criterion no row exceeds 1 point with one session per minute, and `full` (484 ms) reaches 0.8 point. Under reading B, `full` at one session per minute would be 0.8 ÷ 13.5 ≈ 6%, above 5%. The lists below are from the continuous session (worst case), not from actual use. In points of one core, these exceed 5 points: `goroutine`, `goroutineleak`, `threadcreate`, `heap`, `allocs`, and `stuck`, all with continuous session. In relative increase over the baseline, these exceed 5%: `full` (+35%), `memory-growth` (+30%), `trace` (+24%), `gc-latency` (+23%), `latency-low-cpu` (+15%), `goroutine-growth` (+15%), `block` (+10%), and `mutex` (+8%), in addition to the six of continuous session. Below 5%, only `cpu-high` (+3.6%) and `cpu` (+2.9%). In p99, these exceed 10%: `heap` (+69%), `threadcreate` (+36%), `stuck` (+29%), `goroutine` (+22%), `allocs` (+20%), and `goroutineleak` (+16%). `trace` (+9.7%) sits at the limit, with a range between rounds of 0% to +67%.
- **Optimization.** It is outside the scope of this task and becomes a new task if the owner decides that the cost is high.
- **Analysis per large profile (megabyte scale).** Not yet measured with profiles of 1 MB or more. The candidate is `detector/rt/testdata/recorded/go1.27/serial.trace` (1.1 MB) for `analysis.Load`, and a recorded `cpu` from a larger test program.
- **Set of nine profiles from a single test program.** `BenchmarkAnalyzeFull` uses only the `cpu` and `allocs` profiles of `gcpressure`, the largest recorded set of one test program among the fixtures. The full set of nine profiles exists only in the live collection of `tools/overhead`, not in the benchmarks.
- **Stop-the-world pause of `goroutine`.** The cost of stopping the world, marked `[não verificado]` in PRJ-09 §2, was not measured separately; what is measured here is the CPU and the p99 with the session active.
