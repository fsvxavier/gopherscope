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
- **No cost target in the corpus.** PRJ-09 sets no limit. On 2026-11-29 the owner decided reading A (points of one core) for the 5% limit, and that the p99 of 10% not met by the trace goes to an F5 task before v1. The measurements and the verdicts by phase are in section 7.1.

## 6. Pending items for the owner and gaps

- **Highlight threshold.** The deliverable asked to highlight rows above 5% CPU or 10% latency at p99. The word "CPU" has two readings. **Decided by the owner on 2026-11-29: reading A.** The relative reading B is not decided. **Reading A, points of one core** (the "%CPU" of `top`; `CPU with session` minus `CPU without session`): it does not depend on the reference load and can be compared with the cost per session × frequency. **Reading B, relative increase** (Δ ÷ CPU without session): it depends on the reference load (the 13.5% baseline is the product of this service at 300 req/s), so the same absolute cost would or would not exceed 5% depending on the load. Under the decided reading A, applied to the estimated actual use (cost per session × sessions per minute), and not on the continuous session; under this criterion no row exceeds 1 point with one session per minute, and `full` (484 ms) reaches 0.8 point. Under reading B, `full` at one session per minute would be 0.8 ÷ 13.5 ≈ 6%, above 5%. The lists below are from the continuous session (worst case), not from actual use. In points of one core, these exceed 5 points: `goroutine`, `goroutineleak`, `threadcreate`, `heap`, `allocs`, and `stuck`, all with continuous session. In relative increase over the baseline, these exceed 5%: `full` (+35%), `memory-growth` (+30%), `trace` (+24%), `gc-latency` (+23%), `latency-low-cpu` (+15%), `goroutine-growth` (+15%), `block` (+10%), and `mutex` (+8%), in addition to the six of continuous session. Below 5%, only `cpu-high` (+3.6%) and `cpu` (+2.9%). In p99, these exceed 10%: `heap` (+69%), `threadcreate` (+36%), `stuck` (+29%), `goroutine` (+22%), `allocs` (+20%), and `goroutineleak` (+16%). `trace` (+9.7%) sits at the limit, with a range between rounds of 0% to +67%.
- **Optimization.** It is outside the scope of this task and becomes a new task if the owner decides that the cost is high.
- **Analysis per large profile (megabyte scale).** Measured in section 7 (synthetic pprof of 1.28 MB, and the two recorded traces of 1.39 MB and 1.80 MB).
- **Set of nine profiles from a single test program.** `BenchmarkAnalyzeFull` uses only the `cpu` and `allocs` profiles of `gcpressure`, the largest recorded set of one test program among the fixtures. The full set of nine profiles exists only in the live collection of `tools/overhead`, not in the benchmarks.
- **Stop-the-world pause of `goroutine`.** Measured in section 7.

- **Owner decision (2026-11-29): the 5% limit of PRJ-09 §2 is read in points of one core, over real use.** The 10% p99 candidate stays relative and is not met by the trace in round r3 (section 7.1); that item goes to an F5 task before v1. The verdict by phase and round, with the drift of each round, is in section 7.1; the relative reading (B) is listed there for reference and is not decided.

## 7. Measurements closed in BE-F4-008 (v1.0.0 gate)

These are the three items that were open in section 6. Task BE-F4-008 measured them ([Arch/Plano/Backend/Tarefas/F4/BE-F4-008.md](../Arch/Plano/Backend/Tarefas/F4/BE-F4-008.md)). Raw data: `docs/overhead/uso-r1.json`, `docs/overhead/stw-goroutine.txt`, `docs/overhead/large-analysis.txt`, `docs/overhead/large-trace.txt`. Same machine as section 1; the process ran alone, with no other test suite running.

### 7.1 Real-use cost (phases `uso-cpu` and `uso-trace` of `tools/overhead`)

