# problem-conc-deadlock

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Dos goroutines toman dos mutex en órdenes opuestos y quedan bloqueadas una con la otra, y otras cincuenta esperan detrás de ellas al primer mutex.

## Qué muestra

El síntoma es un conjunto de solicitudes que nunca terminan mientras el proceso está activo, todas esperando el mismo lock. El código plantado
está en [main.go](main.go): `deadlock` inicia una goroutine que toma `a` y luego `b`, y otra que toma `b` y luego `a`, de modo que cada una
retiene el mutex que la otra necesita. Cincuenta goroutines iniciadas por `deadlock` esperan a `a` en `wait`. La biblioteca lee el volcado de
goroutines e informa `conc.deadlock` para el grupo que lleva más tiempo esperando, cuando la parte de goroutines de la aplicación en una espera
de sincronización supera `stuck_fraction` (RFC-0006 §5 R3, ADR-0013).

## Leer el informe

El defecto de este ejemplo está plantado en `main.wait`. El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los comandos
siguientes leen solo el array `findings`.

<!-- verify expect="conc\.deadlock" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título indica que todas las goroutines del programa están atascadas esperando un lock.

<!-- verify expect="100% of the goroutines are stuck waiting" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.wait`, el archivo `main.go` y la línea 32, que es la línea que toma el primer lock de un par, la
espera que nunca regresa:

<!-- verify expect="main\.wait" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="a\.Lock\(\)" -->
```sh
sed -n '32p' main.go
```

**Evidencia.** `stuck_fraction` vale 1 frente al umbral de 0,5: todas las goroutines de la instantánea están detenidas en un lock.

<!-- verify expect="metric.{1,5}stuck_fraction" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección tome los locks en un único orden, difiera cada `Unlock` justo después de su `Lock`, y no
haga E/S mientras un lock está retenido. `output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'conc\.deadlock' || true
```

## Ejecutar

<!-- verify expect="conc\.deadlock main\.wait main\.go:[0-9]+" -->
```sh
./problem-conc-deadlock
```

<!-- verify expect="^$" reject="conc\.deadlock" -->
```sh
./problem-conc-deadlock -fixed
```

Con `-fixed` el comando no imprime nada: cada goroutine toma `a` antes que `b`, así que todas terminan y ninguna queda bloqueada.

## Salida esperada

El defecto imprime un hallazgo: `conc.deadlock`, la función `main.wait` y la línea de su `Lock` en `main.go`. El informe del defecto está en
[output/report.json](output/report.json), y la salida de los comandos está en [output/commands.txt](output/commands.txt).

El ejemplo ejecuta la biblioteca con `conc.stuck_min_minutes` en 0, en lugar del valor por defecto 1. El runtime escribe los minutos que una
goroutine ha esperado solo después de que el recolector de basura la haya recorrido, y una instantánea tomada de inmediato no los tiene, así que
el valor por defecto no contaría nada. Con 0, la regla verifica la forma del problema: la parte de goroutines atascadas en una sincronización, y
el grupo que espera. Los minutos en sí los prueban los fixtures grabados de `detector/conc` (RFC-0006 §10.1), no este ejemplo.

La corrección es la diferencia entre `a.Lock(); b.Lock()` en una goroutine y `b.Lock(); a.Lock()` en la otra, para el mismo orden en todas, `a`
y luego `b`: ninguna goroutine espera a un mutex que otra retiene para siempre.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

Las goroutines del defecto no se liberan. Go permite que una goroutine desbloquee un mutex que otra bloqueó, así que una liberación es posible en
principio, pero un `Unlock` desde fuera del par deja desbalanceadas las llamadas `Unlock` propias del par, y un `Unlock` desbalanceado es un
error fatal (`sync: unlock of unlocked mutex`). Por eso las goroutines permanecen bloqueadas hasta que termina el proceso, lo que este ejemplo
acepta. El test ejecuta el defecto en un proceso hijo por esa razón, de modo que las goroutines del defecto nunca aparecen en el volcado del test
que verifica la versión corregida, sea cual sea el orden de los tests (`-count`, `-shuffle`).

## Regenerar

```sh
make examples-record EXAMPLE=problem-conc-deadlock
```
