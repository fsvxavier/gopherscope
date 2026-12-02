# PRD — Product Requirements Document for GopherScope

[English](PRD.md) · [Português (Brasil)](PRD.pt-BR.md) · [Español](PRD.es-ES.md)

**Version:** 0.1 (proposal) · **Date:** 2026-11-22 · **Owner:** project owner

This PRD gathers in one place what the product is, who it is for, what it must do, and how success is measured. It is a **summary**: each section points to the source document in the documentation archive (`Arch/`), which is the authority. If this text and the source diverge, the source prevails, under the rule `ADR > RFC > DER > Projeto > Plano`; record the divergence as a bug in the archive.

Paths in backticks (`Arch/...`) are relative to the repository root. The sibling document is `Architecture.md`.

---

## 1. Summary

| Item | Definition | Source |
|---|---|---|
| Product | embeddable Go library that diagnoses performance problems from pprof profiles | ADR-0001; PRJ-01 §2 |
| Thesis | it reads the profiles of the process itself and returns a list of problems, each with the function and line of the user's code, the evidence, and the suggested fix | PRJ-01 §2 |
| Audience | teams that maintain HTTP services in Go | PRJ-01 §3; PRJ-02 §1 |
| Inputs | embedded HTTP handler, Go API, and offline CLI | PRJ-03 §1 |
| Outputs | HTML page, JSON, CSV, DOCX, and PDF | PRJ-03 §3.4, §3.5 |
| What it is not | continuous profiling, distributed tracing, code fixer | PRJ-01 §5 |

## 2. Problem

`pprof` delivers data; turning that data into a diagnosis requires knowing which profile to collect, how to read the numbers, and which runtime functions are symptoms of what. That knowledge is rare and disappears at the moment of the incident. Existing tools either only show the data, or require infrastructure or a contract. Source: PRJ-01 §1; `Arch/Concorrentes/00_MATRIZ.md`.

## 3. Goals and non-goals

### 3.1 Product goals

1. Detect the 22 problems in the catalog and point to the function and line of the user's code (PRJ-04 §3; ADR-0005).
2. Cover all runtime profiles: CPU, heap in its four views, `allocs`, `goroutine`, `goroutineleak`, `block`, `mutex`, `threadcreate`, and trace (PRJ-04 §1).
3. Integrate in one line with `net/http`, chi, gin, echo, fiber, and fasthttp (PRJ-06 §2).
4. Show the result on a self-contained HTML page, and export it as CSV, DOCX, and PDF (ADR-0009, ADR-0010).
5. Be safe without configuration: closed by default, with usage limits (ADR-0011; PRJ-07).

### 3.2 Non-goals

- Storing history or time series of profiles.
- Measuring a request's latency between services.
- Diagnosing what is outside the process (network, database, disk), beyond showing that the process is waiting.
- Using AI in the decision path (ADR-0004).
- Depending on an external binary (ADR-0003, ADR-0010).

## 4. Users

| Persona | What they want | Source |
|---|---|---|
| Service developer | find the bottleneck without learning to read a flame graph | PRJ-02 §1 |
| On-call SRE | a fast diagnosis and a file for the incident | PRJ-02 §1 |
| Tech lead | a report that can be compared across versions | PRJ-02 §1 |
| Integrator | mount it in any framework and protect the endpoint | PRJ-02 §1 |

## 5. Product model

### 5.1 One pipeline, three inputs

Collection → normalization → detectors → report → export. The three inputs (handler, Go API, CLI) produce the same `Report` (PRJ-03 §1; DER-02).

### 5.2 From symptom to recipe

The person chooses the symptom, not the profile: high CPU, memory growing, latency with low CPU, GC pauses, goroutines growing, service hang, or full diagnosis (PRJ-04 §4).

### 5.3 Severity and confidence

Every problem carries both. Confidence `high` is proof; `medium` and `low` call for confirmation, and the problem's guide says how (PRJ-04 §2).

## 6. Functional requirements

The full requirements are in PRJ-03 §3. By module:

| Module | The essentials | Requirements |
|---|---|---|
| M1 Collection | all profiles, configurable window, delta mode, one session at a time, `block` and `mutex` only within the window | PRJ-03/FR-001 to FR-010 |
| M2 Detectors | 22 problems, attribution to the user's frame, configurable thresholds | PRJ-03/FR-020 to FR-028 |
| M3 HTTP | one `http.Handler`, adapters, asynchronous session, configurable prefix | PRJ-03/FR-030 to FR-034 |
| M4 Report | self-contained page, summary first, flame graph, two languages, comparison, humanized text for each problem (RFC-0015) | PRJ-03/FR-040 to FR-047 |
| M5 Export | JSON, CSV, DOCX, PDF | PRJ-03/FR-050 to FR-053 |
| M6 Trace | short window, flight recorder, three detectors | PRJ-03/FR-055 to FR-057 |
| M7 CLI and operation | offline analysis, remote collection, authorization, limits, audit, automatic trigger | PRJ-03/FR-060 to FR-073 |
| M8 OpenTelemetry | separate module, only the OTel API; spans, metrics, and logs of the findings; correlation with the trace through pprof labels and, in F5, through the metrics and logs; six Grafana dashboards and a local stack (ADR-0026) | PRJ-03/FR-080 to FR-084 |

## 7. Reference journeys

J1 slow API with high CPU · J2 memory growing until OOM · J3 high latency with low CPU · J4 service hang · J5 report for the incident · J6 offline analysis (PRJ-02 §2).

## 8. Non-functional requirements

| Theme | Requirement | Source |
|---|---|---|
| Idle cost | no goroutine and no extra sampling without an active session | PRJ-09 §1 |
| Cost during a session | limited to the window; expensive profiles come with a warning | PRJ-09 §2 |
| Dependencies | root module with two external dependencies | PRJ-05 §3 |
| Go version | minimum 1.26 | ADR-0012 |
| Quality | `-race` in every test; 98% coverage | PRJ-08 §2 |
| Determinism | the same profiles generate the same report | ADR-0004 |

## 9. Domain rules the product never breaks

1. No problem without a location and without numeric evidence.
2. Leak is only established by comparison between snapshots, or by the `goroutineleak` profile.
3. The `mutex` profile points to the `Unlock`, and the report says so.
4. A profile collected during warm-up lowers the confidence of the regime detectors.

Source: PRJ-04 §6.

## 10. Positioning

Embedded diagnosis: between the viewer that concludes nothing and the platform that requires infrastructure or a contract. It coexists with continuous profiling platforms instead of competing with them. Source: `Arch/Concorrentes/99_IMPLICACOES.md` §1.

## 11. Phases and delivery milestones

| Phase | Delivery | Milestone |
|---|---|---|
| F0 Foundation | testable base | — |
| F1 Collection and detectors | diagnosis through the Go API | MS-01, v0.1.0 |
| F2 HTTP and report | page in all frameworks | MS-02, v0.2.0 |
| F3 Export, trace, CLI, and OpenTelemetry | CSV, DOCX, PDF, trace, CLI, OpenTelemetry | MS-03, v0.3.0 |
| F4 Maturity | comparison, extension, automatic trigger, remote collection, measured cost, calibration, Go version matrix, frozen API and schema | — (API frozen, no tag) |
| F5 Dashboards and v1.0 | trace-linked finding, evidence as metric, local observability stack, demonstration of the 22 codes, Grafana dashboards, investigation of the trace p99, examples of the three trace codes, location of `rt.sched_latency` fixed at the root, p99 of `rt.sched_latency` with the program's waits only, publication | MS-04, v1.0.0 (in progress) |

74 tasks, 133.5 person-days estimated. On 2026-12-01, 70 of the 74 tasks are concluded: all of F0 to F4 and 10 of the 14 of F5. The open ones are BE-F5-009 (its pull request is open), BE-F5-010, BE-F5-014, and BE-F5-011, which publishes v1.0.0. Source: `Arch/Plano/Backend/next_steps.md` (header), `Arch/Plano/Backend/roadmap.md` §2, §5, and `PLANO_STATUS.md`.

## 12. Success metrics

Every planted defect is found on the right line; no serious problem in a healthy reference service; less than two minutes from the page to the report; one import and one line to adopt. These are hypotheses to confirm. Source: PRJ-01 §6.

## 13. Main risks

False positive (PRJ-11/R-DET-01), runtime names that change between Go versions (R-DET-03), experimental trace reader (R-DEP-01), exposed endpoint (R-SEG-01), and collection making the incident worse (R-OPE-01). The full register is in PRJ-11.

## 14. Where the detail is

| Theme | Document |
|---|---|
| What it detects | PRJ-04 |
| How it detects | RFC-0004 to RFC-0008 |
| How it integrates | PRJ-06; RFC-0009 |
| How it exports | RFC-0011 |
| Security | PRJ-07; RFC-0012 |
| What was researched | PRJ-12 |
| How to fix each problem | `Arch/Runbooks/README.md` |