The phases use the default window of each profile and start a session once per `DefaultLimits().MinInterval` (60 s, PRJ-09 §3), not back to back. Each phase is 120 s, with 2 sessions. Three rounds were run one after another on an idle machine (`uso-r1`, `uso-r2`, `uso-r3`, 2026-11-29). Each round is a batch: baseline, the two phases, and the final baseline. The **drift** of a round is the final baseline minus the initial one, in CPU points and in p99.

| Round | Phase | CPU without (%) | CPU with (%) | Δ CPU (points) | p99 without (ms) | p99 with (ms) | Δ p99 | Drift of the round (CPU points / p99) |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| r1 | `uso-cpu` (window 30 s) | 15.99 | 16.47 | +0.47 | 1.603 | 1.666 | +3.9% | +4.7 / +43% |
| r1 | `uso-trace` (window 5 s) | 15.99 | 20.52 | +4.53 | 1.603 | 1.760 | +9.7% | +4.7 / +43% |
| r2 | `uso-cpu` | 19.02 | 21.67 | +2.65 | 1.636 | 2.580 | +57.7% | +6.0 / +67% |
| r2 | `uso-trace` | 19.02 | 19.45 | +0.44 | 1.636 | 1.978 | +20.9% | +6.0 / +67% |
| r3 | `uso-cpu` | 18.11 | 18.22 | +0.11 | 1.688 | 1.626 | −3.7% | +1.0 / −5% |
| r3 | `uso-trace` | 18.11 | 18.56 | +0.45 | 1.688 | 2.233 | +32.3% | +1.0 / −5% |

Range over the three rounds: CPU Δ of `uso-cpu` from +0.11 to +2.65 (median +0.47); of `uso-trace` from +0.44 to +4.53 (median +0.45). p99 Δ of `uso-cpu` from −3.7% to +57.7%; of `uso-trace` from +9.7% to +32.3%. Per-round raw files: `docs/overhead/uso-r1.json`, `uso-r2.json`, `uso-r3.json`.

**Outlier in CPU per session.** The +4.53 of `uso-trace` in r1 comes with a CPU per session of 2,719 ms (computed as in section 2.2: (CPU with − CPU without × wall with ÷ wall without) ÷ sessions). The same phase has 262 ms in r2 and 269 ms in r3, about ten times less. I did not find a cause in the data. `uso-cpu` also varies a lot between rounds (284, 1,593 and 64 ms per session). The per-session cost is therefore not stable across rounds, and the median (+0.45 points for `uso-trace`) is the representative reading, not the maximum.

**Verdict by phase, under the reading decided by the owner (2026-11-29): the 5% limit is read in points of one core, over real use (section 6).**

- **CPU, 5 points: met in the three rounds, for both phases.** The highest Δ is +4.53 (`uso-trace`, r1). Each Δ is inside the drift of its own round, so the result is "below 5 points" and it cannot be separated from the noise of this method.
- **p99, candidate limit of 10% (section 6): not met by `uso-trace` in r3** (+32.3%) and exceeded by it in r2 (+20.9%) and by `uso-cpu` in r2 (+57.7%). The r2 cases are inside that round's drift (+67%). The r3 case is **not** explained by drift (−5%). The p99 limit is relative, because p99 has no points of one core; the owner decided that it is investigated in an F5 task before v1.

For reference only, the relative CPU increase (reading B, not decided) is +28% (`uso-trace` r1), +2.3% (`uso-trace` r2), +2.5% (`uso-trace` r3), +2.9% (`uso-cpu` r1), +13.9% (`uso-cpu` r2) and +0.6% (`uso-cpu` r3).

### 7.2 Stop-the-world pause of a `goroutine` session

`BenchmarkGoroutineSessionSTW` (`tools/overhead/stw_test.go`) runs one session of the `goroutine` kind through the public `Scope.Run`, with 1k, 10k and 100k goroutines alive, read from `/sched/pauses/total/other:seconds` before and after 20 operations. The histogram only gives buckets: each row shows the lower and upper bound of the total pause time per operation. Command: `go test -run '^$' -bench 'GoroutineSessionSTW|GoroutineControlSTW' -benchtime 20x -count 3 ./tools/overhead`. Three runs, the ranges are the minimum and maximum of the three.

