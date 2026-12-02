# GopherScope

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

GopherScope is a **Go library that reads the pprof profiles of its own process and returns a list of problems, each with the function and line of your code, the evidence, and the suggested fix**. It mounts on one line in `net/http`, chi, gin, echo, fiber, and fasthttp, shows the result on an HTML page, and exports it as CSV, DOCX, and PDF. A CLI built from the same code analyzes profile files that were already collected.

> **Status: v1.0.0, not published.** Phases F0 to F4 are complete in the code. Phase F5 (dashboards and v1.0) is in progress: 11 of its 15 tasks are concluded. The open ones are BE-F5-010 (p99 of the trace), BE-F5-014 (p99 of `rt.sched_latency`), BE-F5-015 (CPU cost of the trace summary) and BE-F5-011 (publication), listed in [`Arch/Plano/Backend/next_steps.md`](Arch/Plano/Backend/next_steps.md). The release waits for those tasks and for the owner, who creates the tags in the order of [`docs/api-stability.md`](docs/api-stability.md) §5. On 2026-11-29 the owner confirmed the compatibility promise, the licence (Apache-2.0) and the module path `github.com/fsvxavier/gopherscope`: see [`docs/api-stability.md`](docs/api-stability.md) and [`LICENSE`](LICENSE). (`PLANO_STATUS.md`, `Arch/Plano/Backend/roadmap.md`).

## Installation

```bash
go get github.com/fsvxavier/gopherscope
```

Requires Go 1.26 or later (ADR-0012).

Public API, what the compatibility promise covers, and what is outside it: [`docs/api-stability.md`](docs/api-stability.md).

## Usage from the Go API

```go
s, err := gopherscope.New(gopherscope.WithService("checkout"), gopherscope.WithLang("en-US"))
if err != nil {
	log.Fatal(err) // an invalid configuration fails here, with the option name
}
r, err := s.Run(ctx, collector.Recipe{Name: "full", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
```

`New` starts no goroutine. `Run` collects the recipe in a session (one per process: a second call returns `ErrBusy`), analyzes it, and returns the `*report.Report`; `Analyze` analyzes profiles that were already recorded. The human-readable text comes out in the language of `WithLang` (`pt-BR` by default). The full example is in `examples/library` (its own module, with a `replace` pointing to the root: `cd examples/library && go run .`). `Handler` and `HandlerAt` serve the page and the API (F2); without an authorizer, every route responds `403` (ADR-0011).

## Usage with HTTP

An `http.Handler` mounts the page and the API in `net/http` or in the framework the application uses. This quick start mounts it in `net/http`:

```go
package main

import (
	"errors"
	"log"
	"net/http"

	"github.com/fsvxavier/gopherscope"
)

// authorize refuses everything until the service replaces this function: session, token, or internal network (docs/security.md).
func authorize(*http.Request) error { return errors.New("configure the authorizer") }

func main() {
	s, err := gopherscope.New(
		gopherscope.WithService("checkout"),
		gopherscope.WithAuthorizer(authorize),
	)
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/debug/gopherscope/", s.HandlerAt("/debug/gopherscope"))
	log.Fatal(http.ListenAndServe("127.0.0.1:8080", mux))
}
```

At `/debug/gopherscope/` the page lists the recipes and starts a session; the report comes out as HTML, JSON, and in the exported formats.

| Framework | Module | Documentation |
|---|---|---|
| `net/http`, chi v5 | `github.com/fsvxavier/gopherscope` | [`docs/integration.md`](docs/integration.md) |
| gin | `github.com/fsvxavier/gopherscope/adapters/gin` | [`docs/integration.md`](docs/integration.md) |
| echo v5 | `github.com/fsvxavier/gopherscope/adapters/echo` | [`docs/integration.md`](docs/integration.md) |
| echo v4 | `github.com/fsvxavier/gopherscope/adapters/echov4` | [`docs/integration.md`](docs/integration.md) |
| fiber v3 | `github.com/fsvxavier/gopherscope/adapters/fiber` | [`docs/integration.md`](docs/integration.md) |
| fiber v2 | `github.com/fsvxavier/gopherscope/adapters/fiberv2` | [`docs/integration.md`](docs/integration.md) |
| fasthttp | `github.com/fsvxavier/gopherscope/adapters/fasthttp` | [`docs/integration.md`](docs/integration.md) |

