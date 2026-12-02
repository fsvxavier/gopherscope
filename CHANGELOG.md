# Changelog

[English](CHANGELOG.md) · [Português (Brasil)](CHANGELOG.pt-BR.md) · [Español](CHANGELOG.es-ES.md)

Format: [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Versions follow SemVer.

## [1.0.0] - unreleased

Version 1.0.0 covers F0 to F5 (the last phase, dashboards and v1.0, is complete in the code, and its last task, BE-F5-011, is this release). It is not published until the owner creates the tags: the tag `v1.0.0` and the tags `<module>/v1.0.0` are left for the owner, in the release order of `docs/api-stability.md` §5. No release date. The licence (Apache-2.0) and the module path (`github.com/fsvxavier/gopherscope`) were confirmed by the owner on 2026-11-29 (`docs/api-stability.md`).

### Added

- Version 1.0.0 of the library, the CLI, and the satellites, with the exported surface frozen in `api/*.txt` and checked by
  `make apicheck` (`tools/apicheck`, standard library only).
- Report schema fixed at version 1 (`report/testdata/schema_v1.golden.json`), with tests that reject the other versions.
- API stability documentation (`docs/api-stability.md`, with translations), with the release order in its §5.
- Summary by phase:
  - F0 (testable base): report model and deterministic JSON, profile reader, attribution to the user's code, detector contract, and catalog of humanized texts in three languages.
  - F1 (collection and detectors, v0.1.0): in-process collector, recipes, 19 detectors for CPU, memory, concurrency, and I/O, top-level API, library examples, and live tests with Docker.
  - F2 (HTTP and report, v0.2.0): asynchronous session, routes, security, HTML page in three languages, and adapters for gin, echo, fiber, and fasthttp.
  - F3 (export, trace, CLI, and OpenTelemetry, v0.3.0): CSV, DOCX, PDF, flame graph, trace with three detectors, offline analysis CLI, and the `integrations/otel` module.
  - F4 (maturity): comparison between profiles, extension by custom detectors, automatic trigger, remote collection, measured cost (`docs/overhead.md`), threshold calibration, and the Go version matrix (`docs/go-versions.md`).
  - F5 (dashboards and v1.0, 15 tasks, the last being this release): the trace linked to the findings in the metrics and logs of `integrations/otel`; the value of the evidence as a metric; the local stack in `examples/dashboards` (ADR-0026); OTLP export from `examples/otel` (`-otlp`); `examples/otel-demo` with the 22 codes; the documentation of the stack and the dashboards in three languages (`examples/dashboards/README.md`); six Grafana dashboards generated from the catalog, one overview and one per area; the live proof of the dashboards (`make live-dashboards`); `examples/problem-*` for the three trace codes, so that each of the 22 codes has an example; the location of `rt.sched_latency` taken from the stack of the ready waits; the p99 of `uso-trace` measured with alternating order and discard by drift, median +1.9% (`docs/overhead.md` §7.4); the p99 of `rt.sched_latency` only with the ready waits of the program, without those of the runtime and of the trace collection (RFC-0008 §10.1); the CPU cost of the trace summary reduced, with the output unchanged (`docs/overhead.md` §7.5).
  - F5 publication: v1.0.0 (BE-F5-011), this release.

### Breaking changes since v0.3.0

- The comparison with the v0.3.0 surface was not done: v0.3.0 has no tag in the repository. The list of breaking changes depends on that comparison and is left for the owner to check before the tag.

## [0.3.0] - unreleased

No release date: the tag `v0.3.0` and the module tags (`exporters/pdf`, `integrations/otel`, `cmd/gopherscope`, and the adapters) are left for the owner to create after the integration (BE-F3-011, step 7).

### Added

- Export of the report to CSV (18 columns, DER-02 §5, with BOM and protection against formulas), DOCX (standard library only), and PDF (`exporters/pdf` module, registered with `WithExporter(pdf.New())`), through the page and the `report.{csv,docx,pdf}` route.
- Profile table in CSV (`?table=top&profile=`).
- Flame graph of the CPU profile on the page (`div.gs-flame`).
- Runtime execution trace in the `gc-latency` and `full` recipes, and the flight recorder (`WithFlightRecorder`).
- `gopherscope analyze` CLI, with JSON, HTML, CSV, DOCX, and PDF, and exit codes for pipelines (`--fail-on`).
- `integrations/otel` module (package `otelscope`): observer with spans, metrics, and logs from the RFC-0014 catalog, and pprof labels with `trace_id` and `span_id`.
- Documentation: `docs/export.md`, `docs/cli.md`, `docs/opentelemetry.md`, and the export and trace sections of `docs/integration.md`.

### Changed

- The eight framework examples register the PDF exporter.
- `make examples` also builds `bin/gopherscope`; `make e2e` builds `bin/pdfref`.

[0.3.0]: https://github.com/fsvxavier/gopherscope/compare/v0.2.0...v0.3.0
