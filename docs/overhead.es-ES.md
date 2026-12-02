# Costo de recolección y de análisis medido

[English](overhead.md) · [Português (Brasil)](overhead.pt-BR.md) · [Español](overhead.es-ES.md)

Este documento presenta el método y los números que PRJ-09 §2 y §5 citan (BE-F4-005). Los números provienen de una máquina de desarrollo, una VM Linux sobre WSL2. Sirven para comparar perfiles y recetas entre sí y para indicar el orden de magnitud. No son una garantía de producción: la carga de producción, el hardware y la concurrencia del proceso cambian el costo. Cada número de abajo proviene de `make bench` o de `tools/overhead`, con el comando y la máquina descritos en las secciones siguientes.

Fecha de las mediciones: 2026-11-29.

## 1. Máquina y versión

| Elemento | Valor |
|---|---|
| CPU | Intel(R) Core(TM) i7-10750H CPU @ 2.60GHz |
| Núcleos | 8 vCPU visibles para la VM (no son núcleos físicos); `GOMAXPROCS` = 8 |
| Memoria | 15,5 GiB |
| Sistema | linux/amd64, Linux sobre WSL2 (kernel 6.18), VM compartida con el host |
| Go | go1.27.4 (`.tool-versions`); `go.mod` declara `go 1.26.0` |
| benchstat | `golang.org/x/perf/cmd/benchstat@v0.0.0-20260929162123-406019bb8b68`, fijado en el `Makefile` |

No hubo carga intencional más allá de la propia medición, pero la VM comparte el hardware con el host, y la diferencia entre el inicio y el fin de cada lote muestra el ruido (sección 5).

## 2. Cómo se mide

### 2.1 Benchmarks de análisis y de detección

`make bench` ejecuta cada paquete con `go test -run '^$' -bench . -benchmem -timeout 20m -count 10` y graba la salida en bruto; después ejecuta benchstat. El benchmark es la única excepción a `-race` (AGENTS.md §2): la instrumentación distorsiona el tiempo. `-race` sigue ejecutándose con `go test -race -timeout 30s -run '^$' -bench . -benchtime 1x ./...`, que comprueba que cada benchmark se ejecuta sin carrera.

Cada benchmark carga los datos antes del bucle, `for b.Loop()`, y el bucle mide solo la operación. Antes del bucle, cada benchmark de detector se ejecuta una vez e informa cuántos hallazgos da el programa de prueba (`findings`), para demostrar que la regla se dispara. Cuando el benchmark usa un perfil o un informe de fixture, el tamaño aparece en el propio código o en la sección 4.

Los números de abajo son la **mediana** de las 10 ejecuciones de cada benchmark, y el rango es el mínimo y el máximo de las 10 (calculados sobre `docs/overhead/bench.txt`). benchstat muestra la media y el intervalo de confianza; `make bench` lo imprime al final, y la salida no se graba en el archivo `bench.txt`.

### 2.2 Costo de recolección por perfil y por receta: `tools/overhead`

`go run ./tools/overhead` levanta un servicio de referencia en el propio proceso (`net/http`, loopback) y envía carga a tasa fija, 300 solicitudes por segundo con 16 goroutines. El servicio decodifica JSON, asigna un mapa y una lista, y toma el mismo `sync.Mutex` tres veces por solicitud, así que hay serialización, asignación y contención de lock. La latencia de cada solicitud se cuenta desde el instante programado, y no desde el envío, para que una solicitud lenta no reduzca la tasa (sin omisión coordinada).

La medición tiene estas fases:

- **Calentamiento:** 5 s de carga, sin medir, para abrir las conexiones y llenar las cachés.
- **Línea base:** la misma carga sin sesión, de 60 s de duración, medida una vez por lote, antes de la primera fase. Un segundo bloque de 60 s al final del lote mide la desviación (`baseline_end`).
- **Con sesión, por receta:** cada una de las siete recetas de PRJ-04 §4, en sesiones seguidas durante 60 s.
- **Con sesión, por perfil:** cada uno de los nueve perfiles aislado (`cpu`, `heap`, `allocs`, `block`, `mutex`, `goroutine`, `goroutineleak`, `threadcreate`, `trace`), en sesiones seguidas durante 60 s.

Tres puntos de método valen para todas las filas:

1. **Una sesión activa todo el tiempo es el peor caso.** Cada fase ejecuta sesiones una tras otra hasta el fin de la ventana. Eso da una ocupación de casi 100% y no el costo de una sesión aislada. Para los perfiles instantáneos (`heap`, `allocs`, `goroutine`, `goroutineleak`, `threadcreate` y las recetas `stuck`), una sesión dura milisegundos, así que la fase ejecuta miles de sesiones. El costo por sesión, en la columna "CPU por sesión", es la cuenta sobre esas sesiones, y es la magnitud que sirve para estimar el uso real.
2. **Ventana de sesión de 5 s.** Cada sesión usa una ventana de 5 s (o la duración de la fase, si es menor). Esto difiere del predeterminado de las recetas (30 s, con un intervalo de 60 s en el emparejamiento de `memory-growth`, `goroutine-growth` y `full`). El cambio mantiene la fase dentro de 60 s, y el intervalo de emparejamiento queda en la mitad de la ventana.
3. **Límites de PRJ-09 §3 elevados hasta la duración de la fase.** `Scope.Run` directo no sufre el `MinInterval` (la sesión no está limitada, RFC-0012 §5 R2). Las ventanas máximas de CPU y de trace se elevan a `max(predeterminado, duración)`, porque una fase de 60 s no cabría en el predeterminado de 30 s del trace.

Las columnas, medidas en el proceso completo (carga y servicio juntos):

