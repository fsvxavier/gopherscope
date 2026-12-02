# dashboards

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Esta carpeta levanta una stack local (OpenTelemetry Collector, Prometheus, Loki, Tempo y Grafana) que recibe la telemetría de los ejemplos
y la muestra en seis dashboards. La stack también enlaza un hallazgo con su trace y con su registro de log (RFC-0017).

## Solo uso local

Esta stack es solo para uso local. Todos los puertos están vinculados a `127.0.0.1`, no hay credenciales, y Grafana deja que usuarios
anónimos vean los dashboards. No publiques estos puertos, y no uses este archivo tal como está en un servidor compartido.

## Levantar la stack

Ejecuta estos comandos desde la raíz del repositorio. Necesitan Docker con el plugin Compose.

```sh
docker compose -f examples/dashboards/compose.yaml up -d --wait
until curl -fsS http://127.0.0.1:3100/ready >/dev/null 2>&1; do sleep 2; done
```

`--wait` no espera por Loki, porque Loki no tiene `healthcheck`. En WSL2, Loki responde `/ready` solo después de 20 a 100 segundos
(medido en BE-F5-003), así que el bucle espera por él antes de que envíes la telemetría. Usa Ctrl-C para detener el bucle.

Grafana está en http://127.0.0.1:3000, y los dashboards están en la carpeta GopherScope.

Para detener la stack y eliminar sus volúmenes:

```sh
docker compose -f examples/dashboards/compose.yaml down -v
```

## Enviar telemetría

Compila los binarios de los ejemplos desde la raíz del repositorio. Van a `bin/examples/`:

```sh
make examples
```

Envía la demostración de `examples/otel-demo`, que ejecuta los 22 códigos de hallazgo, al collector:

<!-- verify expect="" -->
```sh
bin/examples/otel-demo -otlp 127.0.0.1:4318
```

El ejemplo `examples/otel` envía una sola sesión de CPU con la misma opción `-otlp`. Los dos comandos se ejecutan contra la stack de arriba.

## Prueba en vivo (para mantenedores)

Esta sección es de la prueba en vivo del repositorio, no para usar la stack. `make live-dashboards` compila los programas de prueba, levanta
una stack aparte con el proyecto Compose `gs-f5-008-live`, mantiene un feed sintético en
marcha, ejecuta las pruebas contra los backends y elimina la stack. Necesita Docker y `make examples`. Sin Docker, las pruebas se omiten
con el motivo; con `LIVE_REQUIRED=1`, el objetivo falla.

La stack de la prueba publica los mismos puertos fijos que la stack que levantaste a mano, así que detén antes esa stack con el comando `docker compose -f examples/dashboards/compose.yaml down -v` de *Levantar la stack*. Si sigue en marcha, el objetivo falla con `Bind for 127.0.0.1:9090 failed: port is already allocated`.

<!-- verify expect="" -->
```sh
make live-dashboards
```

Ctrl-C y SIGTERM pasan por el trap del objetivo de `make`, que detiene el feed y elimina la stack. Solo un kill -9 deja la stack en el host. En ese
caso, elimínala con:

```sh
docker compose -p gs-f5-008-live -f examples/dashboards/compose.yaml down -v
```

## Importar en otro Grafana

1. Importa los seis archivos JSON de la carpeta `dashboards/` con la pantalla de importación de tu Grafana.
2. Cada dashboard lee tres fuentes de datos a través de las variables `DS_PROMETHEUS`, `DS_LOKI` y `DS_TEMPO`. Después de la importación,
   elige en esas variables tus fuentes Prometheus, Loki y Tempo.
3. Configura el enlace entre las señales en las fuentes de datos. No está en el JSON del dashboard, así que la importación no lo lleva.
   El bloque de abajo muestra las claves del aprovisionamiento de esta stack (`grafana/provisioning/datasources/datasources.yaml`).
   Sustituye los UID por los UID de tus fuentes. En el archivo de aprovisionamiento, el valor de `url` está escrito `$${__value.raw}`,
   porque `$$` es el escape de `$` en esos archivos.

