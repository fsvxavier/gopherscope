# otel-demo

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

El ejemplo otel-demo ejecuta los 22 códigos del catálogo con carga real y envía la telemetría de cada sesión a OpenTelemetry, para que los
paneles de `examples/dashboards` tengan datos que mostrar (RFC-0017 §5 R9). Es la demostración a la que apunta `examples/otel`; la
integración en sí está explicada allí.

## Qué muestra

El ejemplo ejecuta once sesiones, una después de otra: cpu-hot, cpu-logging, alloc, heap-churn, heap-leak, goroutine-conc, goroutine-leak,
goroutine-io, block, trace y trace-sched. Cada sesión corre bajo su propio span de solicitud, con las cargas de su área corriendo durante la
ventana. Las cargas están en los archivos `demo_<área>.go`, una función por código, copiadas de los ejemplos `problem-*` o de los programas
de prueba de `internal/testprog`, con la marca `// gopherscope:expect <código>` en la línea a la que apunta el hallazgo. Cada carga se
detiene cuando su sesión termina, y ninguna goroutine de carga la sobrevive.

## Integrar en 3 pasos

Cada sesión es la integración de `examples/otel`, escrita en `runDemoSession` en `demo.go`:

1. Construya los tres providers del SDK con `newTelemetry` (`main.go`) y envuelva el provider de tracer con `otelscope.NewTracerProvider`.
2. Cree el `Scope` con `gopherscope.WithObserver(otelscope.Observer(...))` y, cuando la sesión lo pide, `gopherscope.WithThresholds`.
3. Inicie las cargas bajo el span de la solicitud, ejecute la receta de la sesión con `Scope.Run`, luego detenga las cargas y apague los
   providers.

```go
ctx, span := otelscope.NewTracerProvider(tel.tp).Tracer("example").Start(context.Background(), "GET /demo/"+sess.name)
ctx, cancel := context.WithCancel(ctx)
for _, load := range sess.loads {
	wg.Add(1)
	go load(ctx, wg.Done)
}
r, err := s.Run(context.Background(), sess.recipe)
cancel()
wg.Wait()
span.End()
```

Las ventanas son cortas y algunas cargas comparten la sesión, así que algunos umbrales cambian en su sesión por la configuración pública
(ADR-0013):

| Sesión | Umbral | Predeterminado | Demostración |
|---|---|---|---|
| alloc | `cpu.gc_share` | 0,25 | 0,20 |
| heap-churn | `mem.readall_min_bytes` | 32 MiB | 8 MiB |
| heap-churn | `mem.concat_min_objects` | 100000 | 10000 |
| heap-churn | `mem.churn_share` | 0,10 | 0,05 |
| heap-leak | `mem.leak_min_growth_bytes` | 8 MiB | 1 MiB |
| heap-leak | `mem.escape_min_objects` | 1000000 | 100000 |
| goroutine-conc | `conc.stuck_min_minutes` | 1 | 0 |
| trace | `conc.parallel_min_util` | 0,30 | 0,40 |

`cpu.gc_share` es menor porque la proporción de GC de la sesión alloc midió de 0,26 a 0,31, cerca del predeterminado. `mem.churn_share` es
menor porque las cargas de read_all y string_concat de la misma sesión cuentan en el total de la ventana: la proporción del sitio de churn
midió de 0,069 a 0,116 (RFC-0017 §10.1). En esa sesión las cargas se detienen 100 ms antes del fin de la ventana: un slice asignado durante el GC de la segunda
instantánea del heap cuenta como en uso, y con las cargas en marcha la fracción retenida del sitio llegó a 0,17 contra
`mem.churn_retained_ratio` 0,05, que queda en su valor predeterminado. `conc.parallel_min_util` es mayor porque la carga de GC de la misma sesión cuenta en el uso de los procesadores: el
uso midió de 0,27 a 0,30. Con `conc.stuck_min_minutes` en 0, `conc.deadlock` prueba solo la forma del problema (RFC-0006 §10.1).
`cpu.gc_pressure`, `rt.gc_latency` y `conc.thread_creation` son del proceso entero y no tienen línea, y `rt.sched_latency` apunta a la
función del programa que más esperó un procesador, y la prueba no compara la línea.

## Leer el informe

`-record` ejecuta solo la sesión cpu-hot, no envía telemetría y graba su informe en `output/report.json`. Los 22 códigos los prueba la
prueba del ejemplo (`TestDemoCodes` en `demo_test.go`), no este archivo. Los hallazgos de la sesión grabada:

<!-- verify expect="cpu\.busy_loop" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

## Ejecutar

Cada hallazgo imprime su código, su función y su archivo y línea, después de la telemetría de su sesión, que va a la salida estándar como
líneas JSON. La ejecución tarda unos 20 segundos:

```sh
./otel-demo
```

Para enviar la telemetría a la stack local de `examples/dashboards`, cuyo colector escucha en `127.0.0.1:4318`:

```sh
docker compose -f ../dashboards/compose.yaml up -d
./otel-demo -otlp 127.0.0.1:4318
docker compose -f ../dashboards/compose.yaml down -v
```

Con `-otlp`, la salida guarda solo los hallazgos. Si una exportación falla, los hallazgos se imprimen igual, el error va a la salida de
error y el código de salida es 1, como en `examples/otel`.

La prueba del ejemplo ejecuta las once sesiones una vez y comprueba los 22 códigos en las líneas marcadas y que ninguna goroutine sobrevive
a su sesión:

```sh
go test -race -timeout 30s ./...
```

## Salida esperada

Las últimas líneas de la salida de la terminal son los hallazgos, uno por línea, en el orden de las sesiones: `<código> main.<función>
demo_<área>.go:<línea>`, o `<código> (process)` para los tres códigos del proceso entero. Cada uno de los 22 códigos del catálogo aparece al
menos una vez.

## Regenerar

La salida del ejemplo se graba con `tools/examples/record.sh otel-demo` (o `make examples-record EXAMPLE=otel-demo`). La grabación ejecuta
el ejemplo con `-record output`, que ejecuta la sesión cpu-hot y graba `output/report.json`, y luego ejecuta los comandos de este README en
`output/commands.txt`. La salida grabada es una instantánea de una ejecución.
