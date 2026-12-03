# Integración con OpenTelemetry

[English](opentelemetry.md) · [Português (Brasil)](opentelemetry.pt-BR.md) · [Español](opentelemetry.es-ES.md)

El módulo `integrations/otel` (paquete `otelscope`) conecta GopherScope con OpenTelemetry en dos partes (ADR-0016, RFC-0014):

- **Observador (parte A):** `otelscope.Observer` recibe los eventos de cada sesión y los traduce en un span de la sesión, un span por paso (recolección y análisis), los contadores e histogramas del catálogo, y un registro de log por problema.
- **Etiquetas de pprof (parte B):** `otelscope.NewTracerProvider` escribe `trace_id` y `span_id` de un span de solicitud como etiquetas de pprof en las goroutines que se ejecutan bajo él. El análisis lee esas etiquetas y señala, en cada problema, el trace de la solicitud que lo causó (exemplares).

El módulo usa solo la API de OpenTelemetry. El SDK y los exportadores quedan en la aplicación, no en el módulo: el ejemplo [`examples/otel`](../examples/otel/README.es-ES.md) es quien los monta.

## Instalación

```bash
go get github.com/fsvxavier/gopherscope/integrations/otel
```

El módulo tiene su propio `go.mod`. La versión del ámbito de instrumentación es `otelscope.ScopeVersion` (`1.0.0` en la línea v1.0.0), y el nombre del ámbito es `github.com/fsvxavier/gopherscope/integrations/otel`.

## Montaje en tres pasos

1. Crear los proveedores del SDK (traces, métricas y logs) con sus exportadores.
2. Envolver el proveedor de traces con `otelscope.NewTracerProvider`, para que los spans de solicitud etiqueten las goroutines.
3. Pasar el observador al `Scope` con `gopherscope.WithObserver`.

El fragmento de abajo es el de `examples/otel/main.go` (`TestDocsMatchExamples` verifica que sigue en el archivo):

<!-- example: otel -->
```go
	s, err := gopherscope.New(
		gopherscope.WithLang(lang),
		gopherscope.WithObserver(otelscope.Observer(
			otelscope.WithTracerProvider(tel.tp), otelscope.WithMeterProvider(tel.mp), otelscope.WithLoggerProvider(tel.lp))),
	)
	ctx, span := otelscope.NewTracerProvider(tel.tp).Tracer("example").Start(context.Background(), "GET /spin")
```

Para ejecutar el ejemplo, en la raíz del repositorio:

```bash
make examples
bin/examples/otel
```

La salida muestra el informe y la telemetría que el SDK exporta a la salida estándar (`-lang` elige el idioma del texto, `en-US` por defecto).

## Opciones

Todas verificadas con `go doc` del paquete `otelscope`. Sin ninguna opción, `otelscope.Observer()` usa los proveedores globales de la API de OpenTelemetry (los que definen `otel.SetTracerProvider` y sus hermanos).

| Opción | Aplica a | Qué hace |
|---|---|---|
| `WithTracerProvider(tp)`, `WithMeterProvider(mp)`, `WithLoggerProvider(lp)` | `Observer` | usa el proveedor dado en lugar del global |
| `WithoutTraces()`, `WithoutMetrics()`, `WithoutLogs()` | `Observer` | desactiva la señal; las demás siguen activas |
| `WithMinSeverity(s)` | `Observer` | menor severidad que se convierte en registro de log (predeterminado `info`, todas); no cambia los contadores |
| `WithAllSpans()` | `NewTracerProvider` | etiqueta todo span muestreado, y no solo la raíz local del trace |

## Catálogo de nombres

Los nombres que emite el módulo están fijos en `integrations/otel/catalog.go`. La rúbrica T7 de RFC-0014 §9 comprueba que todo nombre emitido está en la tabla de §3, que esta sección copia:

| Señal | Nombre | Unidad | Atributos |
|---|---|---|---|
| span | `gopherscope.session` | interno | `gopherscope.session.id`, `gopherscope.recipe`, `gopherscope.trigger`, `gopherscope.session.state`, `gopherscope.findings.count`, `gopherscope.max_severity` |
| span | `gopherscope.collect` | interno | `gopherscope.profile.kind`, `gopherscope.step.skipped` |
| span | `gopherscope.analyze` | interno | `gopherscope.step.skipped`, cuando el paso se omite |
| contador | `gopherscope.sessions` | `{session}` | `gopherscope.recipe`, `gopherscope.session.state`, `gopherscope.trigger` |
| histograma | `gopherscope.session.duration` | `s` | `gopherscope.recipe`, `gopherscope.session.state` |
| contador | `gopherscope.findings` | `{finding}` | `gopherscope.finding.code`, `gopherscope.finding.severity`, `gopherscope.finding.confidence` |
| contador | `gopherscope.denied` | `{request}` | `gopherscope.denied.reason` |
| medidor | `gopherscope.finding.evidence.duration` | `s` | `gopherscope.finding.code`, `gopherscope.evidence.metric`, `gopherscope.evidence.role` |
| medidor | `gopherscope.finding.evidence.size` | `By` | `gopherscope.finding.code`, `gopherscope.evidence.metric`, `gopherscope.evidence.role` |
| medidor | `gopherscope.finding.evidence.count` | `{item}` | `gopherscope.finding.code`, `gopherscope.evidence.metric`, `gopherscope.evidence.role` |
| medidor | `gopherscope.finding.evidence.ratio` | `1` | `gopherscope.finding.code`, `gopherscope.evidence.metric`, `gopherscope.evidence.role` |
| log | `gopherscope.finding` | evento | `gopherscope.finding.code`, `gopherscope.finding.severity`, `gopherscope.finding.confidence`, `gopherscope.session.id`, `gopherscope.finding.profile`, `gopherscope.finding.attribution`, `code.function.name`, `code.file.path`, `code.line.number`, `gopherscope.finding.exemplar.trace_id` (solo cuando el primer exemplar es `trace_id`) |

