# problem-conc-mutex-contention

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Dieciséis workers toman un mutex, y quien lo tiene duerme antes de liberarlo, así que los demás hacen cola detrás de él durante la mayor parte de la ventana.

## Qué muestra

El síntoma es una latencia que crece con el número de solicitudes en vuelo, mientras la CPU se mantiene baja: las goroutines esperan por el lock,
no por el trabajo. El código plantado es `critical` en [main.go](main.go): duerme 2 ms mientras retiene el mutex, y su `Unlock` es la línea que
el informe señala. La biblioteca toma el delta del perfil de mutex a lo largo de la ventana e informa `conc.mutex_contention` en cada punto donde
la espera acumulada por segundo de ventana supera `mutex_wait_ratio` (RFC-0006 §5 R4, ADR-0013). El texto del hallazgo dice que la línea es el
`Unlock`, y que la sección crítica termina ahí.

## Leer el informe

El defecto de este ejemplo está plantado en `main.critical`. El informe escrito por `-record` tiene su hallazgo en `output/report.json`; los
comandos siguientes leen solo el array `findings`.

<!-- verify expect="conc\.mutex_contention" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título indica el tiempo que las goroutines esperaron por el mutex en la ventana: hasta 30 s.

<!-- verify expect="Mutex waiting adds up to [0-9]+ s in the window" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.critical`, el archivo `main.go` y la línea 37, que es la línea que libera el mutex después de dormir
mientras lo retiene, así que los demás workers hacen cola detrás de él:

<!-- verify expect="main\.critical" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="mu\.Unlock\(\)" -->
```sh
sed -n '37p' main.go
```

**Evidencia.** `wait_ratio` vale 14,98 frente al umbral de 0,5, y `contentions` cuenta 929 veces en que una goroutine tuvo que esperar el lock.

<!-- verify expect="metric.{1,5}wait_ratio" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"metric"'
```

**Corrección.** El catálogo sugiere que la corrección acorte la sección crítica, reparta el lock por clave y use `sync/atomic` para contadores y
banderas. `output-fixed/report.json` no tiene hallazgo de este código:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c 'conc\.mutex_contention' || true
```

## Ejecutar

<!-- verify expect="conc\.mutex_contention main\.critical main\.go:[0-9]+" -->
```sh
./problem-conc-mutex-contention
```

<!-- verify expect="^$" reject="conc\.mutex_contention" -->
```sh
./problem-conc-mutex-contention -fixed
```

Con `-fixed` el comando no imprime nada: la espera queda fuera del lock, y el lock cubre solo la actualización, así que los workers rara vez
esperan por él.

## Salida esperada

El defecto imprime un hallazgo: `conc.mutex_contention`, la función `main.critical` y la línea de su `Unlock` en `main.go`. El informe del defecto
está en [output/report.json](output/report.json), y la salida de los comandos está en [output/commands.txt](output/commands.txt).

El ejemplo activa el perfil de mutex, en cada contención, antes de que empiecen los workers, y lo devuelve a 0 cuando termina el escenario. La
razón es un orden en la biblioteca. La ventana de un perfil de mutex activa la fracción al comenzar, cuando los workers ya compiten por el lock
(`collector/contention.go:84-90`, `110-113`), y una espera que ya estaba encolada antes de activar la fracción no se muestrea (RFC-0006 §10.1,
2026-11-27, BE-F1-018). Si la ventana registra alguna espera depende, entonces, del planificador; por eso el ejemplo fija la fracción por su cuenta.
La biblioteca conserva una fracción que la aplicación ha definido (ADR-0006 §3), así que la biblioteca en sí no cambia.

La corrección es la diferencia entre `mu.Lock(); time.Sleep(hold); mu.Unlock()` y `time.Sleep(hold); mu.Lock(); n.Add(1); mu.Unlock()`: la espera
queda fuera de la sección crítica, y la sección es solo la actualización.

El informe de la versión corregida está en [output-fixed/report.json](output-fixed/report.json).

## Regenerar

```sh
make examples-record EXAMPLE=problem-conc-mutex-contention
```
