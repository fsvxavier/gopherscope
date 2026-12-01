# problem-conc-low-parallelism

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Dieciséis workers toman un bloqueo global antes de cada paso corto de trabajo, así que solo uno corre a la vez y los procesadores quedan casi ociosos.

## Qué muestra

El síntoma es un servicio con muchos núcleos que usa solo una fracción de ellos mientras está ocupado. El código plantado es el bloqueo en `work`, en [main.go](main.go): cada worker llama `mu.Lock()` sobre el mismo `sync.Mutex`, así que los dieciséis esperan en cola. La biblioteca traza el proceso durante dos segundos e informa `conc.low_parallelism` cuando el uso de procesadores `u = ProcBusy / (Duration × Procs)` queda por debajo de `conc.parallel_min_util` (0,30) y un punto de sincronización del usuario concentra más de `conc.parallel_wait_share` (0,50) del tiempo bloqueado. Ese punto es la ubicación (RFC-0008 §5 R3, ADR-0013).

## Leer el informe

El defecto está plantado en `main.work`. El informe grabado por `-record` tiene su hallazgo en `output/report.json`; los comandos siguientes leen solo el arreglo `findings` y la evidencia.

<!-- verify expect="conc\.low_parallelism" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador puede usar.

**Título.** El título da la fracción de ociosidad de los procesadores bajo carga: 86% ociosos.

<!-- verify expect="Processors are [0-9]+% idle under load" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` da la función `main.work`, el archivo `main.go` y la línea 60, que es el bloqueo que todos los workers esperan:

<!-- verify expect="main\.work" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="mu\.Lock\(\)" -->
```sh
sed -n '60p' main.go
```

**Evidencia.** `utilization` es 0,1387 de los procesadores, frente al umbral de 0,30; `wait_share` es 0,8728 del tiempo bloqueado en ese bloqueo, frente a 0,50. `idle_share` es 1 menos la utilización: 0,8613.

<!-- verify expect="utilization" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** Cada worker tiene su propio bloqueo, así que los pasos de workers distintos ya no esperan unos a otros. `output-fixed/report.json` no tiene hallazgo de este código, y el comando siguiente no imprime nada:

<!-- verify expect="^$" reject="conc\.low_parallelism" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep 'conc\.low_parallelism' || true
```

## Ejecutar

<!-- verify expect="conc\.low_parallelism main\.work main\.go:[0-9]+" -->
```sh
./problem-conc-low-parallelism
```

<!-- verify expect="^$" reject="conc\.low_parallelism" -->
```sh
./problem-conc-low-parallelism -fixed
```

Con `-fixed` el comando no imprime nada: los procesadores quedan lo bastante ocupados, así que la regla no dispara.

El ejemplo fija GOMAXPROCS en 16 antes de que empiece el trace y devuelve el valor anterior al terminar la carga, para que el trace lea el mismo valor en cualquier máquina. La sesión corre solo la carga de este ejemplo. En BE-F5-005 (examples/otel-demo), una carga de GC en la misma ventana llevó el uso a 0,285 a 0,299 frente a 0,30, por eso este ejemplo tiene una sesión propia.

## Salida esperada

El defecto imprime un hallazgo: `conc.low_parallelism`, la función `main.work` y la línea 60 de `main.go`. El informe del defecto está en [output/report.json](output/report.json), y la salida de los comandos en [output/commands.txt](output/commands.txt).

La corrección es el cambio de un `sync.Mutex` compartido por todos los workers a un `sync.Mutex` por worker (`var own sync.Mutex` dentro de cada goroutine). El trabajo de cada paso es el mismo; solo cambia el bloqueo, así que los workers corren en paralelo. El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regrabar

```sh
make examples-record EXAMPLE=problem-conc-low-parallelism
```