La fila del log también tiene `gopherscope.finding.exemplar.trace_id`, que añade RFC-0017 §5 R6: se escribe solo cuando el primer exemplar del problema tiene la etiqueta `trace_id`, y nunca es atributo de métrica.

Los cuatro medidores de evidencia (`gopherscope.finding.evidence.*`, uno por unidad de DER-01 §1 item 3) registran, al final de la sesión, el valor de la evidencia de cada problema y, cuando el detector lo define, su umbral. Cada punto lleva `gopherscope.finding.code`, `gopherscope.evidence.metric` y `gopherscope.evidence.role` (`value` o `threshold`). Los pares (código, métrica) son una lista cerrada en `integrations/otel/evidence_names.go`, escrita a mano y verificada por una prueba en `internal/archtest` contra los detectores; un par fuera de la lista no graba nada, y lo mismo ocurre con una unidad distinta a la de la lista. Cada par da un valor por sesión, del primer problema en el orden del informe. La duración sale en segundos: nanosegundos divididos entre 10⁹, sin redondear.

RFC-0014 §3 lista `gopherscope.detectors.count` en el span de análisis, pero el módulo no lo emite: el evento no trae el conteo de detectores (RFC-0014 §4.1), y el módulo no lo inventa (`integrations/otel/traces.go`). Es una diferencia registrada, no un nombre que falte en el catálogo.

Los atributos `code.*` siguen las convenciones semánticas de OpenTelemetry (versión 1.47.0 del módulo de semántica, PRJ-12 V20). El módulo escribe las claves como texto, sin importar el paquete de semántica.

## Cuándo se dispara cada señal

- Apertura de la sesión: abre el span `gopherscope.session`.
- Fin de cada paso: un span hijo `gopherscope.collect` o `gopherscope.analyze`, con inicio y fin.
- Fin de la sesión: cierra el span, suma `gopherscope.sessions` y registra `gopherscope.session.duration`; suma `gopherscope.findings` uno por problema y emite un `gopherscope.finding` por problema.
- Fin de la sesión con informe: registra los medidores de evidencia, un punto por par de la lista cerrada (ver arriba).
- Solicitud rechazada por la autorización: suma `gopherscope.denied` con el motivo.

## Vínculo del hallazgo con el trace

El contador `gopherscope.findings` apunta cada problema a un trace cuando hay un trace al que apuntar. El módulo elige el contexto de cada suma en este orden (RFC-0017 §5 R5):

1. el trace de la solicitud, cuando el primer exemplar del problema tiene la etiqueta `trace_id` y el valor es un identificador de trace válido (32 dígitos hexadecimales, no todos ceros); un valor que no se interpreta pasa a la regla siguiente, sin error;
2. el span de la sesión, cuando está muestreado;
3. el contexto base, sin exemplar.

El contador de sesiones y la duración de la sesión usan solo las reglas 2 y 3. El SDK guarda un exemplar solo desde un contexto muestreado, que es su filtro predeterminado de exemplares. El exemplar lleva el `trace_id` y no lleva `span_id`, porque el módulo no tiene el span de la solicitud. La aplicación puede configurar otro filtro de exemplares en el SDK; el módulo no lo cambia.

Los dashboards que leen esos enlaces, y la stack local que los ejecuta, están en [`examples/dashboards`](../examples/dashboards/README.es-ES.md).

## Lo que no se hace

- Exportación de perfiles por la señal de profiles de OpenTelemetry. La señal está en alfa (PRJ-12 V16) y depende del disparador del ADR-0016; los perfiles siguen saliendo por la ruta `profiles/{kind}`.
- Configuración del SDK, exportador, colector y backend: pertenecen a la aplicación.
- Propagación del contexto de trace en las solicitudes de la aplicación: la integración solo etiqueta las goroutines del span que la aplicación abrió.
- Los registros `slog` del núcleo (RFC-0012 §8) siguen como están.
