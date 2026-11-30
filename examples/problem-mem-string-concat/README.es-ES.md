# problem-mem-string-concat

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Una cadena crece con `+=` en cada paso, así que cada paso asigna una copia de la cadena entera.

## Qué muestra

El síntoma es una asignación que crece con el tamaño de la cadena construida en un bucle. El código plantado es `defect` en [main.go](main.go). La
regla nombra `runtime.concatstrings` en la pila con el número de asignaciones por encima de su umbral (RFC-0005 §5 R5).

## Leer el informe

El defecto de este ejemplo está plantado en `main.defect`. El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los comandos
siguientes leen solo el array `findings`.

<!-- verify expect="mem\.string_concat" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título cuenta las asignaciones de la concatenación en el bucle: 180,586.

<!-- verify expect="String concatenation in a loop makes [0-9,]+ allocations" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.defect`, el archivo `main.go` y la línea 37, que es la línea que añade un trozo a una cadena en cada
pasada del bucle, copiando la cadena entera cada vez:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="s \+= piece" -->
```sh
sed -n '37p' main.go
```

**Evidencia.** `alloc_objects` vale 180586 frente al umbral de 10000: cada `+=` asigna una cadena nueva.

<!-- verify expect="metric.{1,5}alloc_objects" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección use `strings.Builder`, con `Grow` cuando el tamaño sea previsible, o `strings.Join` para una
lista. `output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'mem.string_concat' || true
```

## Ejecutar

<!-- verify expect="mem\.string_concat main\.defect main\.go:[0-9]+" -->
```sh
./problem-mem-string-concat
```

<!-- verify expect="^$" -->
```sh
./problem-mem-string-concat -fixed
```

Con `-fixed` el comando no imprime nada.

## Salida esperada

El defecto imprime `mem.string_concat` en la línea del `+=` de `main.go`. La misma ejecución también imprime `cpu.gc_pressure (process)`: las copias
son trabajo del recolector.

El informe del defecto está en [output/report.json](output/report.json), y la salida de los comandos está en [output/commands.txt](output/commands.txt).

La corrección es la diferencia entre `s += piece` y los appends sobre un slice de bytes asignado una vez, que se reinicia en el mismo límite.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-mem-string-concat
```
