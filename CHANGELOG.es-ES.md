# Changelog

[English](CHANGELOG.md) · [Português (Brasil)](CHANGELOG.pt-BR.md) · [Español](CHANGELOG.es-ES.md)

Formato: [Keep a Changelog](https://keepachangelog.com/es-ES/1.1.0/). Las versiones siguen SemVer.

## [1.0.0] - no publicada

La versión 1.0.0 todavía no se ha publicado, y la F5 (dashboards y v1.0) no está completada. Sin fecha de release: la etiqueta `v1.0.0` y las etiquetas `<módulo>/v1.0.0` quedan para que el owner las cree más adelante, en el orden de release de `docs/api-stability.es-ES.md` §5 y después de las tareas abiertas de `Arch/Plano/Backend/next_steps.md`. La licencia (Apache-2.0) y la ruta del módulo (`github.com/fsvxavier/gopherscope`) fueron confirmadas por el owner el 2026-11-29 (`docs/api-stability.es-ES.md`).

### Añadido

- Versión 1.0.0 de la biblioteca, del CLI y de los satélites, con la superficie exportada congelada en `api/*.txt` y verificada por
  `make apicheck` (`tools/apicheck`, solo biblioteca estándar).
- Esquema del informe fijado en la versión 1 (`report/testdata/schema_v1.golden.json`), con pruebas que rechazan las otras versiones.
- Documentación de la estabilidad de la API (`docs/api-stability.es-ES.md`, con traducciones), con el orden de release en su sección 5.
- Resumen por fase:
  - F0 (base comprobable): modelo del informe y JSON determinista, lector de perfiles, atribución al código del usuario, contrato de detector y catálogo de textos humanizados en tres idiomas.
  - F1 (recolección y detectores, v0.1.0): colector en proceso, recetas, 19 detectores de CPU, memoria, concurrencia y E/S, API de nivel superior, ejemplos de biblioteca y pruebas en vivo con Docker.
  - F2 (HTTP e informe, v0.2.0): sesión asíncrona, rutas, seguridad, página HTML en tres idiomas y adaptadores de gin, echo, fiber y fasthttp.
  - F3 (exportación, trace, CLI y OpenTelemetry, v0.3.0): CSV, DOCX, PDF, flame graph, trace con tres detectores, CLI de análisis sin conexión y el módulo `integrations/otel`.
  - F4 (madurez): comparación entre perfiles, extensión por detectores propios, disparo automático, recolección remota, costo medido (`docs/overhead.es-ES.md`), calibración de los umbrales y matriz de versiones de Go (`docs/go-versions.es-ES.md`).
  - F5 (dashboards y v1.0, en curso; 14 de 15 tareas completadas hasta el 2026-12-02): el trace vinculado a los hallazgos en las métricas y en los logs de `integrations/otel`; el valor de la evidencia como métrica; la pila local en `examples/dashboards` (ADR-0026); exportación OTLP desde `examples/otel` (`-otlp`); `examples/otel-demo` con los 22 códigos; la documentación de la pila y de los dashboards en tres idiomas (`examples/dashboards/README.es-ES.md`); seis dashboards de Grafana generados desde el catálogo, uno de visión general y uno por área; la prueba en vivo de los dashboards (`make live-dashboards`); `examples/problem-*` de los tres códigos de trace, para que cada uno de los 22 códigos tenga ejemplo; la ubicación de `rt.sched_latency` por la pila de las esperas listas; el p99 de `uso-trace` medido con orden alternado y descarte por deriva, mediana +1,9% (`docs/overhead.es-ES.md` §7.4); el p99 de `rt.sched_latency` solo con las esperas listas del programa, sin las del runtime ni las de la recolección del trace (RFC-0008 §10.1); el costo de CPU del resumen del trace reducido, con la salida sin cambios (`docs/overhead.es-ES.md` §7.5).
  - F5 aún abierta: la publicación de la v1.0.0 (BE-F5-011).

### Cambios incompatibles desde la v0.3.0

- La comparación con la superficie de la v0.3.0 no se hizo: la v0.3.0 no tiene etiqueta en el repositorio. La lista de cambios incompatibles depende de esa comparación y queda para que el owner la revise antes de la etiqueta.

## [0.3.0] - no publicada

Sin fecha de release: la etiqueta `v0.3.0` y las etiquetas de los módulos (`exporters/pdf`, `integrations/otel`, `cmd/gopherscope` y los adaptadores) quedan para que el owner las cree después de la integración (BE-F3-011, paso 7).

### Añadido

- Exportación del informe a CSV (18 columnas, DER-02 §5, con BOM y protección contra fórmulas), DOCX (solo biblioteca estándar) y PDF (módulo `exporters/pdf`, registrado con `WithExporter(pdf.New())`), por la página y por la ruta `report.{csv,docx,pdf}`.
- Tabla del perfil en CSV (`?table=top&profile=`).
- Flame graph del perfil de CPU en la página (`div.gs-flame`).
- Trace de ejecución del runtime en las recetas `gc-latency` y `full`, y el grabador de vuelo (`WithFlightRecorder`).
- CLI `gopherscope analyze`, con JSON, HTML, CSV, DOCX y PDF, y códigos de salida para pipelines (`--fail-on`).
- Módulo `integrations/otel` (paquete `otelscope`): observador con spans, métricas y logs del catálogo de RFC-0014, y etiquetas de pprof con `trace_id` y `span_id`.
- Documentación: `docs/export.es-ES.md`, `docs/cli.es-ES.md`, `docs/opentelemetry.es-ES.md`, y las secciones de exportación y trace de `docs/integration.es-ES.md`.

### Cambiado

- Los ocho ejemplos de framework registran el exportador de PDF.
- `make examples` también construye `bin/gopherscope`; `make e2e` construye `bin/pdfref`.

[0.3.0]: https://github.com/fsvxavier/gopherscope/compare/v0.2.0...v0.3.0
