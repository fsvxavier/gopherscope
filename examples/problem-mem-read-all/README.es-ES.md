# problem-mem-read-all

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Un archivo de 16 MiB se lee entero en memoria en cada ronda, cuando leerlo en flujo retendría solo un pequeño búfer.

## Qué muestra

El síntoma es una asignación tan grande como el archivo, una vez por solicitud. El código plantado es `defect` en [main.go](main.go): `os.ReadFile`
sobre un archivo temporal de 16 MiB. La regla lee la asignación del tamaño del archivo y nombra la llamada (RFC-0005 §5 R3); solo cuentan las
muestras de la propia lectura. El ejemplo crea y elimina su archivo temporal en el directorio temporal del sistema. El umbral de crecimiento
`mem.leak_min_growth_bytes` se sube a 64 MiB en [main.go](main.go), para que el búfer transitorio no se informe como fuga; el umbral pertenece al
ejemplo (ADR-0013).

## Leer el informe

El defecto de este ejemplo está plantado en `main.defect`. El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los comandos
siguientes leen solo el array `findings`.

<!-- verify expect="mem\.read_all" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título indica la memoria que asignan las lecturas: hasta 7,2 GiB.

<!-- verify expect="Reading whole inputs into memory adds up to [0-9.]+ GiB" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.defect`, el archivo `main.go` y la línea 50, que es la línea que lee un archivo entero en un solo búfer:

<!-- verify expect="main\.defect" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="os\.ReadFile\(name\)" -->
```sh
sed -n '50p' main.go
```

**Evidencia.** `alloc_space` vale 7721287680 bytes frente al umbral de 8388608, con `avg_object_bytes` en 16785408: cada lectura toma un búfer del
tamaño del archivo.

<!-- verify expect="metric.{1,5}alloc_space" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección procese la entrada como flujo con `io.Copy`, `json.Decoder` o `bufio.Scanner`; si hace falta el
contenido completo, limite el tamaño antes de la lectura. `output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'mem.read_all' || true
```

## Ejecutar

<!-- verify expect="mem\.read_all main\.defect main\.go:[0-9]+" -->
```sh
./problem-mem-read-all
```

<!-- verify expect="(?s).*" reject="mem\.read_all" -->
```sh
./problem-mem-read-all -fixed
```

Con `-fixed` el comando puede imprimir otros códigos, y la prueba comprueba que `mem.read_all` no aparece.

## Salida esperada

El defecto imprime un hallazgo: `mem.read_all`, la función `main.defect` y la línea de la llamada `os.ReadFile` en `main.go`. La regla cuenta la
lectura en sí: la pequeña asignación que `os.ReadFile` hace para la ruta queda por debajo de la lectura y no cuenta (RFC-0005 §10.1).

La corrección es la diferencia entre `os.ReadFile` e `io.Copy` hacia `io.Discard` sobre un archivo abierto: los bytes se transmiten en flujo, y no
se conserva ninguna copia del archivo.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-mem-read-all
```
