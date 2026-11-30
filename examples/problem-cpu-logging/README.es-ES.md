# problem-cpu-logging

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Un bucle escribe una línea de log por elemento en el camino caliente, y el tiempo se va en el formateo del logger.

## Qué muestra

El síntoma es CPU gastada en `log/slog` en un camino que se ejecuta para cada solicitud. El código plantado es `defect` en [main.go](main.go). Los
argumentos son cadenas y enteros, así que el coste es del logger, y no de la reflexión (RFC-0004 §5 R5). La regla tiene confianza y severidad
`medium`, tal como la define PRJ-04 §3.1.

## Leer el informe

El defecto de este ejemplo está plantado en `main.defect`. El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los
comandos siguientes leen solo el array `findings`.

<!-- verify expect="cpu\.logging" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título indica la parte de la CPU que consume el logging en el camino crítico: 94%.

<!-- verify expect="Logging on a critical path uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.defect`, el archivo `main.go` y la línea 35, que es la línea que escribe una línea de log por cada
elemento del bucle, en el camino que más recorre el programa:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="logger\.Info\(.item" -->
```sh
sed -n '35p' main.go
```

**Evidencia.** `share` vale 0,9439 frente al umbral de 0,1: la llamada de logging toma casi todas las muestras del bucle.

<!-- verify expect="metric.{1,5}share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección saque el logging del bucle, use campos estructurados en lugar de `fmt.Sprintf`, y proteja los
mensajes costosos con una comprobación de nivel. `output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu.logging' || true
```

## Ejecutar

<!-- verify expect="cpu\.logging main\.defect main\.go:[0-9]+" -->
```sh
./problem-cpu-logging
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-logging -fixed
```

Con `-fixed` el comando no imprime nada.

## Salida esperada

El defecto imprime un hallazgo: `cpu.logging`, la función `main.defect` y la línea del `logger.Info` en `main.go`.

El informe del defecto está en [output/report.json](output/report.json), y la salida de los comandos está en
[output/commands.txt](output/commands.txt).

La corrección es la diferencia entre un `logger.Info` por elemento y una única línea al principio. El resto de la ventana hace el mismo trabajo de
CPU, sin logging.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-cpu-logging
```