| Goroutines alive | Time per session (ms) | Pauses per session | Pause total, lower bound (ms) | Pause total, upper bound (ms) |
|---:|---:|---:|---:|---:|
| 1 000 | 10.9 to 11.6 | 3.1 | 2.23 to 2.39 | 2.66 to 2.89 |
| 10 000 | 130 to 135 | 5.1 | 67.1 to 72.1 | 80.5 to 86.0 |
| 100 000 | 1 584 to 1 839 | 9.1 | 1 075 to 1 271 | 1 310 to 1 524 |

The control with no session (`BenchmarkGoroutineControlSTW`) gives 0.1 pauses per operation, that is 2 pauses per run of 20 operations, and under 0.04 ms per operation: the harness contributes almost nothing. **At 100 000 goroutines a session stops the world for about 1.1 to 1.5 s, which is most of its 1.6 to 1.8 s duration.** That is above the warning threshold of the page (PRJ-09 §2). The number of pauses per session (3, 5, 9) was observed, not broken down by stop; the profile takes the concurrent path and the `debug=2` dump, both of which stop the world (`runtime/mprof.go`).

- **Pause of the `goroutine` profile with 100,000 goroutines (warning, registered 2026-11-29).** One goroutine session stops the world for about 1.1 to 1.5 s, most of its 1.6 to 1.8 s duration (section 7.2). Collecting `goroutine` with that many goroutines alive is costly for the service; the page already warns above 100,000 (PRJ-09 §2).

### 7.3 Analysis of profiles of 1 MB or more

No recorded `.pprof` fixture reaches 1 MB. Two inputs were measured, and they are not the same thing:

- **`analysis.Load` on a synthetic cpu profile of 1,278,476 bytes** (`analysis/analysis_large_benchmark_test.go`, built in memory with `github.com/google/pprof/profile`; 60 000 samples, 12 frames each, 2 000 functions). Five runs of five operations: 361 to 380 ms per operation (median 370 ms), 3.4 to 3.5 MB/s, 281 MB and 2.71 M allocations per operation. It is synthetic: it measures the parser at this scale, not the shape of a real program.
- **`tracex.Summarize` on the two recorded traces of 1 MB or more** of `detector/rt` (`tracex/tracex_benchmark_test.go`, `BenchmarkSummarizeMegabyte`). Five runs of ten operations each:

| Trace | Size | Time per operation (ms) | Throughput (MB/s) |
|---|---:|---:|---:|
| `serial.trace` (go1.27) | 1.39 MB | 119.8 to 131.4 (median 125) | 10.6 to 11.6 |
| `gcheavy.trace` (go1.27) | 1.80 MB | 72.7 to 79.7 (median 76) | 22.6 to 24.8 |

`analysis.Load` does not parse a trace: it keeps the bytes for `tracex` (`analysis/bundle.go`), so the trace cost is the `tracex` cost above. A recorded `.pprof` of 1 MB or more is still missing from the fixtures; the synthetic profile covers the parser, not a real recording.

### 7.4 p99 of `uso-trace` measured again with drift control (BE-F5-010, 2026-12-01)

Task BE-F5-010 measured the p99 of `uso-trace` again, under the owner's decision of 2026-11-29 (section 7.1). Method: each segment lasts 90 s, not 120 s, so five rounds of two phases fit under the 600 s cap of one shell command. A round runs `-interleave -phases uso-cpu,uso-trace -duration 90s`: base, `uso-cpu`, base, `uso-trace`, base, at 300 requests per second and 16 workers (section 2.2). Each phase is read against the baseline just before it. The drift of a round is the change of the baseline p99 from its first baseline to its last (`drift_p99_pct`); a round above 5% is discarded and repeated (`discarded`). Each segment has about 27 000 requests, which is the sample of its p99 (`requests` in the JSON). Nothing else ran during the measurement. The rounds are `docs/overhead/uso-trace-r1.json` to `uso-trace-r5.json` (each with its `.md`); the log of each round, with the sessions, is `docs/overhead/diag/sessoes-r1.log` to `sessoes-r5.log`.

