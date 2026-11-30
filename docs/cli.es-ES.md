# CLI `gopherscope`

[English](cli.md) · [Português (Brasil)](cli.pt-BR.md) · [Español](cli.es-ES.md)

La CLI analiza perfiles de pprof que ya fueron recolectados e imprime el mismo informe que devuelve la biblioteca (RFC-0013). El subcomando `collect` recolecta esos perfiles de un proceso en ejecución, por su `/debug/pprof`, y ya los analiza (sección `collect`). Para recolectar desde dentro del proceso, se usa la biblioteca (`gopherscope.Run`) o la página de un ejemplo, y el perfil se descarga por la ruta `profiles/{kind}` (véase [`integration.es-ES.md`](integration.es-ES.md)).

## Instalación

La CLI tiene su propio `go.mod` (`cmd/gopherscope/go.mod`), así que no sale del `go build ./...` de la raíz. En la raíz del repositorio:

```bash
make build                     # genera bin/gopherscope
bin/gopherscope version
```

Después de la etiqueta `cmd/gopherscope/v0.3.0` (todavía no creada), la instalación directa será:

```bash
go install github.com/fsvxavier/gopherscope/cmd/gopherscope@v0.3.0
```

## Subcomandos

| Subcomando | Función |
|---|---|
| `analyze` | analiza uno o más archivos de perfil e imprime el informe (formatos JSON, HTML, CSV, DOCX y PDF) |
| `collect` | recolecta los perfiles de una receta de un proceso en ejecución por `/debug/pprof` y los analiza |
| `version` | imprime la versión del binario |

## `analyze`

```
gopherscope analyze [opções] arquivo.pprof [arquivo.pprof ...]
```

Opciones (salida de `analyze -h`, sin cambios):

| Opción | Predeterminado | Qué hace |
|---|---|---|
| `-format` | `json` | formato del informe: `json`, `html`, `csv`, `docx` o `pdf` |
| `-out` | (vacío) | archivo de salida; sin él, `json` y `csv` van a la salida estándar y los demás a `gopherscope-report.<formato>` |
| `-lang` | `pt-BR` | idioma del texto: `pt-BR`, `en-US` o `es-ES` |
| `-fail-on` | (vacío) | sale con 3 cuando hay un problema en esta severidad o superior: `critical`, `high`, `medium`, `low` o `info` |
| `-thresholds` | (vacío) | archivo JSON con los umbrales por nombre, como `{"cpu.hot_flat_share": 0.4}` |
| `-user-pkg` | (vacío) | prefijo de import del código del usuario; puede repetirse. Sin él, la CLI intenta inferir el prefijo a partir de los perfiles |
| `-verbose` | `false` | lista cada paso y su duración en la salida de error |

Los nombres de las opciones siguen el `flag` de la biblioteca estándar: `-format` y `--format` son aceptados.

Sin `-user-pkg`, la CLI intenta inferir el prefijo y advierte en la salida de error cuando no puede; sin prefijo, la atribución usa el marco más cercano. Conviene pasar `-user-pkg` siempre que el código del servicio tenga un prefijo conocido.

## `collect`

```
gopherscope collect [opções] http://host:6060/debug/pprof
```

Recolecta los perfiles de la receta elegida del proceso y los analiza, con el mismo informe que `analyze`. La URL es la base de pprof del proceso, ya con el prefijo (la CLI no intenta adivinar la ruta por framework). El proceso debe exponer el `/debug/pprof` estándar: la biblioteca `gopherscope` no es necesaria en el destino.

Requisitos previos en el destino:

- el pprof del framework montado y accesible para la CLI (tabla más abajo);
- `block` y `mutex` solo tienen muestras si el destino activó las tasas (`runtime.SetBlockProfileRate` y `runtime.SetMutexProfileFraction`). La CLI no activa nada en el destino: si los perfiles llegan vacíos, el informe indica que el destino no los habilitó;
- `goroutineleak` puede no existir en el destino (404): la recolección continúa sin él, con una advertencia.

Rutas de pprof por framework (PRJ-06 §5):

| Framework | Paquete | Llamada |
|---|---|---|
| `net/http` | `net/http/pprof` | la importación anónima registra `/debug/pprof/` en el `DefaultServeMux` |
| chi | `chi/v5/middleware` | `r.Mount("/debug", middleware.Profiler())` |
| gin | `github.com/gin-contrib/pprof` v1.5.8 | `pprof.Register(r)` |
| echo v4 | `github.com/labstack/echo-contrib/pprof` v0.50.1 | `pprof.Register(e)` |
| echo v5 | `github.com/labstack/echo-contrib/v5/pprof` v5.0.1 | `pprof.Register(e)` |
| fiber v3 | `fiber/v3/middleware/pprof` | `app.Use(pprof.New())` |
| fiber v2 | `fiber/v2/middleware/pprof` | `app.Use(pprof.New())` |
| fasthttp | `fasthttp/pprofhandler` | `pprofhandler.PprofHandler` |

Opciones:

