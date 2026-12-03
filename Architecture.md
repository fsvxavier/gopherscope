# Architecture.md — GopherScope

[English](Architecture.md) · [Português (Brasil)](Architecture.pt-BR.md) · [Español](Architecture.es-ES.md)

**Version:** 0.1 (proposal) · **Date:** 2026-11-22 · **Revision:** 2026-12-02 (F5: dashboards, trace-linked findings, and trace p99 measured in BE-F5-010, median +1.9%; all tasks concluded; the v1.0.0 tags wait for the owner)

This document is the architecture map for those who will build the library: what exists, how the parts connect, and which ADR or RFC fixes each point. It is a **summary** of PRJ-05, of the ADRs, and of the RFCs. It decides nothing new: if it diverges from the cited source, the source prevails (`ADR > RFC > DER > Projeto > Plano`), and the divergence is a bug in the documentation archive (`Arch/`). What the product must do is in `PRD.md`.

---

## 1. Overview on one page

- **Embeddable Go library**, with a CLI built from the same code (ADR-0001).
- **Core without a framework:** one `http.Handler`; one Go module per adapter (ADR-0002).
- **Profiles read with `github.com/google/pprof/profile`**, without a subprocess (ADR-0003).
- **Deterministic rule-based detection**; no AI in the decision path (ADR-0004).
- **Attribution to the user's frame:** function, file, and line of the service's code (ADR-0005).
- **In-process collection**, one session at a time, `block` and `mutex` only within the window (ADR-0006).
- **Trace** collected by the standard library and read with `golang.org/x/exp/trace`, isolated (ADR-0007).
- **Goroutine leak** through the runtime profile when it exists, with a growth heuristic (ADR-0008).
- **Self-contained HTML**, generated on the server (ADR-0009).
- **CSV and DOCX** with the standard library; **PDF** in a separate module (ADR-0010).
- **Closed by default** (ADR-0011). **Go 1.26** at minimum (ADR-0012). **Configurable thresholds** (ADR-0013).
- **Humanized text:** each problem becomes text in plain language (what, where, how much it costs, why it matters, what to do), through a deterministic catalog with numbers formatted per language (RFC-0015).
- **Observability:** the OpenTelemetry module links each finding to the trace and records the value of the evidence as a metric (RFC-0014). Six Grafana dashboards, generated from the catalog, and a local stack in `examples/dashboards` (ADR-0026, RFC-0017).

## 2. System context (C4 level 1)

```mermaid
flowchart LR
  P[Dev, SRE, Tech lead] -->|HTTPS| GS
  subgraph SVC[Servico Go do usuario]
    APP[Aplicacao] -->|monta o handler| GS[GopherScope]
    GS -->|le perfis| RT[Runtime do Go]
  end
  GS -->|pergunta se pode| AUTH[Autenticacao do servico]
  P -->|arquivos de perfil| CLI[gopherscope CLI]
```

Details in `Arch/Diagramas/c4/c4-1-contexto.md`.

## 3. Repository organization

The complete tree and the six dependency rules are in PRJ-05 §3. In short: root module (`collector`, `analysis`, `detector`, `tracex`, `report`, `render`, `httpapi`), `adapters/<framework>`, `exporters/pdf` and `integrations/otel` as separate modules, `cmd/gopherscope`, `internal/testprog`, and `tools/` (development tools). The humanized text catalog lives in `report/` (RFC-0015). The local observability stack and the Grafana dashboards live in `examples/dashboards`, which is a configuration example and not a Go module (ADR-0026).

## 4. Pipeline

| Stage | Package | Source |
|---|---|---|
| Collection | `collector` | RFC-0002 |
| Normalization | `analysis` | RFC-0003 |
| Detection | `detector/{cpu,mem,conc,ioint,rt}` | RFC-0004 to RFC-0008 |
| Report | `report` | DER-02 |
| Presentation | `render/*`, `exporters/pdf` | RFC-0010, RFC-0011 |

Each stage depends only on the previous one. Detectors do not read the runtime: they receive a `ProfileView`, which makes them testable with recorded profiles.

## 5. Life cycle of a session through the page

