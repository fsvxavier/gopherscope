# problem-cpu-gc-pressure

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Un bucle asigna memoria en cada paso mientras un conjunto grande sigue siendo alcanzable, así que el recolector tiene que volver a marcarlo una y otra vez.

## Qué muestra

El síntoma es CPU gastada en `runtime.mallocgc` y en el recolector, con un conjunto vivo grande. El código plantado es `defect` en
[main.go](main.go): un bucle asigna un slice de 256 bytes en cada paso, junto a 1<<18 objetos vivos. La biblioteca informa `cpu.gc_pressure` con
la parte del recolector y de `mallocgc`, y nombra en su evidencia al mayor asignador (RFC-0004 §5 R4).

## Leer el informe

El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los comandos siguientes leen solo el array `findings`.

<!-- verify expect="cpu\.gc_pressure" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título indica la parte de la CPU que toma el recolector de basura: 54%.

<!-- verify expect="Garbage collector \(GC\) uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** este código no tiene función en su `location`: el recolector es el runtime, así que la regla nombra a los asignadores en la evidencia
(`alloc_space_top`) y no un marco de su código.

<!-- verify expect="function.{1,4}\x22\x22" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

**Evidencia.** `gc_share` vale 0,54 frente al umbral de 0,25. Sus entradas `alloc_space_top` muestran los asignadores que crean la basura, el
mayor por encima del 99% de la memoria asignada.

<!-- verify expect="metric.{1,5}gc_share" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección empiece por el mayor asignador de la evidencia, reutilice búferes con `sync.Pool` y
preasigne slices y mapas con una capacidad conocida. `output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'cpu\.gc_pressure' || true
```

## Ejecutar

<!-- verify expect="cpu\.gc_pressure \(process\)" -->
```sh
./problem-cpu-gc-pressure
```

<!-- verify expect="^$" -->
```sh
./problem-cpu-gc-pressure -fixed
```

Con `-fixed` el comando no imprime nada.

## Salida esperada

El defecto imprime `cpu.gc_pressure (process)`. Este hallazgo es de todo el proceso: no tiene función, archivo ni línea, por diseño, porque el coste
es del recolector y no de una línea (RFC-0004 §5 R4 y §10.1). Su evidencia nombra al mayor asignador, en el informe.

El informe del defecto está en [output/report.json](output/report.json), y la salida de los comandos está en
[output/commands.txt](output/commands.txt).

La corrección es la diferencia entre `make([]byte, 256)` dentro del bucle y un búfer asignado antes del bucle, que se ordena en cada ronda. El
bucle no asigna nada.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-cpu-gc-pressure
```
