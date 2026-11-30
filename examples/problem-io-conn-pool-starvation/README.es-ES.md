# problem-io-conn-pool-starvation

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Treinta solicitudes comparten una conexión con un host, así que veintinueve de ellas esperan en el transporte por esa conexión.

## Qué muestra

El síntoma es un servicio cuyas llamadas salientes hacen cola aunque el host remoto esté sano: las goroutines no están lentas, esperan una
conexión libre. El código plantado es el transporte del defecto en [main.go](main.go): `MaxConnsPerHost` definido en 1, con treinta goroutines que
llaman a `fetch` a través de él. La biblioteca lee el volcado de goroutines e informa `io.conn_pool_starvation` para el grupo que espera en
`net/http.(*Transport).getConn`, cuando más de `pool_min_waiters` goroutines esperan allí (RFC-0007 §5 R2, ADR-0013). Esperar una conexión significa
que ninguna estaba libre, así que la confianza es alta. El servidor es un servidor local `net/http/httptest` (ADR-0021 ítem 5).

## Leer el informe

El defecto de este ejemplo está plantado en `main.fetch`. El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los comandos
siguientes leen solo el array `findings`.

<!-- verify expect="io\.conn_pool_starvation" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título cuenta las goroutines que esperan una conexión libre: 29. El subtipo `http` indica que la espera es por conexiones HTTP.

<!-- verify expect="[0-9]+ goroutines wait for a free connection" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.fetch`, el archivo `main.go` y la línea 46, que es la línea que recibe una respuesta del transporte,
donde las goroutines hacen cola por una conexión:

<!-- verify expect="main\.fetch" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="tr\.RoundTrip\(req\)" -->
```sh
sed -n '46p' main.go
```

**Evidencia.** `waiting_goroutines` vale 29 frente al umbral de 10.

<!-- verify expect="metric.{1,5}waiting_goroutines" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección ajuste `SetMaxOpenConns`, `SetMaxIdleConns` y `MaxConnsPerHost` a la concurrencia real, y cierre
el cuerpo de cada respuesta con `defer`. `output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'io.conn_pool_starvation' || true
```

## Ejecutar

<!-- verify expect="io\.conn_pool_starvation main\.fetch main\.go:[0-9]+" -->
```sh
./problem-io-conn-pool-starvation
```

<!-- verify expect="^$" reject="io\.conn_pool_starvation" -->
```sh
./problem-io-conn-pool-starvation -fixed
```

Con `-fixed` el comando no imprime nada: el transporte mantiene una conexión para cada solicitud, así que ninguna goroutine espera una conexión.

## Salida esperada

El defecto imprime un hallazgo: `io.conn_pool_starvation`, la función `main.fetch` y la línea de la ida y vuelta en `main.go`. El informe del defecto
está en [output/report.json](output/report.json), y la salida de los comandos está en [output/commands.txt](output/commands.txt).

La corrección es la diferencia entre `&http.Transport{MaxConnsPerHost: 1}` y `&http.Transport{MaxConnsPerHost: requests}`: cada solicitud puede tener
su propia conexión, así que ninguna espera en el pool. La corrección sugerida por la regla es el mismo límite, más la comprobación de que los cuerpos
de las respuestas se cierran, lo que hace el ejemplo.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-io-conn-pool-starvation
```