1. `POST /sessions` with the recipe; the handler authorizes, checks the limits, and returns the identifier (RFC-0009 §4.2; RFC-0012 §5).
2. In the background, the collector turns on `block` and `mutex`, starts the CPU, takes the initial snapshots, waits for the window, stops everything, restores the rates, and collects `goroutineleak` last (RFC-0002 §5).
3. `analysis` builds the `Bundle`; the detectors produce the problems; post-processing merges and sorts them (RFC-0003 §5).
4. The page queries the state and, at the end, shows the report and the export buttons (RFC-0010).

Sequence in `Arch/Diagramas/sequencia/01-sessao-de-diagnostico.md`; states in `Arch/Diagramas/estados/01-sessao.md`.

## 6. Detectors

| Area | Problems | Profiles | RFC |
|---|---|---|---|
| CPU | 6 | `cpu` | RFC-0004 |
| Memory | 5 | `heap`, `allocs` | RFC-0005 |
| Concurrency | 5 (+1 via trace) | `goroutine`, `goroutineleak`, `block`, `mutex`, `threadcreate` | RFC-0006 |
| I/O and integration | 3 | `goroutine`, `block`, `cpu` | RFC-0007 |
| Runtime | 2 | `trace` | RFC-0008 |

The catalog is in PRJ-04 §3. The runtime function names that each detector looks for are kept in a catalog versioned per Go version (RFC-0003 §5 R6), because they change: `runtime.scanobject` does not exist in Go 1.27 (PRJ-12 §2 V9).

## 7. HTTP integration

All the frameworks evaluated accept an `http.Handler` directly or through an official converter; each adapter registers the route and delegates (PRJ-06 §2; RFC-0009 §5 R5). The session is asynchronous, so that it does not depend on a long-lived connection (RFC-0009 §3).

## 8. Data

No database. The model is the `Report` (DER-02). Sessions are kept in memory, with a limit; nothing is written to disk (RFC-0012 §5 R6).

## 9. Security

Closed by default, authorization provided by the service, rate and window limits, label masking, no command line or environment in the report, and a page with no external resource (PRJ-07; RFC-0012).

## 10. Operation

No cost without an active session; expensive profiles come with a warning; one session at a time; optional automatic trigger in F4 (PRJ-09). The cost was measured in `docs/overhead.md`, section 7.1: the CPU increase per phase stayed below the 5-point limit of PRJ-09 §2 in all three rounds, read in points of one core as the owner decided on 2026-11-29. The 10% candidate limit for p99 is not met by the trace (`uso-trace`, round r3, +32.3%); the owner sent that item to task BE-F5-010, before v1.0.0. On 2026-12-01 that task was still open.

## 11. Quality

Three test layers per detector: a synthetic profile, a recorded profile, and a live test program with the expected line marked (PRJ-08 §3). `-race` in every test, and 98% coverage (PRJ-08 §2). Daily mutation testing with a gate on `detector/**` (ADR-0019). Mandatory godoc documentation (PRJ-08 §7).

## 12. Index of decisions by theme

| Theme | ADR | RFC |
|---|---|---|
| Product form | ADR-0001 | RFC-0001, RFC-0013 |
| Modules and frameworks | ADR-0002, ADR-0017 | RFC-0009, RFC-0001 |
| OpenTelemetry | ADR-0016 | RFC-0014 |
| Dashboards and local stack | ADR-0026 | RFC-0017 |
| Agent process | ADR-0015 | — |
| Profile reading | ADR-0003 | RFC-0003 |
| Detection | ADR-0004, ADR-0013 | RFC-0004 to RFC-0008 |
| Function and line | ADR-0005 | RFC-0003 |
| Collection | ADR-0006, ADR-0008 | RFC-0002, RFC-0006 |
| Trace | ADR-0007 | RFC-0008 |
| Report and export | ADR-0009, ADR-0010 | RFC-0010, RFC-0011 |
| Humanized text of the problems | ADR-0004, ADR-0005 | RFC-0015 |
| Test quality | ADR-0019 | — |
| Security | ADR-0011 | RFC-0012 |
| Dependencies and infrastructure | ADR-0017, ADR-0018 | RFC-0001 |
| Go version | ADR-0012 | RFC-0001 |
| Documentation archive | ADR-0014 | — |
