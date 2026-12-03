# worker

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Un servicio sin ruta HTTP propia: un bucle de trabajo consulta sus jobs, y el GopherScope lee el proceso por un puerto de diagnóstico, o por un
archivo de informe.

## Qué muestra

Un worker que no tiene API para su trabajo (RFC-0016 §3, ADR-0024 ítem 2). Su bucle toma jobs hasta que el programa se detiene; el
GopherScope queda en un puerto de diagnóstico bajo `/debug/gopherscope`, detrás del autorizador (RFC-0016 §5 R3, ADR-0011). Sin `-token`, el
puerto responde solo a `127.0.0.1`; con `-token`, exige el token bearer. El bucle planta un problema, `cpu.regex_compile`: `compileRule` compila
una expresión regular en cada job, y `-fixed` ejecuta la comprobación corregida, que la compila una sola vez (RFC-0016 §10.1, ADR-0021 ítems 2
y 3).

El ejemplo muestra las dos formas de leer un informe sin una página: el archivo que escribe `-report`, y una línea de log por problema con
`log/slog` (ADR-0024 ítem 2).

## Integrar en 3 pasos

La integración son tres llamadas, escritas en `newDiag` y `main` en `main.go`:

1. Crear el `Scope` con `gopherscope.New`. Guarda las sesiones, y `WithAuthorizer` decide quién puede llamar a la API. Sin autorizador, se
   rechaza toda solicitud.
2. Montar la API bajo un prefijo de su servidor con `mux.Handle` y `s.HandlerAt`. El prefijo en `mux.Handle` y en `HandlerAt` debe ser el
   mismo. Un servicio que no tiene servidor puede llamar a `s.Run` y escribir el informe por su cuenta, como hace `-report`.
3. Abrir la página en `/debug/gopherscope/`, o leer el archivo de informe y las líneas de log que escribe `-report`.

```go
s, err := gopherscope.New(gopherscope.WithAuthorizer(authorizer(token)))
mux.Handle("/debug/gopherscope/", s.HandlerAt("/debug/gopherscope"))
// open http://127.0.0.1:<port>/debug/gopherscope/ in a browser
```

## Leer el informe

El bucle de este ejemplo planta un problema: `compileRule` compila una expresión regular en cada job. El informe escrito por `-record` tiene su
hallazgo, en `output/report.json`. Los hallazgos son las entradas del array `findings`, así que los comandos siguientes leen solo esa parte.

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

**Dónde.** `location` indica la función `main.compileRule`, el archivo `main.go` y la línea 51, que es la llamada `regexp.MustCompile` de la
comprobación. La línea del código fuente es la misma:

<!-- verify expect="main\.compileRule" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep -A4 '"location"'
```

<!-- verify expect="MustCompile" -->
```sh
sed -n '51p' main.go
```

**Evidencia.** `evidence` contiene la parte de la CPU que tomó la función en la ventana de 2 s, y el umbral de la regla, `cpu.regex_share`, que
es 2%. Los números son los medidos; la página solo los redondea para mostrarlos.

<!-- verify expect="threshold.{1,4}0\.02" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"threshold"'
```

**Corrección.** La corrección compila la expresión una sola vez, en una variable de nivel de paquete, y casa con ella. En un worker, la
"solicitud" del texto del catálogo es un job del bucle. `-fixed` sirve esa versión, y `output-fixed/report.json` no tiene hallazgo en `main.go`:

<!-- verify expect="(?m)^0$" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output-fixed/report.json | grep -c '"code"' || true
```

El ejemplo graba justo después de que arranca el proceso, así que el informe marca el perfil como tomado durante el calentamiento: el subtipo es
`warmup` y la confianza es `low`, como indican RFC-0003 §5 R11 y RFC-0004 §5 R3. Fuera del calentamiento, la misma regla informa el hallazgo
con confianza alta, y la corrección no cambia.

<!-- verify expect="warmup" -->
```sh
sed -n '/"findings"/,/"suppressed"/p' output/report.json | grep '"subtype"'
```

## Ejecutar

El primer comando ejecuta una sesión del bucle y escribe `report.json` en el archivo indicado. Registra una línea por problema y termina.

<!-- verify expect="level=WARN msg=problem code=cpu\.regex_compile function=main\.compileRule file=main\.go line=51" -->
```sh
./worker -report "$(mktemp -d)/report.json"
```

El segundo comando sirve el puerto de diagnóstico hasta que se detiene. El `timeout` lo detiene a los 2 segundos, y el comando acepta eso como
estado de salida 124.

<!-- verify expect="listening on 127\.0\.0\.1:[0-9]+" -->
```sh
timeout 2 ./worker -addr 127.0.0.1:0 || [ $? -eq 124 ]
```

La recolección por la API, como lo hace un cliente: arrancar el worker, hacer POST a `/sessions`, consultar la sesión con GET hasta que quede en
`done` y abrir su página de informe. El worker no necesita una solicitud propia: su bucle es el trabajo que ve la sesión.

<!-- verify expect="(?s)session [0-9a-f]{32} done.*report page: 200" -->
```sh
log=$(mktemp); ./worker -addr 127.0.0.1:0 >"$log" 2>&1 &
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

`-report` imprime una línea para el hallazgo, `level=WARN msg=problem code=cpu.regex_compile function=main.compileRule file=main.go line=51`, y
escribe el informe en el archivo indicado. El informe completo de la ejecución grabada está en [output/report.json](output/report.json) y su página
en `output/report.html`; la salida de cada comando está en [output/commands.txt](output/commands.txt).

El comando que sirve imprime `listening on 127.0.0.1:<port>` como primera línea y atiende hasta que se detiene; `timeout` lo detiene a los 2
segundos, y el segundo comando acepta eso como estado de salida 124. El bloque de la API imprime `session <id> done` y `report page: 200`.

Con `-fixed`, `-record` escribe la comprobación corregida en `output-fixed/`: el informe no tiene hallazgo en `main.go`. Una ejecución sin
`-token` atiende solo 127.0.0.1; con `-token`, el puerto responde `403` a una solicitud sin el token bearer, y `200` con él.

## Regenerar

```sh
make examples-record EXAMPLE=worker
```