Attempts: five, and the five were accepted; none was discarded.

| Round | Drift of p99 (%) | Δ p99 `uso-trace` (%) | Δ p99 `uso-cpu` (%) | CPU per session `uso-trace` (ms) | CPU per session `uso-cpu` (ms) |
|---|---:|---:|---:|---:|---:|
| r1 | 0.69 | −0.1 | −1.3 | −354 | 187 |
| r2 | 3.94 | −0.0 | −3.3 | −43 | 23 |
| r3 | 0.68 | +2.2 | −1.6 | 55 | 648 |
| r4 | 3.22 | −1.1 | +0.1 | 224 | 671 |
| r5 | 1.85 | +3.0 | +0.0 | 136 | −16 |

- **p99 of `uso-trace`:** Δ per round from −1.1% to +3.0%, median −0.0%. The median of the rounds, by `-merge` (median of the p99 without and with session), is 1.63 ms without and 1.66 ms with: **+1.9%**, below the candidate limit of 10%. The two readings differ because one takes the median of each round's Δ and the other the median of each column; both are in the JSON files.
- **CPU per session of `uso-trace`:** minimum −354 ms (r1), maximum +224 ms (r4), median +55 ms. **`uso-cpu`:** minimum −16 ms (r5), maximum +671 ms (r4), median +187 ms. Δ CPU of `uso-trace` per round from −0.8 to +0.5 points, median +0.0 points.
- **Why the CPU per session is noisy:** it subtracts from the CPU of a phase the CPU of its adjacent baseline. The noise of that difference is about one point of a core, and the cost of a session is 0.1 to 0.3 points, so the estimate can be negative. This method does not resolve the CPU per session; the profile below gives the cost.
- **Sessions:** the session logs give 5 067.9 to 5 089.2 ms of wall time for `uso-trace` (10 sessions) and 30 014.0 to 30 031.7 ms for `uso-cpu` (10 sessions), with no outlier. Command: `grep "sessão uso-trace" docs/overhead/diag/sessoes-r*.log`.

**Profiles (diagnostic run, outside the five rounds).** Command: `overhead -duration 90s -phases uso-trace -profile <prefix> -run diag-d1 -out diag.json`, with the binary of `go build ./tools/overhead`, alone on the machine. Each segment has a CPU and a block profile: `docs/overhead/diag/cpu-00-base.pprof`, `cpu-01-uso-trace.pprof`, `cpu-02-base.pprof` and `block-00-base.pprof`, `block-01-uso-trace.pprof`, `block-02-base.pprof` (2 to 44 KB each), with the text of each in `*.top.txt`. The run record is `diag.json` and `diag.md`; the session log is `sessoes-diag.log`.