Guides: [`docs/integration.md`](docs/integration.md) (mounting in each framework, prefix, and proxy) and [`docs/security.md`](docs/security.md) (authorization, limits, label masking, and what the report does not include).

## Export and CLI

| Format | Route | How it is produced |
|---|---|---|
| JSON | `GET /sessions/{id}/report.json` | always |
| CSV | `GET /sessions/{id}/report.csv` | default; 18 columns (DER-02 §5) |
| DOCX | `GET /sessions/{id}/report.docx` | default; standard library only |
| PDF | `GET /sessions/{id}/report.pdf` | with `gopherscope.WithExporter(pdf.New())` |

Details in [`docs/export.md`](docs/export.md). The `gopherscope analyze` CLI analyzes profiles already downloaded, as JSON, HTML, CSV, DOCX, or PDF, with exit codes for pipelines (`--fail-on`); see [`docs/cli.md`](docs/cli.md). The OpenTelemetry integration is described in [`docs/opentelemetry.md`](docs/opentelemetry.md), and the local stack with its six dashboards is in [`examples/dashboards`](examples/dashboards/README.md).

## Observability and dashboards

The `integrations/otel` module (package `otelscope`, which uses only the OpenTelemetry API) links each finding to the trace, in the metrics and in the logs, and records the value of the evidence as a metric ([`docs/opentelemetry.md`](docs/opentelemetry.md); RFC-0014).

- [`examples/dashboards`](examples/dashboards) is a local stack (OpenTelemetry Collector, Prometheus, Loki, Tempo, and Grafana, in `compose.yaml`) with six Grafana dashboards generated from the problem catalog: an overview and one per area (ADR-0026, RFC-0017).
- [`examples/otel-demo`](examples/otel-demo/README.md) runs the 22 codes with real loads and sends their telemetry to OpenTelemetry, on the standard output or by OTLP/HTTP.
- `make live-dashboards` runs the stack with Docker and checks that the panels receive data. The stack and the dashboards are documented in [`examples/dashboards/README.md`](examples/dashboards/README.md).

## Licence

Apache License 2.0; see [`LICENSE`](LICENSE). Module path: `github.com/fsvxavier/gopherscope`.

## Language of the code documentation

The godoc comments, the headers of the `.go` files, and the package `README.md` files are in **English**. The owner set this on 2026-11-25 (`AGENTS.md` §0, PRJ-08 §7), and the choice does not change in the middle of the project. Documents in the `Arch/` corpus, messages, and interaction remain in pt-BR.

## Product summary

- **What it analyzes:** CPU, heap in the four views, `allocs`, `goroutine`, `goroutineleak`, `block`, `mutex`, `threadcreate`, and the execution trace (PRJ-04 §1).
- **Collection cost:** see [docs/overhead.md](docs/overhead.md). With 100,000 goroutines alive, one `goroutine` session stops the world for about 1.1 to 1.5 s (measured 2026-11-29, section 7.2). The page warns above 100,000.
- **What it finds:** 22 problems in five areas (PRJ-04 §3): CPU (hot function, serialization, regex per request, GC pressure, logging, loop without blocking), memory (leak, excessive allocation, reading a whole file into memory, escape to the heap, string concatenation in a loop), concurrency (goroutine leak, hang, mutex contention, channel blocking, lack of parallelism, excess threads), I/O (slow external call, connection pool, N+1), and runtime (GC and scheduler latency).
- **How it points:** every problem carries the function, file, and line of the user's code, not of the runtime (ADR-0005), with severity, confidence, and the numeric evidence.
- **How it explains:** it turns the pprof numbers into human-readable text, in pt-BR, en-US, or es-ES: what happens, where, how much it costs, why it matters, and what to do (RFC-0015).
- **How it decides:** by documented and reproducible rules; no AI in the decision path or in the wording of the text (ADR-0004).
- **What it is not:** not continuous profiling, not distributed tracing, and it does not fix code (PRJ-01 §5).

