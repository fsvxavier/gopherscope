# problem-mem-leak

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Un mapa de paquete gana una entrada de 256 KiB en cada paso y nunca pierde ninguna, así que su espacio en uso crece durante toda la ventana.

## Qué muestra

El síntoma es memoria que crece con el tiempo y nunca se libera. El código plantado es `defect` en [main.go](main.go). La sesión toma dos
instantáneas del heap separadas 1 s, cada una después de una recolección de basura (`ForceGC`, para que el perfil no vaya por detrás de la sesión
anterior del mismo proceso), y la regla compara el crecimiento de cada punto de asignación (RFC-0005 §5 R1, `mem.leak`, confianza media). El umbral
de crecimiento `mem.leak_min_growth_bytes` se baja del valor por defecto a 1 MiB en [main.go](main.go): la ventana dura dos segundos, y el
crecimiento por defecto no aparecería en ella. El umbral pertenece al ejemplo; el valor por defecto se mantiene en la biblioteca (ADR-0013).

## Leer el informe

El defecto de este ejemplo está plantado en `main.defect`. El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los comandos
siguientes leen solo el array `findings`.

<!-- verify expect="mem\.leak" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título indica la memoria que sigue en uso entre las dos instantáneas: 23 MiB.

<!-- verify expect="Retained memory grows [0-9]+ MiB between snapshots" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.defect`, el archivo `main.go` y la línea 34, que es la línea que guarda un bloque en una caché que nada
vacía:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="cache\[i\] = block" -->
```sh
sed -n '34p' main.go
```

**Evidencia.** `inuse_growth` vale 23984546 bytes frente al umbral de 1048576: la memoria en uso crece entre las dos instantáneas del heap.

<!-- verify expect="metric.{1,5}inuse_growth" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección dé a cada caché un límite y una caducidad, elimine las entradas del mapa cuando termina su
dueño, y copie el slice que retiene un array grande. `output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'mem.leak' || true
```

## Ejecutar

<!-- verify expect="mem\.leak main\.defect main\.go:[0-9]+" -->
```sh
./problem-mem-leak
```

<!-- verify expect="^$" -->
```sh
./problem-mem-leak -fixed
```

Con `-fixed` el comando no imprime nada.

## Salida esperada

El defecto imprime un hallazgo: `mem.leak`, la función `main.defect` y la línea de la asignación al mapa en `main.go`.

El informe del defecto está en [output/report.json](output/report.json), y la salida de los comandos está en [output/commands.txt](output/commands.txt).

La corrección es la diferencia entre `cache[i] = block` en cada paso y `bounded[i%4] = block`: se rellenan cuatro claves al arrancar el programa y se
sobrescriben por turnos, así que el mapa no crece durante la sesión.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-mem-leak
```
