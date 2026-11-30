# problem-io-n-plus-one

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Una lista hace una consulta por cada uno de sus cincuenta elementos, en un bucle, cuando bastaría una consulta para toda la lista.

## Qué muestra

El síntoma es una solicitud cuyo tiempo en la base de datos crece con el número de filas que lista: cada fila cuesta una ida y vuelta. El código
plantado es `listOrders` en [main.go](main.go): un bucle que llama a `getItem`, el punto de entrada de acceso a datos, una vez por cada elemento.
La base de datos es un driver en proceso de `pkg/sqltest` que gasta 1 ms de CPU en cada consulta, así que el coste aparece en el perfil de CPU, y
ninguna red sale del proceso (ADR-0021 ítem 5). La biblioteca lee el perfil de CPU e informa `io.n_plus_one` en la línea del bucle que llama a
`getItem`, cuando esa línea toma más de `nplus_share` de las muestras que pasan por `database/sql` y esas muestras superan `nplus_min_share` del
perfil (RFC-0007 §5 R3, ADR-0013). La confianza de esta regla es siempre `low`: el perfil muestra la concentración, y el README del hallazgo indica
al lector que compruebe que la llamada está dentro de un bucle.

## Leer el informe

El defecto de este ejemplo está plantado en `main.listOrders`. El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los
comandos siguientes leen solo el array `findings`.

<!-- verify expect="io\.n_plus_one" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título indica que una línea toma todas las muestras de las llamadas a la base de datos: 100%.

<!-- verify expect="One line accounts for [0-9]+% of the CPU samples in database calls" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.listOrders`, el archivo `main.go` y la línea 66, que es la línea que llama a la base de datos una vez
por cada pedido, dentro del bucle:

<!-- verify expect="main\.listOrders" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="getItem\(ctx, db, id\)" -->
```sh
sed -n '66p' main.go
```

**Evidencia.** `sql_share` vale 0,995 frente al umbral de 0,6, y `sql_total_share` vale 0,8739 frente a 0,1: las llamadas a la base de datos de esta
línea son la mayor parte del trabajo.

<!-- verify expect="metric.{1,5}sql_share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección obtenga todo de una vez con `WHERE id = ANY($1)` o un `JOIN`, y cargue por lotes.
`output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'io.n_plus_one' || true
```

## Ejecutar

<!-- verify expect="io\.n_plus_one main\.listOrders main\.go:[0-9]+" -->
```sh
./problem-io-n-plus-one
```

<!-- verify expect="(?s).*" reject="io\.n_plus_one" -->
```sh
./problem-io-n-plus-one -fixed
```

Con `-fixed` el comando imprime `cpu.busy_loop main.process main.go:<line>` y nada sobre la base de datos: la lista se lee con una consulta, y las
filas se suman en el propio código del programa.

## Salida esperada

El defecto imprime un hallazgo: `io.n_plus_one`, la función `main.listOrders` y la línea de la llamada `getItem` en `main.go`. El informe del
defecto está en [output/report.json](output/report.json), y la salida de los comandos está en [output/commands.txt](output/commands.txt).

La corrección es la diferencia entre un `getItem` por elemento en un bucle y un `SELECT value FROM items` para toda la lista, seguido del trabajo
propio del programa sobre las filas (`process`).

La versión corregida tiene otro hallazgo, y es lo esperado. `process` es una suma de cuadrados sobre una tabla, repetida 10 000 veces, que es trabajo
de CPU en el código del propio programa, así que la biblioteca informa `cpu.busy_loop` en él con severidad `medium` (RFC-0004 §5 R6). No forma parte
del problema N+1 y no es un hallazgo `high` ni `critical`, así que la prueba del ejemplo lo admite (RFC-0016 §10.1, 2026-11-27, ítem 3). Está en
[output-fixed/report.json](output-fixed/report.json).

La biblioteca también necesita que las muestras del driver lleguen al análisis. Hasta el 2026-11-27 la autoexclusión descartaba toda muestra con un
marco de `pkg/sqltest`, lo que dejaba a este ejemplo con unas 15 muestras de unas 200 (RFC-0003 §10.1, 2026-11-27, BE-F1-018). La exención ahora
conserva `pkg/sqltest`, como conserva `internal/testprog`.

## Regenerar

```sh
make examples-record EXAMPLE=problem-io-n-plus-one
```
