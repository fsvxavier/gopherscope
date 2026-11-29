# auth-prefix

[English](README.md) · [Português (Brasil)](README.pt-BR.md) · [Español](README.es-ES.md)

Un servicio `net/http` cuyo GopherScope se publica detrás de un proxy inverso en `/svc/gs`, con un token bearer delante.

## Qué muestra

Dos cosas que un servicio debe resolver bien antes de exponer el GopherScope (ADR-0011, RFC-0009 §5 R3, RFC-0016 §7):

- **Autorización.** La API rechaza una petición sin el token con `403 unauthorized` y atiende una que lo incluye. Sin `-token`, solo atiende
  a `127.0.0.1`, y `serve` se niega a arrancar en cualquier otra dirección pública sin token.
- **Prefijo detrás de un proxy.** El GopherScope escucha en una dirección interna bajo `/internal/gs`, y un proxy inverso lo publica en
  `/svc/gs`. El proxy define `X-Forwarded-Prefix: /svc/gs`, y la API solo lo lee porque `WithTrustProxy` está definido en ese handler. El
  `Location` de `POST /sessions` pasa a llevar `/svc/gs`, así que un cliente detrás del proxy lo sigue. Sin `WithTrustProxy` la cabecera
  se ignora, y el `Location` apunta al montaje interno `/internal/gs`, que el proxy no publica: un cliente detrás del proxy recibe un 404
  al seguirlo.

## Integrar en 3 pasos

La integración son tres llamadas, escritas en `newBackend` y `newProxy` en `main.go`:

1. Crear el `Scope` con `gopherscope.New`, con `WithAuthorizer` y, solo detrás de un proxy que define la cabecera por su cuenta,
   `WithTrustProxy`. Sin autorizador, se rechaza toda petición.
2. Montarlo con `s.HandlerAt` bajo el prefijo interno, y poner delante un proxy inverso que reescriba el prefijo público al interno, definir
   `X-Forwarded-Prefix` (sobrescribiendo cualquier valor que el cliente haya enviado) y reenviar la cabecera `Authorization`.
3. Abrir la página en `/svc/gs/` a través del proxy. La página de inicio lista las recetas y tiene el formulario que inicia una sesión.

Hmm, I said impersonal earlier but here I used "Cree/Móntelo" (usted form). Consistency: decide es-ES uses impersonal "se" + infinitive? Mixed usage is inconsistent. I'll make es-ES use infinitive/impersonal style. Step texts: "Crear el `Scope`..." infinitive "Crear" fine as step text. Let's correct: use infinitives for steps: "Crear el `Scope` con ...", "Montarlo con `s.HandlerAt`..., y poner delante...", "Abrir la página en ...". Good: infinitive imperatives are fine. And "se ignora", "se rechaza". Consistent: infinitives for steps, impersonal "se" for passive. I'll use that for es-ES. Similarly for pt-BR, imperative "Crie" is standard; OK.

Also "`Replace the busy wait...`" stays.

```go
s, err := gopherscope.New(gopherscope.WithAuthorizer(authorize), gopherscope.WithTrustProxy())
mux.Handle("/internal/gs/", s.HandlerAt("/internal/gs"))
// the proxy publishes it: /svc/gs/... -> /internal/gs/..., with X-Forwarded-Prefix: /svc/gs
```

## Leer el informe

Este ejemplo no planta ningún problema, así que su propio informe no tiene hallazgos. Para mostrar cómo es un hallazgo, este es uno real,
del informe grabado de `problem-cpu-busy-loop` (`../problem-cpu-busy-loop/output/report.json`):

<!-- verify expect="cpu\.busy_loop" -->
```sh
grep '"code"' ../problem-cpu-busy-loop/output/report.json
```

Un hallazgo tiene cuatro partes que un desarrollador junior puede aplicar:

- **Título:** `Busy loop with no blocking uses 100% of the CPU`. Nombra el problema en una línea.
- **Dónde:** `location` indica la función `main.Spin`, el archivo `main.go` y la línea 29. Empezar por ahí.
- **Evidencia:** `core_fraction` vale 0,995 frente al umbral 0,9 en una ventana de 2 s, así que la función ocupó casi un núcleo entero
  durante la ventana. El número es medido; la página solo lo redondea para mostrarlo.