- **Samples over the 90 s:** 13.10 s in the first baseline (`go tool pprof -top -unit=ms docs/overhead/diag/cpu-00-base.pprof`, line "Total samples"), 12.77 s in the session segment (`cpu-01-uso-trace.pprof`), and 14.11 s in the second baseline (`cpu-02-base.pprof`). The two baselines differ by 1.0 s from each other, so the 0.33 s difference of the session segment is inside the variation of this method.
- **CPU of the session:** 190 ms of CPU under `main.pacedLoop`, about 95 ms per session (2 sessions). Command: `go tool pprof -top -cum -focus=pacedLoop -unit=ms docs/overhead/diag/cpu-01-uso-trace.pprof`, saved in `cpu-01-session-focus.txt`. All of it is in `Scope.Run`, `analysis.Bundle.readTrace`, `tracex.Summarize` and `detector.Run`. The control, the same focus on the first baseline, has no samples (`cpu-00-focus-check.txt`). No frame of `collector.collectTrace` or of `runtime/trace` appears above the profile's threshold.
- **Difference with and without the session:** `go tool pprof -top -unit=ms -diff_base docs/overhead/diag/cpu-00-base.pprof docs/overhead/diag/cpu-01-uso-trace.pprof`, saved in `cpu-diff-01-vs-00.txt`. The largest moves are in idle waiting of threads: `syscall/linux.Syscall6` −3.7% and `runtime.futex` +2.9% of the 13.10 s of the base. In the decoding of the load's JSON (`consumeValue`) the difference is 1.6% cumulative. A correction to an earlier draft: this section said that the difference was under 0.5% of the total; the output shows up to 3.7%, and the resolution is stated here as it is.
- **Resolution:** differences of 1.6% to 3.7% of the samples, between two runs, are the noise floor of this profile. A cost of the runtime trace below about 2% to 4% of the CPU would not appear here.
- **Block profile:** `runtime.chanrecv2`, the load workers waiting for their ticks, is 85.13%, 84.36% and 84.15% of the blocked time in the three segments. Command: `go tool pprof -top -unit=ms docs/overhead/diag/block-01-uso-trace.pprof` (and the other two). No event of the session stands out.

**Hypotheses, with the profile:**

- **H1, cost of the runtime with the trace enabled:** not confirmed at the resolution of this profile (above). No frame of the runtime trace appears above the threshold, and the CPU of the request goroutines moves by less than the noise floor.
- **H2, cost of the library (buffer, copy, analysis):** the session's CPU is in the analysis (`tracex` and detectors), about 95 ms per session, and not in the copy of the buffer. It does not show as a p99 change beyond noise (median +1.9%). It was not changed: the cost is small, there is no p99 gain to measure, and `collector/` and `tracex/` were not touched. If the owner wants a lower CPU per session, the analysis of `tracex` is the place to look.

**Atypical value of BE-F4-008 (2 719 ms per session in `uso-trace` r1).** Not reproduced: in ten sessions of `uso-trace` in these rounds, the CPU per session stays within the noise of the method, and the wall time of each session is 5.07 to 5.09 s. **Cause not known**; it is declared here without a cause, as the criterion allows.

**Also not reproduced:** the +32.3% of `uso-trace` in r3 of section 7.1. In five rounds with drift control, the largest Δ p99 of a round is +3.0%. The rounds were not run with the old method, so this section does not separate the method from the state of the machine.

**Verdict:** the median Δ p99 of `uso-trace` is +1.9%, within the candidate limit of 10%, with drift controlled (5 rounds, 0 discarded; the largest drift accepted is 3.94%). The cause of the p99 change is not found beyond noise; the CPU cost of a session is the library's trace analysis (about 95 ms per session), and the runtime is not confirmed as the cause at this resolution.

### 7.5 Cost of the trace analysis: `tracex.Summarize` (BE-F5-015, 2026-12-02)

Task BE-F5-015 reduced the CPU of `tracex.Summarize` without changing its result. Before, the wait tables built their key with `fmt` into a new string at every block and every wake-up, and copied the stack at every block even when the wait was already in the table. Now the key is written with `strconv.AppendInt` into a buffer that the accumulator reuses; a string is made only for a new entry; a wake-up from a block finds its entry by the key kept from that block; and the stack is copied only for a new entry. The key has the same bytes as before, so the order of `TopWaits` and `TopRunnable` does not change. `Summarize` returns the same `Summary` for the 16 recorded traces of Go 1.26 and 1.27 (golden test `TestSummaryGolden`, files in `tracex/testdata/golden/`). No exported identifier changed.