- **CPU (%)**: tiempo de CPU del proceso (usuario y sistema, todos los hilos, `syscall.Getrusage`) sobre el tiempo de pared, en porcentaje de un núcleo.
- **Δ CPU (puntos)**: CPU con sesión menos CPU sin sesión, en puntos porcentuales de un núcleo.
- **p99 y Δ p99 (%)**: latencia de cola de la carga, con y sin sesión.
- **CPU por sesión (ms)**: (CPU con sesión − CPU sin sesión × tiempo de pared con sesión / tiempo de pared sin sesión) ÷ número de sesiones.
- **Heap pico (MB)**: `HeapInuse` del proceso, con la muestra mayor cada 1 s.
- **Sesiones**: sesiones completas durante la fase.

### 2.3 Repeticiones

`tools/overhead` ejecuta un lote a la vez, porque cada lote dura más que el límite de 600 s de una llamada de terminal. Cada ronda completa tiene 4 lotes: `r1-A` a `r1-D`, `r2-A` a `r2-D` y `r3-A` a `r3-D`, con 3 a 5 fases cada uno. La ronda entera dura unos 20 min. Hechas las 3 rondas, `go run ./tools/overhead -merge <lotes> -out overhead.json` calcula la mediana de cada fase entre las rondas y el rango (mínimo y máximo) de la CPU y del p99.

Comandos de las 3 rondas, cada uno con `-duration 60s` (ejemplo de `r1`):

```bash
go run ./tools/overhead -duration 60s -run r1 -phases cpu-high,memory-growth,latency-low-cpu,gc-latency -out r1-A.json
go run ./tools/overhead -duration 60s -run r1 -phases goroutine-growth,stuck,full -out r1-B.json
go run ./tools/overhead -duration 60s -run r1 -phases cpu,heap,allocs,block,mutex -out r1-C.json
go run ./tools/overhead -duration 60s -run r1 -phases goroutine,goroutineleak,threadcreate,trace -out r1-D.json
```

El primer lote de la ronda (`r1-A`) se rehizo: la medición original no tenía calentamiento, y la línea base, tomada al principio, salió más alta que las fases que vinieron después. El archivo antiguo se descartó, y las tres rondas usan el mismo método.

## 3. Resultados de `tools/overhead`

> **Aviso: las filas con miles de sesiones no son costo de uso.** `heap`, `allocs`, `goroutine`, `goroutineleak`, `threadcreate` y `stuck` aparecen con +190 a +270 puntos de CPU porque la herramienta repite la sesión sin parar (de 1.185 a 29.196 sesiones en 60 s). Es un peor caso artificial. El costo de uso real es **CPU por sesión × sesiones reales**: con una sesión por minuto, `heap` cuesta 69 ms ÷ 60.000 ms ≈ 0,12 punto de un núcleo, `allocs` 0,16, `goroutine` 0,01 (calculado, no medido). El Δ p99 de estas filas también es del peor caso; el p99 del uso real no se midió.

Mediana de 3 rondas por fase, con el rango entre las rondas. Los números en bruto están en `docs/overhead/`: `overhead.json` (la mediana, con los rangos), los doce lotes `r1-A.json` a `r3-D.json` (cada uno con su línea base) y `bench.txt` (salida de `make bench`).

Línea base del lote: CPU 13,8% y p99 1,56 ms al inicio; CPU 14,6% y p99 1,59 ms al final.

| Fase | Tipo | CPU sin sesión (%) | CPU con sesión (%) | Δ CPU (puntos) | p99 sin (ms) | p99 con (ms) | Δ p99 (%) | CPU por sesión (ms) | Heap pico con sesión (MB) | Sesiones | Rango CPU con sesión (%) | Rango p99 con sesión (ms) |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| cpu-high | recipe | 13,8 | 14,3 | +0,5 | 1,56 | 1,56 | -0,2 | 23,19 | 8,3 | 12 | 13,9–14,9 | 1,55–1,65 |
| memory-growth | recipe | 13,8 | 18,0 | +4,2 | 1,56 | 1,69 | +8,3 | 105,72 | 9,1 | 24 | 18,0–19,8 | 1,67–2,07 |
| latency-low-cpu | recipe | 13,8 | 16,0 | +2,1 | 1,56 | 1,64 | +4,9 | 107,33 | 6,5 | 12 | 15,7–16,1 | 1,60–1,66 |
| gc-latency | recipe | 13,8 | 17,0 | +3,2 | 1,56 | 1,60 | +2,6 | 163,58 | 11,4 | 12 | 16,8–17,3 | 1,56–1,67 |
| goroutine-growth | recipe | 13,5 | 15,4 | +2,0 | 1,56 | 1,57 | +0,9 | 49,43 | 7,1 | 24 | 15,3–15,8 | 1,56–1,65 |
| stuck | recipe | 13,5 | 236,7 | +223,2 | 1,56 | 2,00 | +28,5 | 7,86 | 10,3 | 17.047 | 233,0–237,5 | 1,90–2,03 |
| full | recipe | 13,5 | 18,2 | +4,7 | 1,56 | 1,63 | +4,9 | 484,44 | 14,2 | 6 | 17,9–18,4 | 1,55–1,67 |
| cpu | profile | 13,7 | 14,1 | +0,4 | 1,56 | 1,57 | +0,4 | 20,81 | 8,4 | 12 | 14,1–14,4 | 1,53–1,66 |
| heap | profile | 13,7 | 209,3 | +195,6 | 1,56 | 2,65 | +69,4 | 69,16 | 14,3 | 1.697 | 202,5–210,8 | 1,80–2,80 |
| allocs | profile | 13,7 | 203,4 | +189,7 | 1,56 | 1,87 | +19,8 | 96,08 | 17,1 | 1.185 | 199,9–204,5 | 1,83–1,97 |
| block | profile | 13,7 | 15,1 | +1,4 | 1,56 | 1,58 | +1,0 | 69,71 | 6,4 | 12 | 15,1–15,4 | 1,55–1,67 |
| mutex | profile | 13,7 | 14,8 | +1,1 | 1,56 | 1,57 | +0,4 | 54,80 | 6,3 | 12 | 14,7–15,1 | 1,51–1,61 |
| goroutine | profile | 13,5 | 236,0 | +222,5 | 1,55 | 1,88 | +21,7 | 7,89 | 10,3 | 16.912 | 233,7–242,1 | 1,85–2,58 |
| goroutineleak | profile | 13,5 | 281,5 | +268,0 | 1,55 | 1,80 | +16,3 | 9,48 | 6,4 | 16.971 | 276,9–290,9 | 1,77–1,90 |
| threadcreate | profile | 13,5 | 282,0 | +268,6 | 1,55 | 2,10 | +35,6 | 5,52 | 9,6 | 29.196 | 278,4–289,4 | 1,88–2,89 |
| trace | profile | 13,5 | 16,8 | +3,3 | 1,55 | 1,70 | +9,7 | 166,61 | 11,6 | 12 | 16,5–23,4 | 1,55–2,56 |

