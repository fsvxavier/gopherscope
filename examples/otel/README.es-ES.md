# otel

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

El ejemplo otel muestra la integración de GopherScope con OpenTelemetry: una sesión de CPU que envía sus spans, sus métricas y sus registros de
log al SDK de OpenTelemetry, y un perfil cuyas muestras llevan la traza de la solicitud que inició el bucle (ADR-0016, RFC-0014).

## Qué muestra

`otelscope.Observer` convierte los eventos de una sesión en un span de sesión, un span por paso, los contadores del catálogo y un registro de
log por hallazgo (RFC-0014 §3, Parte A). `otelscope.NewTracerProvider` escribe el `trace_id` y el `span_id` de un span de solicitud muestreado
como etiquetas de pprof en las goroutines que se ejecutan bajo él (RFC-0014 §5 R8, Parte B). El análisis lee esas etiquetas como ejemplares del
hallazgo (RFC-0014 §5 R10): el hallazgo `cpu.busy_loop` de este ejemplo lista la traza de la solicitud `GET /spin`. El SDK y sus exportadores (de stdout y de
OTLP/HTTP) pertenecen a este ejemplo, no al módulo (ADR-0016).

## Integrar en 3 pasos

La integración son tres llamadas, escritas en `scenario` y `newTelemetry` en `main.go`:

1. Construir los tres providers del SDK con sus exportadores, y envolver el provider de tracer con `otelscope.NewTracerProvider`, para que el span
   de la solicitud etiquete sus goroutines.
2. Crear el `Scope` con `gopherscope.WithObserver(otelscope.Observer(...))`, entregándole los tres providers del SDK.
3. Ejecutar una sesión con `Scope.Run` bajo el span de la solicitud. El informe es el mismo que sin el módulo; la telemetría va a los
   exportadores.

```go
tp := otelscope.NewTracerProvider(sdkTracerProvider)
ctx, span := tp.Tracer("example").Start(context.Background(), "GET /spin")
s, err := gopherscope.New(gopherscope.WithObserver(otelscope.Observer(
	otelscope.WithTracerProvider(sdkTracerProvider),
	otelscope.WithMeterProvider(sdkMeterProvider),
	otelscope.WithLoggerProvider(sdkLoggerProvider),
)))
r, err := s.Run(ctx, collector.Recipe{Name: "otel", Window: 2 * time.Second, Kinds: []report.Kind{report.KindCPU}})
span.End()
```

## Leer el informe

El defecto de este ejemplo es el bucle ocupado `spin` en `main.go`. El informe escrito por `-record` tiene su hallazgo en
`output/report.json`; los comandos siguientes leen solo el array `findings`.

<!-- verify expect="cpu\.busy_loop" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

El hallazgo nombra la solicitud cuyas muestras cayeron en el bucle. Su ejemplar es el `trace_id` que el span de la solicitud escribió como
etiqueta, un identificador hexadecimal de 32 caracteres:

<!-- verify expect="trace_id" -->
```sh
grep -A2 '"exemplars"' output/report.json
```

<!-- verify expect="[0-9a-f]{32}" -->
```sh
grep -A4 '"exemplars"' output/report.json | grep '"value"'
```

## Ejecutar

Cada hallazgo imprime su código, su función y su archivo y línea. La telemetría de la sesión sigue como líneas JSON en la misma salida, una
línea por span, por registro de log y para las métricas de la sesión:

<!-- verify expect="cpu\.busy_loop main\.spin main\.go:[0-9]+" -->
```sh
./otel
```

<!-- verify expect="gopherscope\.session" -->
```sh
./otel | grep -o '"Name":"gopherscope.session"'
```

## Enviar por OTLP

`-otlp <host:puerto>` cambia los exportadores de salida estándar por exportadores OTLP/HTTP sin TLS, que envían las tres señales al endpoint
indicado (RFC-0017 §5 R8). El endpoint no tiene esquema ni ruta. Para enviar la sesión a la pila local de `examples/dashboards`, cuyo
colector escucha en `127.0.0.1:4318`:

```sh
docker compose -f ../dashboards/compose.yaml up -d
./otel -otlp 127.0.0.1:4318
docker compose -f ../dashboards/compose.yaml down -v
```

Con `-otlp`, la salida mantiene solo los hallazgos. `-record` ignora `-otlp`. Si una exportación falla, por ejemplo porque ningún colector escucha
en el endpoint, los hallazgos se imprimen igual, el error de exportación va a la salida de error y el estado de salida es 1. El shutdown espera
como máximo cinco segundos por el último lote; un lote que no sale a tiempo se pierde. Tras arrancar la pila, Loki puede tardar unos 100
segundos en responder 200 en `/ready`, así que espere por él antes de mirar los logs.

## Demostración

`-demo` reemplaza la sesión única por once sesiones, una después de otra, cuyas cargas producen los 22 códigos del catálogo
(RFC-0017 §5 R9): cpu-hot, cpu-logging, alloc, heap-churn, heap-leak, goroutine-conc, goroutine-leak, goroutine-io, block, trace y
trace-sched. Cada sesión corre bajo su propio span de solicitud, sus cargas se detienen cuando termina, y ninguna goroutine de carga la
sobrevive. La ejecución tarda unos 20 segundos. Para enviarla a la stack local:

```sh
./otel -otlp 127.0.0.1:4318 -demo
```

Las ventanas son cortas y algunas cargas comparten la sesión, así que algunos umbrales cambian en su sesión por la configuración
pública (ADR-0013):

| Sesión | Umbral | Predeterminado | Demostración |
|---|---|---|---|
| heap-churn | `mem.readall_min_bytes` | 32 MiB | 8 MiB |
| heap-churn | `mem.concat_min_objects` | 100000 | 10000 |
| heap-churn | `mem.churn_share` | 0,10 | 0,05 |
| heap-leak | `mem.leak_min_growth_bytes` | 8 MiB | 1 MiB |
| heap-leak | `mem.escape_min_objects` | 1000000 | 100000 |
| goroutine-conc | `conc.stuck_min_minutes` | 1 | 0 |
| trace | `conc.parallel_min_util` | 0,30 | 0,40 |

`mem.churn_share` es menor porque las cargas de read_all y string_concat de la misma sesión cuentan en el total de la ventana: la
proporción del sitio de churn midió de 0,07 a 0,11. `conc.parallel_min_util` es mayor porque la carga de GC de la misma
sesión cuenta en el uso de los procesadores: el uso midió de 0,27 a 0,30. Con `conc.stuck_min_minutes` en 0, `conc.deadlock` prueba solo la forma del problema
(RFC-0006 §10.1). `cpu.gc_pressure`, `rt.gc_latency` y `conc.thread_creation` son del proceso entero y no tienen línea, y
`rt.sched_latency` apunta a la espera más cercana del programa, con confianza baja.

La prueba de la demostración está detrás de la etiqueta de build `demo`, para que la ejecución predeterminada del ejemplo no pague por ella:

```sh
go test -race -timeout 30s -tags demo -run TestDemo ./...
```

## Salida esperada

Las primeras líneas de la ejecución son los spans de la sesión, en el orden en que los escribe el exportador: el paso de recolección, el paso de
análisis y el span de la sesión, cada uno con el `trace_id` de su sesión. El span de la solicitud `GET /spin` procede de la misma ejecución y
guarda el `trace_id` que lista el ejemplar. La línea siguiente es el registro de log del hallazgo, con `gopherscope.finding` como nombre del
evento y la traza del span de la sesión. Las últimas líneas son las métricas y el recurso. La última línea de la salida de la terminal es el
hallazgo: `cpu.busy_loop main.spin main.go:<línea>`, donde la línea es la del bucle en `spin`.

## Regenerar

La salida del ejemplo se graba con `tools/examples/record.sh otel` (o `make examples-record EXAMPLE=otel`). La grabación ejecuta el ejemplo con
`-record output`, que escribe `output/report.json` y no envía telemetría, y después ejecuta los comandos de este README en
`output/commands.txt`. La salida grabada es una instantánea de una ejecución; los identificadores de los ejemplares cambian en cada ejecución.
