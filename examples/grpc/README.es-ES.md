# grpc

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Un servidor gRPC sobre el servicio de salud estándar de `google.golang.org/grpc`, con el GopherScope en un puerto de diagnóstico dentro del mismo proceso.

## Qué muestra

Un servicio que responde gRPC y mantiene el GopherScope en un puerto de diagnóstico (RFC-0016 §3, ADR-0024 ítem 3). El servidor gRPC ejecuta
el servicio de salud de su módulo, `google.golang.org/grpc/health`, que no necesita código generado propio. El puerto de diagnóstico es un
puerto HTTP, servido con `net/http` y protegido por el autorizador: sin `-token` responde solo a `127.0.0.1`, y con `-token` exige el token
bearer (RFC-0016 §5 R3, ADR-0011). El módulo gRPC es una dependencia solo de este ejemplo; el módulo raíz no lo importa (ADR-0024 ítem 3). Está
fijado en `google.golang.org/grpc v1.85.0` en `go.mod`, la versión estable más reciente en el proxy de módulos de Go cuando se verificó el
2026-11-27 (`go list -m google.golang.org/grpc@latest`).

<!-- verify expect="google\.golang\.org/grpc v1\.85\.0" -->
```sh
grep 'google.golang.org/grpc ' go.mod
```

La comprobación de salud planta un problema, `cpu.regex_compile`: `compileService` compila una expresión regular en cada `Check` para un
nombre de servicio. `-fixed` sirve la comprobación corregida, que la compila una sola vez (RFC-0016 §10.1, ADR-0021 ítems 2 y 3).

## Integrar en 3 pasos

La integración son tres pasos, escritos en `newService` en `main.go`:

1. Crear el `Scope` con `gopherscope.New`. Guarda las sesiones, y `WithAuthorizer` decide quién puede llamar a la API. Sin autorizador, se
   rechaza toda solicitud.
2. Servir gRPC: registrar el servicio de salud con `healthpb.RegisterHealthServer` en un `grpc.Server`, y ejecutar `gs.Serve` sobre un
   listener. El `checker` del ejemplo valida el nombre antes de consultar al servidor de salud estándar.
3. Montar la API bajo un prefijo del puerto de diagnóstico con `mux.Handle` y `s.HandlerAt`, y abrir la página en `/debug/gopherscope/`. El
   prefijo en `mux.Handle` y en `HandlerAt` debe ser el mismo.

```go
s, err := gopherscope.New(gopherscope.WithAuthorizer(authorizer(token)))
gs := grpc.NewServer()
healthpb.RegisterHealthServer(gs, checker{Server: hs, fixed: fixed})
mux.Handle("/debug/gopherscope/", s.HandlerAt("/debug/gopherscope"))
// open http://127.0.0.1:<port>/debug/gopherscope/ in a browser
```

## Leer el informe

La comprobación de salud de este ejemplo planta un problema: `compileService` compila una expresión regular en cada llamada. El informe
escrito por `-record` tiene su hallazgo, en `output/report.json`. Los hallazgos son las entradas del array `findings`, así que los comandos
siguientes leen solo esa parte.

<!-- verify expect="cpu\.regex_compile" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"code"'
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar.

**Título.** El título nombra el problema: una expresión regular compilada mientras el programa se ejecuta, y su parte de la CPU.

<!-- verify expect="Regex compilation during warm-up uses [0-9]+% of the CPU" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"title"'
```

**Dónde.** `location` indica la función `main.compileService`, el archivo `main.go` y la línea 55, que es la llamada `regexp.MustCompile` de la
comprobación. La línea del código fuente es la misma:

<!-- verify expect="main\.compileService" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="MustCompile" -->
```sh
sed -n '55p' main.go
```

**Evidencia.** `evidence` contiene la parte de la CPU que tomó la función en la ventana de 2 s, y el umbral de la regla,
`cpu.regex_share`, que es 2%. Los números son los medidos; la página solo los redondea para mostrarlos.

<!-- verify expect="threshold.{1,4}0\.02" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"threshold"'
```

**Corrección.** La corrección compila la expresión una sola vez, en una variable de nivel de paquete, y casa con ella. En este servicio, la
"solicitud" del texto del catálogo es una llamada a `Check`. `-fixed` sirve esa versión, y `output-fixed/report.json` no tiene hallazgo en
`main.go`:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c '"code"' || true
```

El ejemplo graba justo después de que arranca el proceso, así que el informe marca el perfil como tomado durante el calentamiento: el
subtipo es `warmup` y la confianza es `low`, como indican RFC-0003 §5 R11 y RFC-0004 §5 R3. Fuera del calentamiento, la misma regla informa el
hallazgo con confianza alta, y la corrección no cambia.

<!-- verify expect="warmup" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"subtype"'
```

## Ejecutar

El primer comando inicia el servidor en puertos aleatorios para los dos protocolos e imprime las dos direcciones en sus dos primeras líneas.
El `timeout` lo detiene a los 2 segundos, y el comando acepta eso como estado de salida 124.

<!-- verify expect="(?s)listening on 127\.0\.0\.1:[0-9]+.*grpc on 127\.0\.0\.1:[0-9]+" -->
```sh
timeout 2 ./grpc -addr 127.0.0.1:0 -grpc-addr 127.0.0.1:0 || [ $? -eq 124 ]
```

La recolección por la API, como lo hace un cliente: arrancar el servidor, hacer POST a `/sessions`, consultar la sesión con GET hasta que
quede en `done` y abrir su página de informe. La sesión solo ve el trabajo del servicio cuando los clientes gRPC lo llaman, así que el bloque
del README arranca el servidor y pasa a la API; la ejecución grabada tiene cuatro clientes gRPC que llaman a `Check` durante los 2 s de la
sesión.

<!-- verify expect="(?s)session [0-9a-f]{32} done.*report page: 200" -->
```sh
log=$(mktemp); ./grpc -addr 127.0.0.1:0 -grpc-addr 127.0.0.1:0 >"$log" 2>&1 &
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

El comando que sirve imprime `listening on 127.0.0.1:<port>` para el puerto de diagnóstico y `grpc on 127.0.0.1:<port>` para gRPC, como sus
dos primeras líneas, y atiende hasta que se detiene. El bloque de la API imprime `session <id> done` y `report page: 200`.

`-record` ejecuta una sesión por HTTP mientras cuatro clientes gRPC llaman al servicio de salud, y escribe el informe en el directorio
indicado. El informe completo de la ejecución grabada está en [output/report.json](output/report.json) y su página en `output/report.html`; la
salida de cada comando está en [output/commands.txt](output/commands.txt). Con `-fixed`, `output-fixed/` contiene el informe de la
comprobación corregida, sin ningún hallazgo en `main.go`. Con `-token`, el puerto de diagnóstico responde `403` a una solicitud sin el token
bearer, y `200` con él.

## Regenerar

```sh
make examples-record EXAMPLE=grpc
```