## 4. Resultados de `make bench`

Mediana de 10 ejecuciones. Entre corchetes, mínimo y máximo de las 10.

| Benchmark | Paquete | Tiempo (ns/op) | Rendimiento | B/op | allocs/op | Hallazgos |
|---|---|---|---|---|---|---|
| `BenchmarkLoadCPU` | analysis | 85,1 µs [80,7–90,0] | 10,5 MB/s | 94,3 KiB | 571 | – |
| `BenchmarkLoadHeap` | analysis | 69,9 µs [67,2–77,0] | 17,9 MB/s | 77,4 KiB | 376 | – |
| `BenchmarkLoadGoroutine` | analysis | 118,0 µs [110,0–125,6] | 21,0 MB/s | 101,5 KiB | 553 | – |
| `BenchmarkAnalyzeFull` | raíz | 13,42 ms [12,5–14,6] | 1,74 MB/s | 6,57 MiB | 30.341 | – |
| `BenchmarkDetectCPU` | detector/cpu | 5,79 ms [5,52–6,29] | – | 1,00 MiB | 513 | 1 |
| `BenchmarkDetectMem` | detector/mem | 202 µs [194–220] | – | 136 KiB | 682 | 1 |
| `BenchmarkDetectConc` | detector/conc | 560 µs [549–596] | – | 141 KiB | 4.287 | 1 |
| `BenchmarkDetectIO/goroutine` | detector/ioint | 51,6 µs [49,1–57,0] | – | 82,2 KiB | 537 | 1 |
| `BenchmarkDetectIO/cpu` | detector/ioint | 23,4 µs [22,2–26,5] | – | 13,5 KiB | 96 | 1 |
| `BenchmarkDetectRT` | detector/rt | 5,69 µs [5,55–6,03] | – | 2,1 KiB | 21 | 1 |
| `BenchmarkRenderHTML/problemas=7` | render/html | 970 µs [941–1.047] | – | 285 KiB | 5.674 | – |
| `BenchmarkRenderHTML/problemas=500` | render/html | 43,5 ms [42,3–47,6] | – | 13,6 MiB | 278.176 | – |
| `BenchmarkExportCSV/problemas=7` | render/csv | 165 µs [158–168] | – | 78,6 KiB | 831 | – |
| `BenchmarkExportCSV/problemas=500` | render/csv | 10,7 ms [10,5–11,9] | – | 5,17 MiB | 59.097 | – |
| `BenchmarkExportDOCX/problemas=7` | render/docx | 641 µs [555–751] | – | 301 KiB | 1.624 | – |
| `BenchmarkExportDOCX/problemas=500` | render/docx | 22,4 ms [20,3–25,9] | – | 13,4 MiB | 99.455 | – |
| `BenchmarkSummarize` | tracex | 4,81 ms [4,51–5,03] | 14,2 MB/s | 1,35 MiB | 18.100 | – |
| `BenchmarkSpanPlain` | integrations/otel | 463 ns [456–472] | – | 528 B | 2 | – |
| `BenchmarkSpanLabeled` | integrations/otel | 15,7 µs [15,0–16,6] | – | 1.208 B | 14 | – |

"Hallazgos" es el conteo de hallazgos que da la regla en el programa de prueba; 1 en cada detector muestra que el benchmark ejercita la regla que se dispara, y no un camino vacío.

Notas:

- **Análisis por megabyte:** los perfiles de `testdata` tienen entre 0,9 KB y 12,7 KB (`cpu` 891 B, `heap` 1,25 KB, `goroutine` 2,5 KB, `gcpressure` 12,7 KB). Con perfiles de ese tamaño, el costo lo domina el costo fijo de cada carga, y una tasa por megabyte haría una cuenta de un número que no es lineal. La única fixture de tamaño razonable es `mutex-hot.trace` (68 KB), que da 14,2 MB/s en `Summarize`. Un número de análisis por megabyte para perfiles de 1 MB o más **no se midió** en esta tarea (sección 6).
- **Etiquetas de pprof de OTel (R8):** cada span raíz muestreado cuesta, en la cuenta del microbenchmark, unos 15,2 µs más que el span sin etiquetas (15,7 µs contra 0,46 µs), y 12 asignaciones y 680 B más. Por cálculo directo: 1.000 spans raíz muestreados por segundo cuestan unos 15 ms de CPU por segundo, o 1,5% de un núcleo. Esto vale para ese microbenchmark (span corto, sin exportador, sin procesador de span); un span real con atributos, exportación y contención cuesta más.
- **Informe:** renderizar 500 problemas en HTML lleva unas 45 veces el tiempo de 7 (43,5 ms contra 0,97 ms), y la exportación de DOCX con 500 problemas lleva 22 ms.

## 5. Ruido y límites del método

