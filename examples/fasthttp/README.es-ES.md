# fasthttp

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Un pequeño servicio fasthttp con el GopherScope montado en `/debug/gopherscope` mediante el adaptador de fasthttp, detrás de un autorizador real.

## Qué muestra

La API servida bajo un prefijo público en fasthttp mediante el adaptador `adapters/fasthttp` (RFC-0009 §4.1, §5 R5, ADR-0002). `gsfasthttp.Handler`
responde a las solicitudes bajo el prefijo con el handler del Scope, mediante `fasthttpadaptor.NewFastHTTPHandler`; compara la ruta con el
prefijo y devuelve el 404 de fasthttp a las demás rutas, porque fasthttp no tiene enrutador. El handler quita el prefijo, y los enlaces de la
página y las encabezados `Location` llevan el prefijo. El prefijo sin barra final redirige al prefijo con barra. fasthttp es una dependencia
solo de este módulo de ejemplo y del adaptador, no de la biblioteca (ADR-0002). Sin `-token`, el servidor responde solo a `127.0.0.1`; con
`-token`, exige el token bearer (RFC-0016 §5 R3, ADR-0011). La ruta `/slug` planta un problema, `cpu.regex_compile`: compila una expresión
regular en cada solicitud, y `-fixed` sirve la ruta corregida, que la compila una sola vez (RFC-0016 §10.1, ADR-0021 ítems 2 y 3).

## Integrar en 3 pasos

La integración son tres llamadas, escritas en `newService` en `main.go`:

1. Crear el `Scope` con `gopherscope.New`. Guarda las sesiones, y `WithAuthorizer` decide quién puede llamar a la API. Sin autorizador, se
   rechaza toda solicitud.
2. Servir la API bajo un prefijo con `gsfasthttp.Handler`. El prefijo es el que sirve el Scope; el handler responde a él y deja las demás
   rutas a su servidor.
3. Abrir la página en `/debug/gopherscope/`. La página de inicio lista las recetas y tiene el formulario que inicia una sesión.

```go
s, err := gopherscope.New(gopherscope.WithAuthorizer(authorize))
h := gsfasthttp.Handler("/debug/gopherscope", s)
// srv := &fasthttp.Server{Handler: h}; open http://127.0.0.1:8080/debug/gopherscope/ in a browser
```

## Leer el informe

La ruta `/slug` de este ejemplo planta un problema: compila una expresión regular en cada solicitud. El informe escrito por `-record` tiene
su hallazgo, de `output/report.json`:

<!-- verify expect="cpu\.regex_compile" -->
```sh
grep '"code"' output/report.json
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título nombra el problema: una expresión regular compilada mientras el programa se ejecuta, y su parte de la CPU.

<!-- verify expect="Regex compilation" -->
```sh
grep '"title"' output/report.json
```

**Dónde.** `location` indica la función `main.compileSlug`, el archivo `main.go` y la línea 105, que es la llamada `regexp.MustCompile` de la
ruta. La línea del código fuente es la misma:

<!-- verify expect="main\.compileSlug" -->
```sh
grep -A4 '"location"' output/report.json
```

<!-- verify expect="MustCompile" -->
```sh
sed -n '105p' main.go
```

**Evidencia.** `evidence` contiene la parte de la CPU que tomó la función en la ventana de 2 s, y el umbral de la regla,
`cpu.regex_share`, que es 2%. Los números son los medidos; la página solo los redondea para mostrarlos.

<!-- verify expect="threshold[^0-9]*0\.02" -->
```sh
grep '"threshold"' output/report.json
```

**Corrección.** La corrección compila la expresión una sola vez, en una variable de nivel de paquete, y casa con ella. `-fixed` sirve esa
versión, y `output-fixed/report.json` no tiene hallazgo con este código:

<!-- verify expect="(?m)^0$" -->
```sh
grep -c '"cpu.regex_compile"' output-fixed/report.json || true
```

El ejemplo graba justo después de que arranca el proceso, así que el informe marca el perfil como tomado durante el calentamiento: el
subtipo es `warmup` y la confianza es `low`, como indican RFC-0003 §5 R11 y RFC-0004 §5 R3. Fuera del calentamiento, la misma regla informa
el hallazgo con confianza alta, y la corrección no cambia.

<!-- verify expect="warmup" -->
```sh
grep '"subtype"' output/report.json
```

## Ejecutar

<!-- verify expect="listening on 127\.0\.0\.1:[0-9]+" -->
```sh
./fasthttp -record "$(mktemp -d)"
```

<!-- verify expect="listening on 127\.0\.0\.1:[0-9]+" -->
```sh
timeout 2 ./fasthttp -addr 127.0.0.1:0 || [ $? -eq 124 ]
```

La recolección por la API, como lo hace un cliente: arrancar el servidor, hacer POST a `/sessions`, consultar la sesión con GET hasta que
quede en `done` y abrir su página de informe.

<!-- verify expect="(?s)session [0-9a-f]{32} done.*report page: 200" -->
```sh
log=$(mktemp); ./fasthttp -addr 127.0.0.1:0 >"$log" 2>&1 &
pid=$!; trap 'kill $pid' EXIT
for i in $(seq 1 50); do grep -q '^listening on' "$log" && break; sleep 0.1; done
base="http://$(sed -n 's/^listening on //p' "$log")/debug/gopherscope"
# 1. POST /sessions starts the session and answers 202 with its id
id=$(curl -s -X POST -H 'Content-Type: application/json' -d '{"recipe":"cpu-high","window":"2s"}' "$base/sessions" | sed 's/.*"id":"\([0-9a-f]*\)".*/\1/')
# 2. GET /sessions/{id} until the state is done
for i in $(seq 1 100); do curl -s "$base/sessions/$id" | grep -q '"state":"done"' && break; sleep 0.2; done
echo "session $id done"
# 3. the report page of the session opens
curl -s -o /dev/null -w 'report page: %{http_code}\n' -H 'Accept: text/html' "$base/sessions/$id/report"
```

## Salida esperada

`-record` imprime `listening on 127.0.0.1:<port>`, ejecuta una sesión por HTTP y escribe `report.json` y `report.html` en el directorio
indicado; los comandos de este README escriben en un directorio temporal, así que `output/` cambia solo con `make examples-record`. La
salida de cada comando está en `output/commands.txt`. Sin `-record`, el servidor imprime la misma primera línea y atiende hasta que se
detiene; `timeout` lo detiene a los 2 s, y el segundo comando acepta eso como estado de salida 124. El bloque de la API imprime
`session <id> done` y `report page: 200`.

Con `-fixed`, `-record` escribe la ruta corregida en `output-fixed/`: `report.json` y `report.html` sin ningún hallazgo de
`cpu.regex_compile`. La ruta la recibe el cliente de grabación durante los 2 s de la sesión, así que el hallazgo viene del trabajo de las
solicitudes.

## Junto al middleware de pprof

fasthttp tiene `github.com/valyala/fasthttp/pprofhandler`: `PprofHandler(ctx)` sirve los perfiles crudos de Go en las rutas bajo
`/debug/pprof` de la solicitud que recibe. GopherScope no lo necesita: lee los perfiles dentro del proceso y sirve el análisis, con la
localización y la evidencia de cada hallazgo, bajo `/debug/gopherscope`. Los dos pueden funcionar en paralelo. Este ejemplo responde a sus
propias rutas y no llama al handler de pprof.

## Regenerar

```sh
make examples-record EXAMPLE=fasthttp
```
