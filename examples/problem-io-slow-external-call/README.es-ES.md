# problem-io-slow-external-call

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Ochenta goroutines llaman a un servidor que responde tarde, sin plazo, así que cada una espera en la red todo el tiempo que tarda el servidor.

## Qué muestra

El síntoma es un manejador de solicitudes que espera a un servicio externo: muchas goroutines se acumulan en la espera de red, y permanecen ahí
mientras el servicio esté lento. El código plantado es `fetch` en [main.go](main.go): una ida y vuelta por un `http.Transport` sin plazo, cuya línea
señala el informe. La biblioteca lee el perfil de goroutines e informa `io.slow_external_call` para el grupo de goroutines que esperan en esa llamada,
cuando son más de `extcall_min_goroutines` (RFC-0007 §5 R1, ADR-0013). El servidor es un servidor local `net/http/httptest`, así que ninguna red sale
del proceso (ADR-0021 ítem 5).

## Leer el informe

El defecto de este ejemplo está plantado en `main.fetch`. El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los comandos
siguientes leen solo el array `findings`.

<!-- verify expect="io\.slow_external_call" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título cuenta las goroutines que esperan una llamada externa lenta: 80.

<!-- verify expect="[0-9]+ goroutines wait on a slow external call" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.fetch`, el archivo `main.go` y la línea 49, que es la línea que espera la respuesta de un servicio
externo sin timeout:

<!-- verify expect="main\.fetch" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="tr\.RoundTrip\(req\)" -->
```sh
sed -n '49p' main.go
```

**Evidencia.** `waiting_goroutines` vale 80 frente al umbral de 50: las goroutines esperan la misma llamada al mismo tiempo.

<!-- verify expect="metric.{1,5}waiting_goroutines" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección ponga `context.WithTimeout` en cada llamada externa, defina `Timeout` en el `http.Client`, y use
`QueryContext` en las consultas. `output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'io.slow_external_call' || true
```

## Ejecutar

<!-- verify expect="io\.slow_external_call main\.fetch main\.go:[0-9]+" -->
```sh
./problem-io-slow-external-call
```

<!-- verify expect="^$" reject="io\.slow_external_call" -->
```sh
./problem-io-slow-external-call -fixed
```

Con `-fixed` el comando no imprime nada: cada solicitud tiene un plazo de 100 ms, así que su goroutine termina antes de la instantánea.

## Salida esperada

El defecto imprime un hallazgo: `io.slow_external_call`, la función `main.fetch` y la línea de la ida y vuelta en `main.go`. Su confianza es `low`, no el
`medium` de RFC-0007 §5 R1: con una instantánea y ningún minuto de espera, un recuento de goroutines en vuelo todavía no es prueba de una llamada
lenta. La regla mantiene `medium` solo con los minutos por encima de `extcall_min_minutes`, o con un par de instantáneas, como registra RFC-0007
§10.1 (BE-F1-014, 2026-11-26). El ejemplo toma una instantánea, así que la confianza es `low`.

El informe del defecto está en [output/report.json](output/report.json), y la salida de los comandos está en [output/commands.txt](output/commands.txt).

La corrección es la diferencia entre `http.NewRequestWithContext(context.Background(), ...)` y `context.WithTimeout(context.Background(), 100 * time.Millisecond)`
en la misma solicitud: la ida y vuelta retorna cuando pasa el plazo, en lugar de esperar a un servidor que no responde a tiempo.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-io-slow-external-call
```