- **Ruido entre lotes.** La línea base del inicio y la del fin de un mismo lote difieren hasta en 1,7 puntos de CPU y 0,1 ms de p99 en las rondas normales. En `r3-D`, la línea base del fin salió en 23,8% de CPU contra 13,4% del inicio, y la fase `trace` de ese lote tiene un Δ p99 alto por eso. La mediana de tres rondas y el rango muestran la variación, y el rango de `trace` es el más ancho: 16,5% a 23,4% de CPU con sesión.
- **Señal baja en latencia.** El p99 de la línea base queda entre 1,5 y 1,7 ms. En las fases con sesión sube hasta 2,7 ms en la mediana y a 2,9 ms en el peor caso de una ronda. Una diferencia de hasta unos 10% en el p99 cabe en el ruido del método; por encima de eso, solo cuenta si el rango entre rondas no la cubre.
- **Carga y servicio en el mismo proceso.** La CPU medida incluye la carga y el servicio, no solo el costo de la sesión. El costo del servicio es el mismo con y sin sesión; la diferencia es lo que añade la sesión.
- **Cambio del cliente de solicitudes después de las mediciones.** Las tres rondas usaron `http.Client.Post` para la carga. Después, para cumplir la regla r6 de `archtest` (que prohíbe `http.Client` fuera de `cmd/gopherscope/pkg/httpclient`), la carga pasó a usar `http.Transport.RoundTrip` sobre el mismo transporte, con el mismo keep-alive. La diferencia es lo que añade `http.Client` (tiempo límite y redirección, que no ocurren en respuestas 200 a POST). Las rondas no se rehicieron con el código nuevo; una verificación de 6 s con el código nuevo dio 1.800 solicitudes y ningún error. Si el owner quiere el número exacto del código actual, la ronda entera necesita una nueva medición.
- **Solo Linux y macOS.** `syscall.Getrusage` no existe en Windows, así que `tools/overhead` no compila allí. La CI corre solo en `ubuntu-latest`.
- **Loopback.** La carga no pasa por la red, así que el costo de E/S real no aparece.
- **Fases instantáneas con sesión continua.** Véase la sección 2.2, punto 1. Las filas con miles de sesiones no son el costo de una sesión.
- **Sin meta de costo en el acervo.** PRJ-09 no fija límite. El 2026-11-29 el owner decidió la lectura A (puntos de un núcleo) para el límite de 5%, y que el p99 de 10% no cumplido en el trace pasa a una tarea de la F5, antes de la v1. Las mediciones y el veredicto por fase están en la sección 7.1.

## 6. Pendientes para el owner y lagunas

- **Umbral de destaque.** La entrega pidió destacar las filas por encima de 5% de CPU o 10% de latencia en el p99. La palabra "CPU" tiene dos lecturas. **Decidido por el owner el 2026-11-29: lectura A.** La lectura relativa B no está decidida. **Lectura A, puntos de un núcleo** (el "%CPU" de `top`; `CPU con sesión` menos `CPU sin sesión`): no depende de la carga de referencia y se compara con el costo por sesión × frecuencia. **Lectura B, aumento relativo** (Δ ÷ CPU sin sesión): depende de la carga de referencia (la línea base de 13,5% es fruto de 300 req/s de este servicio), así que el mismo costo absoluto pasaría o no de 5% según la carga. Según la lectura A, decidida, aplicada al uso real estimado (costo por sesión × sesiones por minuto), y no sobre la sesión continua; con ese criterio ninguna fila pasa de 1 punto con una sesión por minuto, y `full` (484 ms) llega a 0,8 punto. Con la lectura B, `full` a una sesión por minuto sería 0,8 ÷ 13,5 ≈ 6%, por encima de 5%. Las listas de abajo son de la sesión continua (peor caso), no del uso real. En puntos de un núcleo, pasan de 5 puntos: `goroutine`, `goroutineleak`, `threadcreate`, `heap`, `allocs` y `stuck`, todos con sesión continua. En aumento relativo a la línea base, pasan de 5%: `full` (+35%), `memory-growth` (+30%), `trace` (+24%), `gc-latency` (+23%), `latency-low-cpu` (+15%), `goroutine-growth` (+15%), `block` (+10%) y `mutex` (+8%), además de las seis de sesión continua. Por debajo de 5%, solo `cpu-high` (+3,6%) y `cpu` (+2,9%). En p99, pasan de 10%: `heap` (+69%), `threadcreate` (+36%), `stuck` (+29%), `goroutine` (+22%), `allocs` (+20%) y `goroutineleak` (+16%). `trace` (+9,7%) queda en el límite, con un rango entre rondas de 0% a +67%.
- **Optimización.** Está fuera del alcance de esta tarea y se convierte en una tarea nueva si el owner decide que el costo es alto.
- **Análisis por megabyte de perfil grande.** Medido en la sección 7 (perfil pprof sintético de 1,28 MB y las dos trazas grabadas de 1,39 MB y 1,80 MB).
- **Conjunto de nueve perfiles de un solo programa de prueba.** `BenchmarkAnalyzeFull` usa solo el `cpu` y el `allocs` de `gcpressure`, el mayor conjunto grabado de un mismo programa de prueba en las fixtures. El conjunto completo de nueve perfiles solo existe en la recolección en vivo de `tools/overhead`, y no en los benchmarks.
- **Pausa del mundo de `goroutine`.** Medida en la sección 7.

- **Decisión del owner (2026-11-29): el límite de 5% de PRJ-09 §2 se lee en puntos de un núcleo, sobre el uso real.** El candidato de 10% de p99 sigue relativo y no lo cumple el trace en la ronda r3 (sección 7.1); ese punto pasa a una tarea de la F5, antes de la v1. El veredicto por fase y por ronda, con la deriva de cada una, está en la sección 7.1; la lectura relativa (B) aparece allí solo como referencia y no está decidida.

