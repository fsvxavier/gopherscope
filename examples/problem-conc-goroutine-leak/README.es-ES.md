# problem-conc-goroutine-leak

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Las goroutines se inician a un ritmo constante, y cada una queda bloqueada en un envío que nadie recibe, así que su número crece con la ventana.

## Qué muestra

El síntoma es un proceso cuyo número de goroutines no deja de subir mientras el servicio está activo. El código plantado es `send` en
[main.go](main.go): una goroutine envía por un canal sin búfer que ninguna goroutine recibe, iniciada cada 5 ms por `leak`. La biblioteca toma dos
instantáneas del perfil de goroutines con un segundo de separación e informa `conc.goroutine_leak` para el grupo de goroutines apiladas en la
misma línea, cuando el crecimiento entre ellas supera `leak_min_growth` y el número final supera `leak_min_count` (RFC-0006 §5 R2, ADR-0013). El
par de instantáneas es la única evidencia usada aquí: no se necesita el perfil de fugas del runtime.

## Leer el informe

El defecto de este ejemplo está plantado en `main.send`. El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los comandos
siguientes leen solo el array `findings`.

<!-- verify expect="conc\.goroutine_leak" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título cuenta las goroutines que se acumulan entre las dos instantáneas: 193 más.

<!-- verify expect="Goroutines pile up: [0-9]+ more between snapshots" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.send`, el archivo `main.go` y la línea 27, que es la línea que envía por un canal que nadie recibe,
así que la goroutine queda bloqueada después de que termina la ventana:

<!-- verify expect="main\.send" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="ch <- 1" -->
```sh
sed -n '27p' main.go
```

**Evidencia.** `growth` vale 193 goroutines entre las dos instantáneas, frente al umbral de 50. `goroutines_first` y `goroutines_second` muestran el
número en cada instantánea.

<!-- verify expect="metric.{1,5}growth" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección dé a cada goroutine una salida: un contexto cancelable en cada `select`, y un emisor que
cierre el canal. `output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'conc\.goroutine_leak' || true
```

## Ejecutar

<!-- verify expect="conc\.goroutine_leak main\.send main\.go:[0-9]+" -->
```sh
./problem-conc-goroutine-leak
```

<!-- verify expect="^$" reject="conc\.goroutine_leak" -->
```sh
./problem-conc-goroutine-leak -fixed
```

Con `-fixed` el comando no imprime nada: las goroutines salen antes de la segunda instantánea, así que no hay crecimiento que informar.

## Salida esperada

El defecto imprime un hallazgo: `conc.goroutine_leak`, la función `main.send` y la línea del envío en `main.go`. El informe del defecto está en
[output/report.json](output/report.json), y la salida de los comandos está en [output/commands.txt](output/commands.txt).

La corrección es la diferencia entre `make(chan int)` y `make(chan int, 1)`: el canal tiene espacio para el único valor, así que el envío se
completa y la goroutine termina antes del paso siguiente. Nada queda bloqueado, así que la segunda instantánea no crece. El búfer sirve aquí
porque hay un único envío y el valor no se necesita después. Con varios envíos, o con un receptor que puede haber desaparecido, un búfer solo
pospone el bloqueo: use un `select` con `ctx.Done()` en el envío, o garantice que exista un receptor.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

El ejemplo libera las goroutines del defecto después de la ventana, así que el test y el programa terminan con el número de goroutines con el que
empezaron.

## Regenerar

```sh
make examples-record EXAMPLE=problem-conc-goroutine-leak
```