```yaml
datasources:
  - name: Prometheus
    type: prometheus
    jsonData:
      exemplarTraceIdDestinations:
        - datasourceUid: tempo
          name: trace_id
  - name: Loki
    type: loki
    jsonData:
      derivedFields:
        - datasourceUid: tempo
          matcherType: label
          matcherRegex: trace_id
          name: trace_id
          url: '$${__value.raw}'
  - name: Tempo
    type: tempo
    jsonData:
      tracesToLogsV2:
        datasourceUid: loki
        filterByTraceID: true
        filterBySpanID: false
```

## Del hallazgo al trace

- Prometheus: el contador `gopherscope_findings_total` lleva un exemplar con el `trace_id` de la solicitud que produjo el hallazgo. La
  clave `exemplarTraceIdDestinations` de la fuente Prometheus convierte ese valor en un enlace a Tempo.
- Loki: el registro de log del hallazgo lleva `gopherscope_finding_exemplar_trace_id` y `trace_id` como metadatos estructurados. La clave
  `derivedFields` de la fuente Loki hace coincidir la etiqueta `trace_id` y la enlaza con Tempo.
- Tempo: la clave `tracesToLogsV2` de la fuente Tempo enlaza un trace con los logs del mismo ID de trace.

La prueba en vivo de BE-F5-008 confirma los nombres de la tabla de abajo, pero no confirma la coincidencia por etiqueta de `derivedFields`.
Antes de confiar en el salto del registro de log al trace en tu Grafana, abre un hallazgo y confirma que el enlace abre el trace.

## Nombres por backend

Son los nombres que muestran los backends. Se comprobaron contra su salida en las pruebas en vivo T9 a T14 el 2026-12-01 (RFC-0017 §4.2
y §10.1).

| Backend | Nombre | Qué es |
|---|---|---|
| Prometheus | `gopherscope_sessions_total` | contador de sesiones |
| Prometheus | `gopherscope_session_duration_seconds_bucket`, `_sum`, `_count` | histograma de la duración de la sesión |
| Prometheus | `gopherscope_findings_total` | contador de hallazgos, con la etiqueta `gopherscope_finding_code` |
| Prometheus | `gopherscope_denied_total` | contador de solicitudes rechazadas, con la etiqueta `gopherscope_denied_reason` |
| Prometheus | `gopherscope_finding_evidence_duration_seconds`, `_size_bytes`, `_count`, `_ratio` | evidencia de cada hallazgo, con las etiquetas `gopherscope_evidence_metric` y `gopherscope_evidence_role` |
| Prometheus | `traces_span_metrics_duration_seconds_bucket`, `traces_span_metrics_calls_total` | métricas de span del collector, con la etiqueta `span_name` |
| Prometheus | `job` | el `service.name` del recurso; `unknown_service:otel` para `examples/otel` y `otel-demo` para la demostración |
| Loki | `service_name` | etiqueta de índice con el nombre del servicio |
| Loki | `gopherscope_finding_code`, `gopherscope_session_id`, `trace_id`, `span_id`, `gopherscope_finding_exemplar_trace_id` | metadatos estructurados de los registros de log |
| Tempo | `{ name = "gopherscope.collect" && span.gopherscope.step.skipped != nil }` | consulta TraceQL del span de recolección con un paso omitido |

## Límites

- La stack es local. Los puertos son fijos (3000, 3100, 3200, 4317, 4318 y 9090), así que dos stacks en el mismo host entran en conflicto, y `make live-dashboards` entra en conflicto con la stack que levantaste a mano.
- En WSL2, Loki tarda de 20 a 100 segundos en estar listo, y `up --wait` no espera por él.
- El collector exporta las métricas de span cada 15 segundos, y no cada 60 (el valor por defecto del conector). Los paneles de tasa
  necesitan al menos dos muestras en su ventana, y con una exportación de 60 segundos la ventana casi nunca tenía dos.
- Las métricas de span vienen del collector, y no de la aplicación.
- La stack no tiene TLS ni autenticación.
- Los títulos de los paneles quedan en inglés en los tres README.