## 7. Mediciones cerradas en BE-F4-008 (puerta de la v1.0.0)

Son los tres puntos que estaban abiertos en la sección 6. La tarea BE-F4-008 los midió ([Arch/Plano/Backend/Tarefas/F4/BE-F4-008.md](../Arch/Plano/Backend/Tarefas/F4/BE-F4-008.md)). Datos brutos: `docs/overhead/uso-r1.json`, `docs/overhead/stw-goroutine.txt`, `docs/overhead/large-analysis.txt`, `docs/overhead/large-trace.txt`. Misma máquina de la sección 1; el proceso corrió solo, sin otra suite.

### 7.1 Costo de uso real (fases `uso-cpu` y `uso-trace` de `tools/overhead`)

Las fases usan la ventana por defecto de cada perfil e inician una sesión cada `DefaultLimits().MinInterval` (60 s, PRJ-09 §3), no en secuencia. Cada fase dura 120 s, con 2 sesiones. Se midieron tres rondas, una tras otra, en máquina ociosa (`uso-r1`, `uso-r2`, `uso-r3`, 2026-11-29). Cada ronda es un lote: baseline, las dos fases y el baseline final. La **deriva** de una ronda es el baseline final menos el inicial, en puntos de CPU y en p99.

| Ronda | Fase | CPU sin sesión (%) | CPU con sesión (%) | Δ CPU (puntos) | p99 sin (ms) | p99 con (ms) | Δ p99 | Deriva de la ronda (puntos de CPU / p99) |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| r1 | `uso-cpu` (ventana 30 s) | 15,99 | 16,47 | +0,47 | 1,603 | 1,666 | +3,9% | +4,7 / +43% |
| r1 | `uso-trace` (ventana 5 s) | 15,99 | 20,52 | +4,53 | 1,603 | 1,760 | +9,7% | +4,7 / +43% |
| r2 | `uso-cpu` | 19,02 | 21,67 | +2,65 | 1,636 | 2,580 | +57,7% | +6,0 / +67% |
| r2 | `uso-trace` | 19,02 | 19,45 | +0,44 | 1,636 | 1,978 | +20,9% | +6,0 / +67% |
| r3 | `uso-cpu` | 18,11 | 18,22 | +0,11 | 1,688 | 1,626 | −3,7% | +1,0 / −5% |
| r3 | `uso-trace` | 18,11 | 18,56 | +0,45 | 1,688 | 2,233 | +32,3% | +1,0 / −5% |

Rango en las tres rondas: Δ de CPU de `uso-cpu` de +0,11 a +2,65 (mediana +0,47); de `uso-trace` de +0,44 a +4,53 (mediana +0,45). Δ de p99 de `uso-cpu` de −3,7% a +57,7%; de `uso-trace` de +9,7% a +32,3%. Brutos por ronda: `docs/overhead/uso-r1.json`, `uso-r2.json`, `uso-r3.json`.

**Valor atípico de CPU por sesión.** El +4,53 del `uso-trace` de la r1 viene con CPU por sesión de 2.719 ms (calculada como en la sección 2.2: (CPU con − CPU sin × wall con ÷ wall sin) ÷ sesiones). La misma fase tiene 262 ms en r2 y 269 ms en r3, unas diez veces menos. No encontré la causa en los datos. El `uso-cpu` también varía mucho entre rondas (284, 1.593 y 64 ms por sesión). El costo por sesión, por tanto, no es estable entre rondas, y la mediana (+0,45 punto para el `uso-trace`) es la lectura representativa, no el máximo.

**Veredicto por fase, según la lectura decidida por el owner (2026-11-29): el límite de 5% se lee en puntos de un núcleo, sobre el uso real (sección 6).**

- **CPU, 5 puntos: cumplido en las tres rondas, en las dos fases.** El mayor Δ es +4,53 (`uso-trace`, r1). Cada Δ está dentro de la deriva de su propia ronda, así que el resultado es "bajo 5 puntos" y no se separa del ruido de este método.
- **p99, límite candidato de 10% (sección 6): no cumplido por `uso-trace` en r3** (+32,3%) y superado por él en r2 (+20,9%) y por `uso-cpu` en r2 (+57,7%). Los casos de r2 están dentro de la deriva de esa ronda (+67%). El caso de r3 **no** lo explica la deriva (−5%). El límite de p99 es relativo, porque p99 no tiene puntos de un núcleo; el owner decidió que se investigue en una tarea de la F5, antes de la v1.

Solo como referencia, el aumento relativo de CPU (lectura B, no decidida) es +28% (`uso-trace` r1), +2,3% (`uso-trace` r2), +2,5% (`uso-trace` r3), +2,9% (`uso-cpu` r1), +13,9% (`uso-cpu` r2) y +0,6% (`uso-cpu` r3).

### 7.2 Pausa del mundo de una sesión de `goroutine`

`BenchmarkGoroutineSessionSTW` (`tools/overhead/stw_test.go`) corre una sesión del tipo `goroutine` por la API pública `Scope.Run`, con 1 mil, 10 mil y 100 mil goroutines vivas, leyendo `/sched/pauses/total/other:seconds` antes y después de 20 operaciones. El histograma solo da buckets: cada fila muestra el límite inferior y el superior del tiempo total de pausa por operación. Comando: `go test -run '^$' -bench 'GoroutineSessionSTW|GoroutineControlSTW' -benchtime 20x -count 3 ./tools/overhead`. Tres rondas; los rangos son el mínimo y el máximo de las tres.

| Goroutines vivas | Tiempo por sesión (ms) | Pausas por sesión | Total de pausa, límite inferior (ms) | Total de pausa, límite superior (ms) |
|---:|---:|---:|---:|---:|
| 1 000 | 10,9 a 11,6 | 3,1 | 2,23 a 2,39 | 2,66 a 2,89 |
| 10 000 | 130 a 135 | 5,1 | 67,1 a 72,1 | 80,5 a 86,0 |
| 100 000 | 1 584 a 1 839 | 9,1 | 1 075 a 1 271 | 1 310 a 1 524 |

