# problem-conc-thread-creation

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Las goroutines `readers` se bloquean en llamadas al sistema crudas (máximo entre 200 y 25 veces `GOMAXPROCS`), así que el runtime crea un hilo del sistema para cada una.

## Qué muestra

El síntoma es un proceso cuyo número de hilos crece con el número de llamadas bloqueantes en vuelo, mientras sus goroutines parecen ociosas. El
código plantado es `block` en [main.go](main.go): una lectura (`read`) sobre un descriptor de pipe crudo con `syscall.Read`, donde cada llamada
retiene su hilo del sistema hasta que se escribe en el pipe. La biblioteca lee el perfil `threadcreate` e informa `conc.thread_creation` cuando los
hilos creados superan a la vez `GOMAXPROCS` por `threads_factor` y `threads_min` (RFC-0006 §5 R6, ADR-0013).

Este hallazgo no tiene lugar. Las pilas del perfil `threadcreate` están vacías (cada marco es `0x0`), así que la biblioteca informa el proceso
como un todo, con el lugar `(process)`. La verificación del ejemplo es, por tanto, por código, como ocurre con `cpu.gc_pressure` (RFC-0016 §10.1,
2026-11-27 ítem 1, y RFC-0004 §10.1).

## Leer el informe

El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los comandos siguientes leen solo el array `findings`.

<!-- verify expect="conc\.thread_creation" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título cuenta los hilos del sistema operativo que creó el programa: 169, por encima de lo esperado.

<!-- verify expect="System threads add up to [0-9]+, above the expected" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** este código no tiene función en su `location`: la regla lee el número de hilos del runtime, no un marco de su código. La evidencia de
abajo es la medida que usó la regla.

<!-- verify expect="function.{1,4}\x22\x22" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

**Evidencia.** `threadcreate_total` vale 169 frente al umbral de 80, con `gomaxprocs` en 8. Los hilos vienen de las llamadas bloqueantes que salen
del planificador de Go, así que el código que hay que leer es el que las hace.

<!-- verify expect="metric.{1,5}threadcreate_total" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección ponga un semáforo alrededor de las llamadas cgo y de la E/S masiva de archivos, y revise el
uso de `runtime.LockOSThread`. `output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'conc\.thread_creation' || true
```

## Ejecutar

<!-- verify expect="conc\.thread_creation \(process\)" -->
```sh
./problem-conc-thread-creation
```

<!-- verify expect="^$" reject="conc\.thread_creation" -->
```sh
./problem-conc-thread-creation -fixed
```

Con `-fixed` el comando no imprime nada: los lectores pasan por el poller de red de `os.File`, que aparca cada goroutine sin un hilo.

## Salida esperada

El defecto imprime un hallazgo: `conc.thread_creation` en `(process)`, porque el perfil no tiene marco de usuario que nombrar. El informe del
defecto está en [output/report.json](output/report.json), y la salida de los comandos está en [output/commands.txt](output/commands.txt).

El ejemplo espera hasta que el runtime crea los hilos de los lectores antes de que empiece la sesión, para que la instantánea los cuente. El número
del perfil es el total desde que arrancó el proceso, y la espera termina cuando los hilos de este ejemplo superan en tres cuartas partes a
`readers` el número anterior (150 con 200 lectores), lo que supera los dos umbrales: threads_min (100) y GOMAXPROCS por threads_factor (10). Los
lectores se liberan después de la sesión.

La corrección es la diferencia entre `syscall.Read(fd, ...)` sobre un descriptor crudo y `f.Read(...)` sobre un `os.File` creado con `os.Pipe`:
el archivo no bloquea, el poller de red aparca la goroutine, y ningún hilo espera en el kernel.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-conc-thread-creation
```
