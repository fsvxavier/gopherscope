# problem-rt-gc-latency

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Un bucle asigna un búfer nuevo de 512 bytes en cada paso, mientras un conjunto vivo grande sigue alcanzable, así que el recolector corre casi todo el tiempo.

## Qué muestra

El síntoma es un servicio cuya latencia crece con el recolector de basura: una fracción grande del tiempo va a la recolección y a las asistencias que hacen las goroutines mientras corre la fase de marcado. El código plantado es la asignación en `defect`, en [main.go](main.go): `keep = make([]byte, 512)` corre unas 4096 veces por ronda, con GOGC en 10 y un conjunto vivo de 65536 objetos construido por `build`. La biblioteca traza el proceso durante dos segundos, lee el perfil de asignaciones en la misma sesión e informa `rt.gc_latency` cuando la fracción del tiempo en recolección supera `rt.gc_time_share` (0,10) o la fracción de asistencias de marcado supera `rt.gc_assist_share` (0,05). La ubicación viene del mayor asignador del usuario en `alloc_space` (RFC-0008 §5 R1, ADR-0013).

## Leer el informe

El defecto está plantado en `main.defect`. El informe grabado por `-record` tiene su hallazgo en `output/report.json`; los comandos siguientes leen solo el arreglo `findings` y la evidencia.

<!-- verify expect="rt\.gc_latency" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador puede usar.

**Título.** El título da la fracción del tiempo de trace gastada en recolección de basura: 31%.

<!-- verify expect="Garbage collection takes [0-9]+% of the trace time" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` da la función `main.defect`, el archivo `main.go` y la línea 47, que es la asignación que alimenta al recolector:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="keep = make\(\[\]byte, 512\)" -->
```sh
sed -n '47p' main.go
```

**Evidencia.** `gc_time_share` es 0,3105 del tiempo de trace, frente al umbral de 0,10. `gc_assist_share` es 0,2717 del tiempo de trace gastado en asistencias de marcado por las goroutines del programa, frente a 0,05.

<!-- verify expect="gc_time_share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El búfer se asigna una vez y se reutiliza en cada paso, así que el bucle no asigna nada y el recolector no tiene trabajo. No usa `sync.Pool`: bajo el detector de carreras un pool descarta parte de los `Put` a propósito, y la versión corregida volvería a asignar (RFC-0008 §10.1, 2026-11-27). `output-fixed/report.json` no tiene hallazgo de este código, y el comando siguiente no imprime nada:

<!-- verify expect="^$" reject="rt\.gc_latency" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep 'rt\.gc_latency' || true
```

## Ejecutar

<!-- verify expect="rt\.gc_latency main\.defect main\.go:[0-9]+" -->
```sh
./problem-rt-gc-latency
```

<!-- verify expect="^$" reject="rt\.gc_latency" -->
```sh
./problem-rt-gc-latency -fixed
```

Con `-fixed` el comando no imprime nada: las fracciones medidas de la versión corregida quedan por debajo de los umbrales.

El ejemplo fija GOGC en 10 mientras corre la carga y devuelve el valor anterior después. La sesión toma primero el trace y luego el perfil de asignaciones. Medido en este ejemplo: con el perfil primero, la ubicación fue inestable y nunca el bucle: la construcción del conjunto vivo (`main.build main.go:32`) o `(process)`; con el trace primero, es el bucle.

## Salida esperada

El defecto imprime un hallazgo: `rt.gc_latency`, la función `main.defect` y la línea 47 de `main.go`. El informe del defecto está en [output/report.json](output/report.json), y la salida de los comandos en [output/commands.txt](output/commands.txt).

La corrección es el cambio de `keep = make([]byte, 512)` dentro del bucle por un `buf := make([]byte, 512)` antes de él. El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regrabar

```sh
make examples-record EXAMPLE=problem-rt-gc-latency
```