El control sin sesión (`BenchmarkGoroutineControlSTW`) da 0,1 pausa por operación, es decir, 2 pausas por ronda de 20 operaciones, y menos de 0,04 ms por operación: el harness aporta casi nada. **Con 100 mil goroutines, una sesión detiene el mundo entre 1,1 y 1,5 s, la mayor parte de sus 1,6 a 1,8 s de duración.** Eso supera el umbral del aviso de la página (PRJ-09 §2). El número de pausas por sesión (3, 5, 9) se observó, no se desglosó por parada; el perfil sigue la ruta concurrente y el volcado `debug=2`, que detienen el mundo (`runtime/mprof.go`).

- **Pausa del perfil `goroutine` con 100 mil goroutines (aviso, registrado el 2026-11-29).** Una sesión de goroutine detiene el mundo unos 1,1 a 1,5 s, la mayor parte de sus 1,6 a 1,8 s (sección 7.2). Recolectar `goroutine` con ese número de goroutines vivas es costoso para el servicio; la página ya avisa por encima de 100 mil (PRJ-09 §2).

### 7.3 Análisis de perfiles de 1 MB o más

Ninguna fixture `.pprof` grabada llega a 1 MB. Se midieron dos entradas, que no son lo mismo:

- **`analysis.Load` sobre un perfil cpu sintético de 1.278.476 bytes** (`analysis/analysis_large_benchmark_test.go`, armado en memoria con `github.com/google/pprof/profile`; 60 mil muestras, 12 marcos cada una, 2 mil funciones). Cinco rondas de cinco operaciones: 361 a 380 ms por operación (mediana 370 ms), 3,4 a 3,5 MB/s, 281 MB y 2,71 M asignaciones por operación. Es sintético: mide el parser a esa escala, no la forma de un programa real.
- **`tracex.Summarize` sobre los dos trazas grabadas de 1 MB o más** de `detector/rt` (`tracex/tracex_benchmark_test.go`, `BenchmarkSummarizeMegabyte`). Cinco rondas de diez operaciones:

| Traza | Tamaño | Tiempo por operación (ms) | Rendimiento (MB/s) |
|---|---:|---:|---:|
| `serial.trace` (go1.27) | 1,39 MB | 119,8 a 131,4 (mediana 125) | 10,6 a 11,6 |
| `gcheavy.trace` (go1.27) | 1,80 MB | 72,7 a 79,7 (mediana 76) | 22,6 a 24,8 |

`analysis.Load` no parsea trazas: guarda los bytes para `tracex` (`analysis/bundle.go`), así que el costo de la traza es el de `tracex` arriba. Un `.pprof` grabado de 1 MB o más sigue faltando en las fixtures; el perfil sintético cubre el parser, no una grabación real.

### 7.4 p99 de `uso-trace` medido de nuevo con control de deriva (BE-F5-010, 2026-12-01)

La tarea BE-F5-010 midió de nuevo el p99 de `uso-trace`, bajo la decisión del owner del 2026-11-29 (sección 7.1). Método: cada segmento dura 90 s, no 120 s, para que cinco rondas de dos fases quepan en el límite de 600 s de un comando del shell. Una ronda ejecuta `-interleave -phases uso-cpu,uso-trace -duration 90s`: base, `uso-cpu`, base, `uso-trace`, base, a 300 solicitudes por segundo y 16 trabajadores (sección 2.2). Cada fase se lee contra la línea base justo antes de ella. La deriva de la ronda es la variación del p99 de la línea base desde el inicio hasta el final de la ronda (`drift_p99_pct`); por encima de 5% la ronda se descarta y se repite (`discarded`). Cada segmento tiene unas 27 000 solicitudes, que es la muestra de su p99 (`requests` en el JSON). Nada más se ejecutó durante la medición. Las rondas son `docs/overhead/uso-trace-r1.json` a `uso-trace-r5.json` (cada una con su `.md`); el log de cada ronda, con las sesiones, es `docs/overhead/diag/sessoes-r1.log` a `sessoes-r5.log`.

Intentos: cinco, y las cinco fueron aceptadas; ninguna se descartó.

| Ronda | Deriva del p99 (%) | Δ p99 `uso-trace` (%) | Δ p99 `uso-cpu` (%) | CPU por sesión `uso-trace` (ms) | CPU por sesión `uso-cpu` (ms) |
|---|---:|---:|---:|---:|---:|
| r1 | 0,69 | −0,1 | −1,3 | −354 | 187 |
| r2 | 3,94 | −0,0 | −3,3 | −43 | 23 |
| r3 | 0,68 | +2,2 | −1,6 | 55 | 648 |
| r4 | 3,22 | −1,1 | +0,1 | 224 | 671 |
| r5 | 1,85 | +3,0 | +0,0 | 136 | −16 |

- **p99 de `uso-trace`:** Δ por ronda de −1,1% a +3,0%, mediana −0,0%. La mediana de las rondas, por `-merge` (mediana del p99 sin y con sesión), es 1,63 ms sin y 1,66 ms con: **+1,9%**, por debajo del límite candidato de 10%. Las dos lecturas difieren porque una toma la mediana del Δ de cada ronda y la otra la mediana de cada columna; las dos están en los JSON.
- **CPU por sesión de `uso-trace`:** mínimo −354 ms (r1), máximo +224 ms (r4), mediana +55 ms. **`uso-cpu`:** mínimo −16 ms (r5), máximo +671 ms (r4), mediana +187 ms. Δ de CPU de `uso-trace` por ronda de −0,8 a +0,5 puntos, mediana +0,0 puntos.
- **Por qué la CPU por sesión es ruidosa:** resta de la CPU de una fase la CPU de su línea base vecina. El ruido de esa diferencia es de cerca de un punto de un núcleo, y el costo de una sesión es de 0,1 a 0,3 puntos, así que la estimación puede salir negativa. Este método no resuelve la CPU por sesión; el perfil de abajo da el costo.
- **Sesiones:** los logs de sesión dan 5 067,9 a 5 089,2 ms de duración para `uso-trace` (10 sesiones) y 30 014,0 a 30 031,7 ms para `uso-cpu` (10 sesiones), sin atípicos. Comando: `grep "sessão uso-trace" docs/overhead/diag/sessoes-r*.log`.

