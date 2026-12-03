# problem-mem-heap-escape

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Un constructor devuelve un puntero a una struct de 16 bytes, así que cada llamada la asigna en el heap.

## Qué muestra

El síntoma es una asignación en cada llamada de una función pequeña, que el compilador podría mantener en el marco del llamador. El código plantado
es `newItem` en [main.go](main.go). La regla tiene severidad baja: nombra la línea que asigna y pide a la persona que compruebe el escape con
`go build -gcflags='-m'` (RFC-0005 §5 R4).

## Leer el informe

El defecto de este ejemplo está plantado en `main.newItem`. El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los comandos
siguientes leen solo el array `findings`.

<!-- verify expect="mem\.heap_escape" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título cuenta los objetos pequeños que la línea envía al heap: 96,601,538.

<!-- verify expect="Line sends [0-9,]+ small objects to the heap" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.newItem`, el archivo `main.go` y la línea 35, que es la línea que devuelve un puntero a una struct pequeña,
de modo que la struct se asigna en el heap:

<!-- verify expect="main\.newItem" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="return &item\{ID: id\}" -->
```sh
sed -n '35p' main.go
```

**Evidencia.** `alloc_objects` vale 96601538 frente al umbral de 100000, y `avg_object_bytes` vale 16 frente a 128: muchos objetos pequeños, de unos 16
bytes cada uno.

<!-- verify expect="metric.{1,5}alloc_objects" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección compruebe el escape con `go build -gcflags='-m'` antes de cambiar nada; si se confirma, la
función devuelve un valor en lugar de un puntero. `output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'mem.heap_escape' || true
```

## Ejecutar

<!-- verify expect="mem\.heap_escape main\.newItem main\.go:[0-9]+" -->
```sh
./problem-mem-heap-escape
```

<!-- verify expect="^$" -->
```sh
./problem-mem-heap-escape -fixed
```

Con `-fixed` el comando no imprime nada.

## Salida esperada

El defecto imprime un hallazgo: `mem.heap_escape`, la función `main.newItem` y la línea del retorno de `&item` en `main.go`.

El informe del defecto está en [output/report.json](output/report.json), y la salida de los comandos está en [output/commands.txt](output/commands.txt).

La corrección es la diferencia entre `return &item{ID: id}` y `return item{ID: id}`: el valor se devuelve por copia y permanece en el marco del llamador.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-mem-heap-escape
```
