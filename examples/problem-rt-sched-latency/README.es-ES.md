# problem-rt-sched-latency

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Sesenta y cuatro goroutines de trabajo de CPU compiten por dos procesadores, así que cada una espera mucho su turno para ejecutarse.

## Qué muestra

El síntoma es un servicio cuyas peticiones esperan para ejecutarse: las goroutines están listas para trabajar y esperan un procesador, y la latencia crece con la carga. El código plantado es el bucle de `churn` en [main.go](main.go), iniciado 64 veces por `defect` con GOMAXPROCS 2. La biblioteca traza el proceso durante dos segundos y reporta `rt.sched_latency` cuando el percentil 99 del tiempo que una goroutine lista espera un procesador supera `rt.sched_p99` (10 ms). La ubicación es la función de usuario cuyas esperas listas suman más tiempo (RFC-0008 §5 R2, BE-F5-013).

## Leer el informe

El defecto está plantado en `main.churn`. El informe escrito por `-record` tiene el hallazgo en `output/report.json`; los comandos siguientes leen solo el arreglo `findings` y la evidencia.

<!-- verify expect="rt\.sched_latency" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador puede usar.

**Título.** El título da la espera de las goroutines listas: 907 ms en el percentil 99.

<!-- verify expect="Ready goroutines wait [0-9]+ ms for a processor" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` da la función `main.churn` y la línea 36, que es el trabajo que mantiene cada goroutine en ejecución:

<!-- verify expect="main\.churn" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="s = s\*6364136223846793005" -->
```sh
sed -n '36p' main.go
```

**Evidencia.** `runnable_wait_p99` es el percentil 99 de las esperas listas, frente al umbral de 10 ms; `gomaxprocs` es 2.

<!-- verify expect="runnable_wait_p99" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** La versión corregida usa un trabajador menos que los procesadores, así que un procesador queda libre para las goroutines de la sesión y del runtime, que de otro modo esperarían un procesador que los dos trabajadores nunca ceden. `output-fixed/report.json` no tiene hallazgo de este código, y el comando siguiente no imprime nada:

<!-- verify expect="^$" reject="rt\.sched_latency" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep 'rt\.sched_latency' || true
```

## Ejecutar

<!-- verify expect="rt\.sched_latency main\.churn main\.go:[0-9]+" -->
```sh
./problem-rt-sched-latency
```

<!-- verify expect="^$" reject="rt\.sched_latency" -->
```sh
./problem-rt-sched-latency -fixed
```

Con `-fixed` el comando no imprime nada: la espera medida de la versión corregida queda bajo el umbral. La corrección no es garantía: la espera depende de los procesadores que el host da al proceso, y se midió con la máquina libre (BE-F5-013, RFC-0008 §10.1, 2026-12-01).

## Salida esperada

El defecto imprime un hallazgo: `rt.sched_latency`, la función `main.churn` y la línea 36 de `main.go`. El informe del defecto está en [output/report.json](output/report.json), y la salida de los comandos en [output/commands.txt](output/commands.txt). El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

Nota sobre el entorno: en un contenedor con una cuota de CPU menor que el GOMAXPROCS que el ejemplo fija (una CPU para GOMAXPROCS 2), el defecto sigue informando `rt.sched_latency` y la versión corregida sigue sin informar nada, medido en 10 ejecuciones de cada una (RFC-0008 §10.1, 2026-12-01). La latencia es real en ese caso: el pod está subdimensionado.

## Regenerar

```sh
make examples-record EXAMPLE=problem-rt-sched-latency
```