**Perfiles (ejecución de diagnóstico, fuera de las cinco rondas).** Comando: `overhead -duration 90s -phases uso-trace -profile <prefijo> -run diag-d1 -out diag.json`, con el binario de `go build ./tools/overhead`, solo en la máquina. Cada segmento tiene perfil de CPU y de bloqueo: `docs/overhead/diag/cpu-00-base.pprof`, `cpu-01-uso-trace.pprof`, `cpu-02-base.pprof` y `block-00-base.pprof`, `block-01-uso-trace.pprof`, `block-02-base.pprof` (2 a 44 KB cada uno), con el texto de cada uno en `*.top.txt`. El registro de la ronda es `diag.json` y `diag.md`; el log de sesiones es `sessoes-diag.log`.

- **Muestras en los 90 s:** 13,10 s en la primera línea base (`go tool pprof -top -unit=ms docs/overhead/diag/cpu-00-base.pprof`, línea "Total samples"), 12,77 s en el segmento con sesión (`cpu-01-uso-trace.pprof`) y 14,11 s en la segunda línea base (`cpu-02-base.pprof`). Las dos líneas base difieren entre sí en 1,0 s, así que la diferencia de 0,33 s del segmento con sesión está dentro de la variación de este método.
- **CPU de la sesión:** 190 ms de CPU bajo `main.pacedLoop`, unos 95 ms por sesión (2 sesiones). Comando: `go tool pprof -top -cum -focus=pacedLoop -unit=ms docs/overhead/diag/cpu-01-uso-trace.pprof`, guardado en `cpu-01-session-focus.txt`. Toda está en `Scope.Run`, `analysis.Bundle.readTrace`, `tracex.Summarize` y `detector.Run`. El control, el mismo foco en la primera línea base, no tiene muestras (`cpu-00-focus-check.txt`). Ningún marco de `collector.collectTrace` ni de `runtime/trace` aparece por encima del umbral del perfil.
- **Diferencia con y sin sesión:** `go tool pprof -top -unit=ms -diff_base docs/overhead/diag/cpu-00-base.pprof docs/overhead/diag/cpu-01-uso-trace.pprof`, guardado en `cpu-diff-01-vs-00.txt`. Las mayores variaciones están en la espera ociosa de los hilos: `syscall/linux.Syscall6` −3,7% y `runtime.futex` +2,9% de los 13,10 s de la base. En la decodificación del JSON de la carga (`consumeValue`) la diferencia es de 1,6% acumulado. Corrección de un borrador anterior: esta sección decía que la diferencia era menor que 0,5% del total; la salida muestra hasta 3,7%, y la resolución se declara aquí tal como es.
- **Resolución:** diferencias de 1,6% a 3,7% de las muestras, entre dos ejecuciones, son el piso de ruido de este perfil. Un costo del trace del runtime por debajo de cerca de 2% a 4% de la CPU no aparecería aquí.
- **Perfil de bloqueo:** `runtime.chanrecv2`, los trabajadores de carga esperando sus ticks, es 85,13%, 84,36% y 84,15% del tiempo bloqueado en los tres segmentos. Comando: `go tool pprof -top -unit=ms docs/overhead/diag/block-01-uso-trace.pprof` (y los otros dos). Ningún evento de la sesión se destaca.

**Hipótesis, con el perfil:**

- **H1, costo del runtime con el trace activado:** no confirmada en la resolución de este perfil (arriba). Ningún marco del trace del runtime aparece por encima del umbral, y la CPU de las goroutines de solicitud varía menos que el piso de ruido.
- **H2, costo de la biblioteca (buffer, copia, análisis):** la CPU de la sesión está en el análisis (`tracex` y detectores), unos 95 ms por sesión, y no en la copia del buffer. No aparece como cambio de p99 más allá del ruido (mediana +1,9%). No se modificó: el costo es pequeño, no hay ganancia de p99 que medir, y `collector/` y `tracex/` no se tocaron. Si el owner quiere menos CPU por sesión, el análisis de `tracex` es el lugar a mirar.

**Valor atípico de BE-F4-008 (2 719 ms por sesión en `uso-trace` r1).** No reproducido: en diez sesiones de `uso-trace` en estas rondas, la CPU por sesión queda dentro del ruido del método, y la duración de cada sesión es de 5,07 a 5,09 s. **Causa desconocida**; se declara aquí sin causa, como permite el criterio.

**Tampoco reproducido:** el +32,3% de `uso-trace` en r3 de la sección 7.1. En cinco rondas con control de deriva, el mayor Δ de p99 de una ronda es +3,0%. Las rondas no se midieron con el método antiguo, así que esta sección no separa el método del estado de la máquina.

**Veredicto:** la mediana del Δ p99 de `uso-trace` es +1,9%, dentro del límite candidato de 10%, con deriva controlada (5 rondas, 0 descartadas; la mayor deriva aceptada es 3,94%). La causa de la variación del p99 no se encontró más allá del ruido; el costo de CPU por sesión es el análisis de trace de la biblioteca (unos 95 ms por sesión), y el runtime no se confirmó como causa en la resolución de este perfil.

### 7.5 Costo del análisis del trace: `tracex.Summarize` (BE-F5-015, 2026-12-02)