**Method, corrected on 2026-12-02 by the owner's decision.** The share P of the wait keys in the CPU is (cumulative `tracex.tableWait` + cumulative `tracex.copyFrames`) divided by cumulative `tracex.summarize`, from a CPU profile of the baseline commit `2e2b2af`, run without `-test.memprofilerate`: three runs of 20 s per benchmark, about 2 400 to 3 000 samples per run at 100 Hz. The share A of allocations is the same ratio in `alloc_objects`, from a memory profile with `-test.memprofilerate=1`, whose counts are exact. The first measurement put the memory profiler in the same run as the CPU profile; its cost then fell in `mallocgc` under `waitKey` and `tableWait`, which inflated P to 93.5% (Summarize), 97.1% (serial) and 85.4% (gcheavy). That measurement is not used for the goals. Benchmarks: `go test -run '^$' -bench -benchmem -count=10 -timeout 20m ./tracex`, compared with the pinned `benchstat`, on the same machine (Intel i7-10750H, 8 threads), with no other load.

| Benchmark | P, three runs (%) | P median (%) | A (%) |
|---|---|---:|---:|
| `BenchmarkSummarize` | 51.2; 50.7; 49.9 | 50.7 | 96.9 |
| `BenchmarkSummarizeMegabyte/serial.trace` | 58.8; 60.3; 60.5 | 60.3 | 99.9 |
| `BenchmarkSummarizeMegabyte/gcheavy.trace` | 21.0; 19.8; 19.9 | 19.9 | 95.4 |

**Goals, fixed on the medians:** with P of 20% or more, sec/op falls at least P/2 (Summarize: at least 25.4%; serial: at least 30.2%); with P below 20% (gcheavy), a drop with p < 0.05 is enough. allocs/op falls at least A/2 (Summarize at least 48.5%; serial at least 49.9%; gcheavy at least 47.7%).

**Result (benchstat, `-count=10`, base `2e2b2af` against the change; p = 0.000 in all comparisons):**

| Benchmark | sec/op before | sec/op after | Δ sec/op | allocs/op before | allocs/op after | Δ allocs/op | Δ B/op |
|---|---:|---:|---:|---:|---:|---:|---:|
| `Summarize` | 9.307 ms | 6.549 ms | −29.6% | 44 613 | 5 298 | −88.1% | −77.5% |
| `serial.trace` | 328.0 ms | 149.3 ms | −54.5% | 1 348 700 | 103 400 | −92.3% | −89.9% |
| `gcheavy.trace` | 98.76 ms | 73.69 ms | −25.4% | 177 484 | 9 874 | −94.4% | −69.3% |

All goals are met: sec/op of Summarize (−29.6%, against at least −25.4%), of serial (−54.5%, against at least −30.2%) and of gcheavy (−25.4%, with p = 0.000); allocs/op of the three benchmarks. The benchstat file is `docs/overhead/summarize-benchstat.txt`; the raw runs are `summarize-base.txt` and `summarize-novo.txt`. The benchstat was read before the medians of P were computed; the verdict holds in either order, because the gcheavy result (−25.4%) passes under both branches of the rule (P/2 is about 10%) and the Summarize margin is about 4 points.

**Limit:** most of the remaining CPU is the decoding of `golang.org/x/exp/trace` (`ReadEvent`, about 40% of the new profile, ADR-0007). It is not changed here.

**Boundary and independent check (review of PR #109, 2026-12-02).** (i) The P of gcheavy (19.9% above) sits on the 20% boundary: the reviewer measured 20.0% on the same base commit, in one run of 20 s. The goal holds under both regimes (P/2 is about 10%, and a drop with p < 0.05 is required), so the verdict does not depend on which side of 20% the value falls. (ii) Independent benchstat of the reviewer (`-count=10`, runs interleaved, idle machine): sec/op of Summarize 7.840 ms to 4.931 ms (−37.1%), serial 256.1 ms to 123.5 ms (−51.8%), gcheavy 85.96 ms to 71.61 ms (−16.7%), p = 0.000; allocs/op and B/op identical to the table above. sec/op varies between rounds (base ±12 to 18%), so the two measurements give the range: Summarize −29.6% to −37.1%, serial −51.8% to −54.5%, gcheavy −16.7% to −25.4%. The allocation figures are the same in both. Source: `docs/pr-review/gopherscope/109/2026-12-02_13-51-28/report.md`.