## Proposed stack

- **Go 1.26 or later** (ADR-0012).
- **Core:** standard library, `github.com/google/pprof/profile`, and `golang.org/x/exp/trace` (ADR-0003, ADR-0007).
- **HTTP:** one `http.Handler`; adapters per framework in separate Go modules (ADR-0002).
- **Page:** `html/template` and `embed`, self-contained, with no external resource (ADR-0009).
- **Export:** CSV and DOCX with the standard library only; PDF in a separate module, in pure Go (ADR-0010).

## Rules that apply to all code

- Closed endpoint by default: without an authorization function, everything responds `403` (ADR-0011).
- One collection session at a time; `block` and `mutex` are enabled only within the window and restored afterwards (ADR-0006).
- Every detector threshold is configurable and documented (ADR-0013).
- Every detector has a test program that proves it finds the defect on the right line (PRJ-08 §3).
- Every `go test` runs with `-race -timeout 30s`; minimum coverage of 98% (PRJ-08 §2).
- All interaction is in Brazilian Portuguese; identifiers and problem codes are in English.

## Synthesis documents

| Document | Content |
|---|---|
| [`PRD.md`](PRD.md) | product requirements: problem, users, modules, journeys, goals, and phases |
| [`Architecture.md`](Architecture.md) | library architecture |

These are syntheses of the `Arch/` corpus: each statement points to its source, and the source wins if they diverge.

## Where to start

1. [`Arch/Projeto/PRJ-04_DOMINIO_CATALOGO_DE_PROBLEMAS.md`](Arch/Projeto/PRJ-04_DOMINIO_CATALOGO_DE_PROBLEMAS.md): what the tool detects.
2. [`Arch/ADR/README.md`](Arch/ADR/README.md): the decisions, all accepted by the owner on 2026-11-25.
3. [`Arch/Projeto/PRJ-12_PESQUISA_E_FONTES.md`](Arch/Projeto/PRJ-12_PESQUISA_E_FONTES.md): what was verified in the research and what was left unverified.
4. [`AGENTS.md`](AGENTS.md): how to execute the Plan.
5. [`Arch/Plano/Backend/`](Arch/Plano/Backend/): roadmap, queue of 75 tasks, and one execution file per task in `Tarefas/`.

Phases: F0 Foundation → F1 Collection and detectors (v0.1.0) → F2 HTTP and report (v0.2.0) → F3 Export, trace, CLI, and OpenTelemetry (v0.3.0) → F4 Maturity → F5 Dashboards and v1.0 (v1.0.0, in progress).

## Where everything is

| Folder | Content |
|---|---|
| [`Arch/Projeto/`](Arch/Projeto/) | the what and the why (`PRJ-NN`) |
| [`Arch/ADR/`](Arch/ADR/) | decisions (`ADR-NNNN`) |
| [`Arch/RFC/`](Arch/RFC/) | implementable design of each subsystem (`RFC-NNNN`) |
| [`Arch/DER/`](Arch/DER/) | data model of the report |
| [`Arch/Plano/`](Arch/Plano/) | roadmap, queue, and tasks |
| [`Arch/Runbooks/`](Arch/Runbooks/) | diagnostic guides, one per problem |
| [`Arch/Diagramas/`](Arch/Diagramas/) | C4, sequence, state, and ER diagrams |
| [`Arch/Concorrentes/`](Arch/Concorrentes/) | dossiers on related tools |

Authority rule when two documents diverge: `ADR > RFC > DER > Projeto > Plano`.

## Validators

```bash
python3 Arch/_tools/check_ids.py Arch
python3 Arch/Plano/check_order.py Arch/Plano/Backend
python3 Arch/Plano/check_tarefas.py Arch/Plano/Backend
```

Task status in [`PLANO_STATUS.md`](PLANO_STATUS.md).
