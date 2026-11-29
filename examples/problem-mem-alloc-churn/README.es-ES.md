# problem-mem-alloc-churn

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Un bucle construye un slice desde vacío en cada ronda, así que el runtime asigna de nuevo los arrays de cada crecimiento, una y otra vez.

## Qué muestra

El síntoma es una tasa de asignación alta en una función pequeña, con poca memoria retenida. El código plantado es `defect` en [main.go](main.go). La
regla lee el perfil de asignación y nombra el subtipo `growslice` por el marco del runtime (RFC-0005 §5 R2). La sesión toma también el perfil de CPU,
que da el subtipo.

## Leer el informe

El defecto de este ejemplo está plantado en `main.defect`. El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los comandos
siguientes leen solo el array `findings`.

<!-- verify expect="mem\.alloc_churn" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título indica la memoria que asigna el crecimiento: hasta 5,4 GiB. El subtipo `growslice` dice que el slice crece por `append`. El
informe tiene un segundo hallazgo, `cpu.gc_pressure`, que esta sección no cubre.

<!-- verify expect="Slice growth without preallocation adds up to [0-9.]+ GiB" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.defect`, el archivo `main.go` y la línea 32, que es la línea que hace `append` a un slice sin capacidad,
así que se copia de nuevo en cada crecimiento:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="buf = append\(buf, i\)" -->
```sh
sed -n '32p' main.go
```

**Evidencia.** `alloc_space` vale unos 5,8 GB frente al umbral de unos 583 MB, y `alloc_share` vale 0,9995 frente a 0,1.

<!-- verify expect="metric.{1,5}alloc_space" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección preasigne el slice con `make([]T, 0, n)` antes del bucle, cuando `n` se conoce.
`output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'mem.alloc_churn' || true
```

## Ejecutar

<!-- verify expect="mem\.alloc_churn main\.defect main\.go:[0-9]+" -->
```sh
./problem-mem-alloc-churn
```

<!-- verify expect="(?s).*" reject="mem\.alloc_churn" -->
```sh
./problem-mem-alloc-churn -fixed
```

Con `-fixed` el comando puede imprimir otros códigos, y la prueba comprueba que `mem.alloc_churn` no aparece. El bucle corregido es un bucle ocupado
por sí mismo, así que `cpu.busy_loop` en `corrected` es lo esperado y no es un problema de este ejemplo.

## Salida esperada

El defecto imprime `mem.alloc_churn` en la línea del `append` de `main.go`. La misma ejecución también imprime `cpu.gc_pressure (process)`: el
crecimiento del slice también es trabajo del recolector.

El informe del defecto está en [output/report.json](output/report.json), y la salida de los comandos está en [output/commands.txt](output/commands.txt).

La corrección es la diferencia entre un slice construido desde `var buf []int` en cada ronda y un `make([]int, 0, size)` antes del bucle, con la
longitud reiniciada en cada ronda.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-mem-alloc-churn
```
