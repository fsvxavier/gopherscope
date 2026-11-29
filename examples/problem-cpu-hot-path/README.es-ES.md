# problem-cpu-hot-path

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Un bucle en una función ocupa casi toda la CPU de la ventana, y el informe señala su línea.

## Qué muestra

El síntoma es un servicio cuya CPU está ocupada en una función de usuario. El código plantado es `Hot` en [main.go](main.go): un generador
multiplicativo que se ejecuta hasta que termina la ventana, llamado a través de seis marcos de `deep`. La biblioteca informa `cpu.hot_path` en el
bucle (RFC-0004 §5 R1, umbral `cpu.hot_path_share`, ADR-0013). Los seis marcos mantienen la pila más profunda que `cpu.busy_max_depth`, así que
`cpu.busy_loop` no reclama las mismas muestras (RFC-0004 §5 R6).

## Leer el informe

El defecto de este ejemplo está plantado en `main.Hot`. El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los comandos
siguientes leen solo el array `findings`.

<!-- verify expect="cpu\.hot_path" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título indica la parte de la CPU que toma la función: 100%.

<!-- verify expect="Function uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.Hot`, el archivo `main.go` y la línea 30, que es la línea que ejecuta la aritmética del bucle
caliente, la función que toma toda la CPU:

<!-- verify expect="main\.Hot" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="x = x\*6364136223846793005" -->
```sh
sed -n '30p' main.go
```

**Evidencia.** `flat_share` vale 0,9953 frente al umbral de 0,15: el tiempo se gasta en el código propio de la función, no en las funciones que
llama.

<!-- verify expect="metric.{1,5}flat_share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección busque bucles anidados, búsquedas lineales y conversiones repetidas en este código; la guía
muestra cómo confirmarlo con un benchmark. `output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu.hot_path' || true
```

## Ejecutar

<!-- verify expect="cpu\.hot_path main\.Hot main\.go:[0-9]+" -->
```sh
./problem-cpu-hot-path
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-hot-path -fixed
```

Con `-fixed` el informe no tiene `cpu.hot_path` en este archivo, y el comando no imprime nada.

## Salida esperada

El defecto imprime un hallazgo: `cpu.hot_path`, la función `main.Hot` y la línea del bucle en `main.go`.

El informe del defecto está en [output/report.json](output/report.json), y la salida de los comandos está en
[output/commands.txt](output/commands.txt).

La corrección es la diferencia entre `Hot` en un bucle `for ctx.Err() == nil` y un bucle acotado seguido de `<-ctx.Done()`.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-cpu-hot-path
```