| Opción | Predeterminado | Qué hace |
|---|---|---|
| `-recipe` | `full` | receta de PRJ-04 §4: `cpu-high`, `memory-growth`, `latency-low-cpu`, `gc-latency`, `goroutine-growth`, `stuck` o `full` |
| `-window` | (de la receta) | ventana de CPU, `block`, `mutex` y `trace`, en segundos enteros de 1 s en adelante; la de la receta es 30 s, y 5 s para el trace |
| `-header` | (vacío) | encabezado `Nombre: valor` enviado en cada solicitud; puede repetirse. El valor no aparece en la salida ni en el log |
| `-out-dir` | (temporal) | directorio de los perfiles; sin él, un directorio temporal cuya ruta se imprime en stderr y que queda para usted |
| `-timeout` | `10s` | plazo adicional de cada solicitud, además de la ventana |
| `-format`, `-out`, `-lang`, `-user-pkg`, `-fail-on`, `-verbose` | | iguales a `analyze`; se pasan al análisis |

La recolección sigue el orden de la receta: primero las instantáneas del par, luego la ventana (CPU, `block` y `mutex` juntos), luego la segunda instantánea del par, que espera el `PairGap` de la receta (60 s), y por último los demás perfiles, uno a la vez. La URL del destino no aparece en el informe.

Ejemplo, con un token en el encabezado, la receta de `heap` y `goroutine` y la salida en JSON:

```bash
bin/gopherscope collect -recipe memory-growth -header "Authorization: Bearer $TOKEN" \
  -out-dir ./perfis -format json http://127.0.0.1:6060/debug/pprof
```

No se debe exponer `/debug/pprof` en el puerto público del servicio: pprof muestra el código en ejecución y, con el encabezado correcto, cualquiera que lo alcance también puede leerlo. Debe dejarse en un puerto interno, o detrás de autenticación, y `collect` debe apuntar hacia él.

Solo se aceptan `http` y `https`. Un certificado que no verifica es un error de lectura (código 2); la CLI no tiene opción para ignorarlo.

## Códigos de salida

| Código | Cuándo |
|---|---|
| 0 | el análisis se ejecutó y ningún problema llega a `-fail-on` |
| 1 | error de uso: opción o subcomando desconocido, valor no válido, ningún archivo, o `-out` apuntando a un archivo de entrada |
| 2 | ningún archivo pudo leerse, o ningún perfil pudo analizarse |
| 3 | un problema llega a la severidad indicada en `-fail-on` |

## Ejemplos

Analizar un perfil de CPU e imprimir el JSON:

```bash
bin/gopherscope analyze -format json -user-pkg example.com/minhaapp cpu.pprof
```

Generar el PDF en inglés, con la salida en un archivo:

```bash
bin/gopherscope analyze -format pdf -lang en-US -out relatorio.pdf cpu.pprof
```

Usar en un pipeline, haciendo fallar el paso cuando hay un problema crítico, y guardar el informe como artefacto:

```bash
bin/gopherscope analyze -format json -fail-on critical -out relatorio.json cpu.pprof
status=$?
if [ "$status" -eq 3 ]; then echo "se encontró un problema crítico"; fi
exit "$status"
```

Con `-fail-on critical`, el código 3 hace que el job falle; `-out` graba el informe incluso cuando el código es 3.

Descargar el perfil de una sesión y analizarlo, con el token del ejemplo:

```bash
curl -H "Authorization: Bearer $TOKEN" -o cpu.pprof \
  http://127.0.0.1:8080/debug/gopherscope/sessions/$ID/profiles/cpu
bin/gopherscope analyze -format json cpu.pprof
```

## Diferencia respecto de la página

La CLI analiza el perfil por lo que contiene; la página y la API analizan la sesión, que además tiene el instante, la receta y el identificador de la sesión. Por eso el campo `trigger` de la sesión en el informe de la CLI es `cli`, y `instance` queda vacío: el host del proceso que ejecuta la CLI no es el proceso perfilado (ADR-0011). Los problemas, con función, archivo y línea, son los mismos para el mismo perfil.

## Campos de máquina del informe

Un `analyze` sin conexión registra la sesión de la ejecución de la CLI, no la del proceso perfilado. Estos campos describen el proceso que ejecuta la CLI (medidos con `gopherscope analyze -format json` sobre `analysis/testdata/hotpath.cpu.go1.27.pprof`, go1.27.4):

| Campo | Lo que escribe la CLI |
|---|---|
| `go_version` | la versión de Go del binario de la CLI (`runtime.Version()`), por ejemplo `go1.27.4` |
| `gomaxprocs` | el `GOMAXPROCS` del proceso de la CLI |
| `num_cpu` | `runtime.NumCPU()` de la máquina que ejecuta la CLI |
| `uptime_ns` | el tiempo desde que se inició el paquete `gopherscope` en el proceso de la CLI (7 a 15 ms medidos en varios análisis sin conexión) |
| `main_module` | vacío: en una sesión sin conexión la CLI no toma el módulo principal del binario (sería el propio módulo de la CLI) |
| `trigger` | `cli` |
| `instance` | vacío (ADR-0011) |
| `steps` | `null`: un análisis sin conexión no tiene receta, así que no hay paso de recolección |
| `rates` | un objeto con los tres campos en cero (`block_rate_ns`, `mutex_fraction`, `mem_profile_rate_bytes`): ninguna recolección fijó tasas de muestreo |

Ninguno de estos campos describe el programa que generó el perfil. Para los valores del proceso perfilado, use los mismos campos de una sesión de `Run` o de la API (allí `main_module` sí se rellena, a partir del build info del binario perfilado).
