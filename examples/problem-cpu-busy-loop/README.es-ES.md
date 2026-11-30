# problem-cpu-busy-loop

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Un bucle nunca espera y mantiene un núcleo ocupado, así que el informe nombra el bucle como un bucle ocupado.

## Qué muestra

El síntoma es un núcleo al 100% en una función que nunca se bloquea. El código plantado es `Spin` en [main.go](main.go), llamado desde `defect`. La
pila bajo el bucle es poco profunda, que es la condición de `cpu.busy_loop` (RFC-0004 §5 R6, `cpu.busy_max_depth`): el informe señala `Spin`.

## Leer el informe

El defecto de este ejemplo está plantado en `main.Spin`. El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los comandos
siguientes leen solo el array `findings`.

<!-- verify expect="cpu\.busy_loop" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título indica la CPU que usa el bucle sin bloquearse: 107% de un núcleo.

<!-- verify expect="Busy loop with no blocking uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.Spin`, el archivo `main.go` y la línea 29, que es la línea que ejecuta la aritmética del cuerpo del
bucle, la que mantiene un núcleo ocupado hasta que el programa se detiene:

<!-- verify expect="main\.Spin" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="n = n\*6364136223846793005" -->
```sh
sed -n '29p' main.go
```

**Evidencia.** `core_fraction` vale 1,065 de un núcleo frente al umbral de 0,9: el bucle nunca espera, así que sus muestras llenan el perfil.

<!-- verify expect="metric.{1,5}core_fraction" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección sustituya la espera activa por un canal bloqueante, un `sync.Cond` o un `time.Ticker`, y
respete el contexto. `output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu.busy_loop' || true
```

## Ejecutar

<!-- verify expect="cpu\.busy_loop main\.Spin main\.go:[0-9]+" -->
```sh
./problem-cpu-busy-loop
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-busy-loop -fixed
```

Con `-fixed` el comando no imprime nada.

## Salida esperada

El defecto imprime un hallazgo: `cpu.busy_loop`, la función `main.Spin` y la línea del bucle en `main.go`.

El informe del defecto está en [output/report.json](output/report.json), y la salida de los comandos está en
[output/commands.txt](output/commands.txt).

La corrección es la diferencia entre un bucle sin espera y un ticker: la misma aritmética corre en ráfagas acotadas, y la goroutine espera entre
ellas.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-cpu-busy-loop
```
