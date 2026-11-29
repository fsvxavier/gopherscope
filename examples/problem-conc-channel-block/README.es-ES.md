# problem-conc-channel-block

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Cuatro productores envían por un canal sin búfer a un consumidor lento, así que cada envío espera al consumidor durante la mayor parte de la ventana.

## Qué muestra

El síntoma es latencia en un traspaso entre dos etapas: los productores están ociosos en un envío, y el consumidor es el lento. El código
plantado es `produce` en [main.go](main.go): un envío en un canal sin búfer, cuya línea el informe señala, mientras `consume` tarda 5 ms por
elemento. La biblioteca lee el delta del perfil de bloqueo a lo largo de la ventana e informa `conc.channel_block` en cada punto donde la espera
acumulada por segundo de ventana supera `chan_wait_ratio` (RFC-0006 §5 R5, ADR-0013). El envío es el subtipo "consumidor lento o canal sin
búfer".

## Leer el informe

El defecto de este ejemplo está plantado en `main.produce`. El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los
comandos siguientes leen solo el array `findings`.

<!-- verify expect="conc\.channel_block" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título nombra la espera: los envíos por el canal suman 7,9 s en la ventana de 2 s.

<!-- verify expect="Channel send waits [0-9.]+ s in total" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.produce`, el archivo `main.go` y la línea 35, que es la línea que envía un valor por el canal sin
ningún `select` sobre un contexto:

<!-- verify expect="main\.produce" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="ch <- i" -->
```sh
sed -n '35p' main.go
```

**Evidencia.** `wait_ratio` vale 3,96 frente al umbral de 1, y `delay` es el tiempo total que esperaron los envíos. Los números son medidos; la
página solo los redondea.

<!-- verify expect="metric.{1,5}wait_ratio" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección envíe dentro de un `select` con `ctx.Done()`, dimensione el consumidor según el cuello de
botella real y acote la cola. `output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'conc.channel_block' || true
```

## Ejecutar

<!-- verify expect="conc\.channel_block main\.produce main\.go:[0-9]+" -->
```sh
./problem-conc-channel-block
```

<!-- verify expect="^$" reject="conc\.channel_block" -->
```sh
./problem-conc-channel-block -fixed
```

Con `-fixed` el comando no imprime nada: el canal admite 64 elementos, el consumidor toma uno cada 1 ms, y cada productor espera 10 ms entre
envíos, así que ningún envío espera mucho tiempo.

## Salida esperada

El defecto imprime un hallazgo: `conc.channel_block`, la función `main.produce` y la línea de su envío en `main.go`. El informe del defecto está
en [output/report.json](output/report.json), y la salida de los comandos está en [output/commands.txt](output/commands.txt).

La corrección es la diferencia entre `make(chan int)` con un envío sin pausa y `make(chan int, 64)` con una pausa de 10 ms tras cada envío, y un
consumidor que toma un elemento en 1 ms.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-conc-channel-block
```