- **Corrección:** `Replace the busy wait with a blocking channel, sync.Cond or time.Ticker, and respect the context.` El campo `why` dice lo
  que cuesta la espera activa: se pierde un núcleo por goroutine en ese estado.

## Ejecutar

Sin token, la dirección pública debe ser la de loopback. El `timeout` detiene el servidor a los 2 segundos, y el comando acepta eso como
estado de salida 124. La primera línea es la del proxy público y la segunda la del oyente interno:

<!-- verify expect="(?s)listening on 127\.0\.0\.1:[0-9]+.*internal on 127\.0\.0\.1:[0-9]+" -->
```sh
timeout 2 ./auth-prefix -addr 127.0.0.1:0 || [ $? -eq 124 ]
```

Con token, el servidor rechaza una petición sin él y atiende una que lo envía. El token se genera en cada ejecución, así que los comandos
nunca lo imprimen:

<!-- verify expect="(?s)without token: 403.*with token: 200" -->
```sh
tok=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
log=$(mktemp); ./auth-prefix -addr 127.0.0.1:0 -token "$tok" >"$log" 2>&1 &
pid=$!; trap 'kill $pid' EXIT
for i in $(seq 1 50); do grep -q '^listening on' "$log" && break; sleep 0.1; done
base="http://$(sed -n 's/^listening on //p' "$log")/svc/gs"
curl -s -o /dev/null -w 'without token: %{http_code}\n' "$base/"
curl -s -o /dev/null -w 'with token: %{http_code}\n' -H "Authorization: Bearer $tok" "$base/"
```

La recolección a través del proxy, como lo hace un cliente: arrancar el servidor, hacer POST a `/sessions`, consultar la sesión con GET
hasta que quede en `done` y abrir su página de informe. Cada petición lleva el token y pasa por `/svc/gs`:

<!-- verify expect="(?s)session [0-9a-f]{32} done.*report page: 200" -->
```sh
tok=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
log=$(mktemp); ./auth-prefix -addr 127.0.0.1:0 -token "$tok" >"$log" 2>&1 &
pid=$!; trap 'kill $pid' EXIT
for i in $(seq 1 50); do grep -q '^listening on' "$log" && break; sleep 0.1; done
base="http://$(sed -n 's/^listening on //p' "$log")/svc/gs"
auth="Authorization: Bearer $tok"
# 1. POST /sessions starts the session and answers 202 with its id
id=$(curl -s -X POST -H "$auth" -H 'Content-Type: application/json' -d '{"recipe":"cpu-high","window":"2s"}' "$base/sessions" | sed 's/.*"id":"\([0-9a-f]*\)".*/\1/')
# 2. GET /sessions/{id} until the state is done
for i in $(seq 1 100); do curl -s -H "$auth" "$base/sessions/$id" | grep -q '"state":"done"' && break; sleep 0.2; done
echo "session $id done"
# 3. the report page of the session opens through the proxy
curl -s -o /dev/null -w 'report page: %{http_code}\n' -H "$auth" -H 'Accept: text/html' "$base/sessions/$id/report"
```

## Salida esperada

`auth-prefix -addr 127.0.0.1:0` imprime `listening on 127.0.0.1:<port>` y `internal on 127.0.0.1:<port>`, y después atiende hasta que se
detiene. `-record <dir>` ejecuta una sesión a través del proxy con un token aleatorio, y escribe `report.json` y `report.html` en `<dir>`; el
token nunca se imprime.

Los bloques de token imprimen `without token: 403` y `with token: 200`. El bloque de recolección imprime `session <id> done` y
`report page: 200`.

La salida real de cada bloque verificado está en `output/commands.txt`. El informe de la ejecución grabada está en `output/report.json` y
`output/report.html`. Los enlaces de la página de informe se resuelven por `/svc/gs`, y la prueba `TestLinksBehindProxy` los comprueba.

Los comandos de este README no escriben nada en el directorio del ejemplo, así que `output/` cambia solo con `make examples-record`.

## Regenerar

```sh
make examples-record EXAMPLE=auth-prefix
```