La tarea BE-F5-015 redujo la CPU de `tracex.Summarize` sin cambiar el resultado. Antes, las tablas de espera armaban la clave con `fmt` en una cadena nueva en cada bloqueo y en cada despertar, y copiaban la pila en cada bloqueo aunque la espera ya estuviera en la tabla. Ahora la clave se escribe con `strconv.AppendInt` en un búfer que el acumulador reutiliza; la cadena solo se crea para una entrada nueva; el despertar de una goroutine bloqueada encuentra su entrada por la clave guardada en el bloqueo; y la pila solo se copia en la entrada nueva. La clave tiene los mismos bytes que antes, así que el orden de `TopWaits` y de `TopRunnable` no cambia. `Summarize` devuelve el mismo `Summary` en los 16 traces grabados de Go 1.26 y 1.27 (prueba de golden `TestSummaryGolden`, archivos en `tracex/testdata/golden/`). Ningún identificador exportado cambió.

**Método, corregido el 2026-12-02 por decisión del owner.** La parte P de las claves de espera en la CPU es (`tracex.tableWait` acumulado + `tracex.copyFrames` acumulado) dividido por `tracex.summarize` acumulado, a partir de un perfil de CPU de la línea base `2e2b2af`, ejecutado sin `-test.memprofilerate`: tres ejecuciones de 20 s por benchmark, unas 2 400 a 3 000 muestras por ejecución a 100 Hz. La parte A de las asignaciones es la misma razón en `alloc_objects`, a partir de un perfil de memoria con `-test.memprofilerate=1`, cuyo recuento es exacto. La primera medición puso el perfilador de memoria en la misma ejecución que el perfil de CPU; su costo caía en `mallocgc` bajo `waitKey` y `tableWait`, lo que infló P a 93,5% (Summarize), 97,1% (serial) y 85,4% (gcheavy). Esa medición no entra en las metas. Benchmarks: `go test -run '^$' -bench -benchmem -count=10 -timeout 20m ./tracex`, comparados con el `benchstat` fijado, en la misma máquina (Intel i7-10750H, 8 hilos), sin otra carga.

| Benchmark | P, tres ejecuciones (%) | Mediana de P (%) | A (%) |
|---|---|---:|---:|
| `BenchmarkSummarize` | 51,2; 50,7; 49,9 | 50,7 | 96,9 |
| `BenchmarkSummarizeMegabyte/serial.trace` | 58,8; 60,3; 60,5 | 60,3 | 99,9 |
| `BenchmarkSummarizeMegabyte/gcheavy.trace` | 21,0; 19,8; 19,9 | 19,9 | 95,4 |

**Metas, fijadas en las medianas:** con P de 20% o más, sec/op cae al menos P/2 (Summarize: al menos 25,4%; serial: al menos 30,2%); con P por debajo de 20% (gcheavy), basta una caída con p < 0,05. allocs/op cae al menos A/2 (Summarize al menos 48,5%; serial al menos 49,9%; gcheavy al menos 47,7%).

**Resultado (benchstat, `-count=10`, base `2e2b2af` contra el cambio; p = 0,000 en todas las comparaciones):**

| Benchmark | sec/op antes | sec/op después | Δ sec/op | allocs/op antes | allocs/op después | Δ allocs/op | Δ B/op |
|---|---:|---:|---:|---:|---:|---:|---:|
| `Summarize` | 9,307 ms | 6,549 ms | −29,6% | 44 613 | 5 298 | −88,1% | −77,5% |
| `serial.trace` | 328,0 ms | 149,3 ms | −54,5% | 1 348 700 | 103 400 | −92,3% | −89,9% |
| `gcheavy.trace` | 98,76 ms | 73,69 ms | −25,4% | 177 484 | 9 874 | −94,4% | −69,3% |

Se cumplen todas las metas: sec/op de Summarize (−29,6%, frente a al menos −25,4%), de serial (−54,5%, frente a al menos −30,2%) y de gcheavy (−25,4%, con p = 0,000); allocs/op de los tres benchmarks. El archivo del benchstat es `docs/overhead/summarize-benchstat.txt`; las ejecuciones brutas son `summarize-base.txt` y `summarize-novo.txt`. El benchstat se leyó antes de calcular las medianas de P; el veredicto vale en los dos órdenes, porque el resultado de gcheavy (−25,4%) pasa en las dos ramas de la regla (P/2 queda cerca de 10%) y el margen de Summarize es de unos 4 puntos.

**Límite:** la mayor parte de la CPU que queda es la decodificación de `golang.org/x/exp/trace` (`ReadEvent`, unos 40% del perfil nuevo, ADR-0007). No cambia aquí.

**Frontera y conferencia independiente (revisión del PR #109, 2026-12-02).** (i) El P de gcheavy (19,9% arriba) queda en la frontera de 20%: el revisor midió 20,0% en el mismo commit de línea base, en una ejecución de 20 s. La meta se cumple en los dos regímenes (P/2 es unos 10%, y se exige una caída con p < 0,05), así que el veredicto no depende de en qué lado de 20% caiga el valor. (ii) Benchstat independiente del revisor (`-count=10`, ejecuciones intercaladas, máquina libre): sec/op de Summarize de 7,840 ms a 4,931 ms (−37,1%), de serial de 256,1 ms a 123,5 ms (−51,8%), de gcheavy de 85,96 ms a 71,61 ms (−16,7%), p = 0,000; allocs/op y B/op idénticos a los de la tabla de arriba. El sec/op varía entre rondas (base ±12 a 18%), así que las dos mediciones dan el rango: Summarize −29,6% a −37,1%, serial −51,8% a −54,5%, gcheavy −16,7% a −25,4%. Las cifras de asignaciones son las mismas en ambas. Fuente: `docs/pr-review/gopherscope/109/2026-12-02_13-51-28/report.md`.
