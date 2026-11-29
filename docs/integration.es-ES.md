# Integración con frameworks

[English](integration.md) · [Português (Brasil)](integration.pt-BR.md) · [Español](integration.es-ES.md)

GopherScope es un `http.Handler`: la página, la API JSON y las descargas se levantan en una línea, en el framework que su aplicación ya usa.
Esta guía muestra el montaje en ocho frameworks. Cada uno tiene un ejemplo ejecutable en `examples/<nombre>/`, y los fragmentos de abajo son copias de los ejemplos: la prueba `TestDocsMatchExamples` (en `tools/e2e/frameworks_test.go`) falla si un fragmento deja de estar en el archivo del ejemplo. La prueba de extremo a extremo `TestFrameworks` levanta los ocho ejemplos y verifica la misma página y las mismas rutas en todos.

Para la política de autorización, conviene leer [`security.md`](security.es-ES.md) antes de exponer el endpoint.

## Requisitos

- Go 1.26 o más reciente (`go.mod` del módulo raíz).
- Ninguna infraestructura: la sesión se ejecuta en el propio proceso y el informe queda en memoria.

## Instalación

```bash
go get github.com/fsvxavier/gopherscope
go get github.com/fsvxavier/gopherscope/adapters/gin   # só o adaptador do framework que você usa
```

## Frameworks soportados

| Framework | Cómo montar | Módulo a instalar | Ejemplo |
|---|---|---|---|
| `net/http` | `mux.Handle(prefixo+"/", s.HandlerAt(prefixo))` | el módulo raíz | `examples/nethttp` |
| chi v5 | `r.Mount(prefixo, s.HandlerAt(prefixo))` | el módulo raíz (chi es dependencia solo del ejemplo) | `examples/chi` |
| gin | `gsgin.Mount(r, prefixo, s)` | `adapters/gin` | `examples/gin` |
| echo v5 | `gsecho.Mount(e, prefixo, s)` | `adapters/echo` | `examples/echo` |
| echo v4 | `gsechov4.Mount(e, prefixo, s)` | `adapters/echov4` | `examples/echov4` |
| fiber v3 | `gsfiber.Mount(app, prefixo, s)` | `adapters/fiber` | `examples/fiber` |
| fiber v2 | `gsfiberv2.Mount(app, prefixo, s)` | `adapters/fiberv2` | `examples/fiberv2` |
| fasthttp | `api := gsfasthttp.Handler(prefixo, s)` | `adapters/fasthttp` | `examples/fasthttp` |

Cada adaptador es un módulo Go separado, para que la aplicación no cargue el framework que no usa (ADR-0002). Los frameworks fuera de esta tabla (gorilla/mux, hertz y otros) quedan fuera de la v1 (PRJ-06 §4).

## Ejecutar un ejemplo

En la raíz del repositorio, `make examples` compila cada ejemplo en `bin/examples/<nombre>`. Después:

```bash
bin/examples/nethttp -addr 127.0.0.1:8080 -token segredo
```

La primera línea de la salida es `listening on <dirección>`. Se abre `http://127.0.0.1:8080/debug/gopherscope/` con el encabezado `Authorization: Bearer segredo`. Sin el token, el ejemplo responde `403`. Los ejemplos aceptan `-addr`, `-token`, `-record` y `-fixed` (`-fixed` sirve la ruta corregida, que no compila la expresión regular en cada solicitud).

## Prefijo de montaje y proxy inverso

`HandlerAt` y los `Mount` reciben el prefijo público, por ejemplo `/debug/gopherscope`. Los enlaces de la página y los encabezados `Location` llevan ese prefijo, así que la página funciona en un subcamino.

- La raíz del prefijo sin barra final (`/debug/gopherscope`) recibe `308` hacia `/debug/gopherscope/`, porque los enlaces relativos de la página necesitan la barra (`httpapi/basepath.go`).
- Detrás de un proxy que envía `X-Forwarded-Prefix`, el prefijo público viene de ese encabezado, siempre que la opción `WithTrustProxy()` esté activa. Sin la opción, el encabezado se ignora. Un valor que no es un prefijo limpio también se ignora y se registra como `httpapi.prefix.ignored`.
- Precedencia del prefijo público (`httpapi/basepath.go`): `Config.BasePath` (opción del paquete `httpapi`, no de `gopherscope`); luego el encabezado `X-Forwarded-Prefix`, solo con `WithTrustProxy()`; luego el prefijo de montaje de `HandlerAt` y de los `Mount`; por último, el tramo de la ruta que precede a la ruta interna. Quien usa `Handler`/`HandlerAt` por el módulo raíz solo tiene las tres últimas formas.
- Activar `WithTrustProxy()` solo detrás de un proxy que defina el encabezado por cuenta propia: sin él, cualquier cliente puede enviarlo.

## Ejemplos por framework

Cada fragmento monta la biblioteca con las mismas opciones: el servicio, el idioma y el autorizador. El autorizador completo está en [`security.es-ES.md`](security.es-ES.md).

### net/http

`examples/nethttp/main.go`: el servicio usa `http.ServeMux`; GopherScope entra con `HandlerAt`.

<!-- example: nethttp -->
```go
	s, err := gopherscope.New(
		gopherscope.WithService("nethttp-example"),
		gopherscope.WithLang("en-US"),
		gopherscope.WithAuthorizer(authorizer(token)),
	)
	if err != nil {
		return nil, nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /hello", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "hello") }) // the application's own route
	mux.HandleFunc("GET /slug", func(w http.ResponseWriter, req *http.Request) {
		fmt.Fprint(w, checkSlug(req.URL.Query().Get("name"), fixed))
	}) // the route with the planted defect (see checkSlug)
	// Step 2: mount the API under the prefix; the same prefix goes to HandlerAt.
	mux.Handle(mount+"/", s.HandlerAt(mount))
```

### chi v5

`examples/chi/main.go`: GopherScope entra con `r.Mount`, sin adaptador.

<!-- example: chi -->
```go
	s, err := gopherscope.New(
		gopherscope.WithService("chi-example"),
		gopherscope.WithLang("en-US"),
		gopherscope.WithAuthorizer(authorizer(token)),
	)
	if err != nil {
		return nil, nil, err
	}
	r := chi.NewRouter()
	r.Get("/hello", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprintln(w, "hello") }) // the application's own route
	r.Get("/slug", func(w http.ResponseWriter, req *http.Request) {
		fmt.Fprint(w, checkSlug(req.URL.Query().Get("name"), fixed))
	}) // the route with the planted defect (see checkSlug)
	// Step 2: mount the API under the prefix; the same prefix goes to HandlerAt.
	r.Mount(mount, s.HandlerAt(mount))
```

### gin

`examples/gin/main.go`: el adaptador `adapters/gin` registra el prefijo y el comodín en el enrutador.

<!-- example: gin -->
```go
	s, err := gopherscope.New(
		gopherscope.WithService("gin-example"),
		gopherscope.WithLang("en-US"),
		gopherscope.WithAuthorizer(authorizer(token)),
	)
	if err != nil {
		return nil, nil, err
	}
	r := gin.New()
	r.GET("/hello", func(c *gin.Context) { c.String(http.StatusOK, "hello\n") })                        // the application's own route
	r.GET("/slug", func(c *gin.Context) { c.String(http.StatusOK, checkSlug(c.Query("name"), fixed)) }) // the route with the planted defect (see checkSlug)
	// Step 2: mount the API under the prefix with the adapter; it registers the prefix and its wildcard.
	gsgin.Mount(r, mount, s)
```

### echo v5

`examples/echo/main.go`: el adaptador `adapters/echo` (módulo de echo v5).

<!-- example: echo -->
```go
	s, err := gopherscope.New(
		gopherscope.WithService("echo-example"),
		gopherscope.WithLang("en-US"),
		gopherscope.WithAuthorizer(authorizer(token)),
	)
	if err != nil {
		return nil, nil, err
	}
	e := echo.New()
	e.GET("/hello", func(c *echo.Context) error { return c.String(http.StatusOK, "hello\n") })                             // the application's own route
	e.GET("/slug", func(c *echo.Context) error { return c.String(http.StatusOK, checkSlug(c.QueryParam("name"), fixed)) }) // the route with the planted defect (see checkSlug)
	// Step 2: mount the API under the prefix with the adapter; it registers the prefix and its wildcard.
	gsecho.Mount(e, mount, s)
```

### echo v4

`examples/echov4/main.go`: el adaptador `adapters/echov4` (módulo de echo v4).

<!-- example: echov4 -->
```go
	s, err := gopherscope.New(
		gopherscope.WithService("echov4-example"),
		gopherscope.WithLang("en-US"),
		gopherscope.WithAuthorizer(authorizer(token)),
	)
	if err != nil {
		return nil, nil, err
	}
	e := echo.New()
	e.GET("/hello", func(c echo.Context) error { return c.String(http.StatusOK, "hello\n") })                             // the application's own route
	e.GET("/slug", func(c echo.Context) error { return c.String(http.StatusOK, checkSlug(c.QueryParam("name"), fixed)) }) // the route with the planted defect (see checkSlug)
	// Step 2: mount the API under the prefix with the adapter; it registers the prefix and its wildcard.
	gsechov4.Mount(e, mount, s)
```

### fiber v3

`examples/fiber/main.go`: el adaptador `adapters/fiber` (módulo de fiber v3).

<!-- example: fiber -->
```go
	s, err := gopherscope.New(
		gopherscope.WithService("fiber-example"),
		gopherscope.WithLang("en-US"),
		gopherscope.WithAuthorizer(authorizer(token)),
	)
	if err != nil {
		return nil, nil, err
	}
	app := fiber.New()
	app.Get("/hello", func(c fiber.Ctx) error { return c.SendString("hello\n") })                        // the application's own route
	app.Get("/slug", func(c fiber.Ctx) error { return c.SendString(checkSlug(c.Query("name"), fixed)) }) // the route with the planted defect (see checkSlug)
	// Step 2: mount the API under the prefix with the adapter; it registers the prefix and its wildcard.
	gsfiber.Mount(app, mount, s)
```

### fiber v2

`examples/fiberv2/main.go`: el adaptador `adapters/fiberv2` (módulo de fiber v2).

<!-- example: fiberv2 -->
```go
	s, err := gopherscope.New(
		gopherscope.WithService("fiberv2-example"),
		gopherscope.WithLang("en-US"),
		gopherscope.WithAuthorizer(authorizer(token)),
	)
	if err != nil {
		return nil, nil, err
	}
	app := fiber.New(fiber.Config{DisableStartupMessage: true})
	app.Get("/hello", func(c *fiber.Ctx) error { return c.SendString("hello\n") })                        // the application's own route
	app.Get("/slug", func(c *fiber.Ctx) error { return c.SendString(checkSlug(c.Query("name"), fixed)) }) // the route with the planted defect (see checkSlug)
	// Step 2: mount the API under the prefix with the adapter; it registers the prefix and its wildcard.
	gsfiberv2.Mount(app, mount, s)
```

### fasthttp

`examples/fasthttp/main.go`: el adaptador `adapters/fasthttp` devuelve el `RequestHandler` que llama el servidor.

<!-- example: fasthttp -->
```go
	s, err := gopherscope.New(
		gopherscope.WithService("fasthttp-example"),
		gopherscope.WithLang("en-US"),
		gopherscope.WithAuthorizer(authorizer(token)),
	)
	if err != nil {
		return nil, nil, err
	}
	// Step 2: the adapter answers the prefix; the handler of the application answers its own route.
	api := gsfasthttp.Handler(mount, s)
```


## Exportación, trace y grabador de vuelo

El informe de una sesión sale también en CSV, DOCX y PDF, por la página y por la ruta `GET /sessions/{id}/report.{json,csv,docx,pdf}`. El CSV y el DOCX están registrados por defecto; el PDF necesita `WithExporter(pdf.New())`, del módulo `exporters/pdf`. Los formatos, las columnas del CSV y el nombre del archivo están en [`export.es-ES.md`](export.es-ES.md).

El informe también puede traer el trace de ejecución del runtime. Dos recetas recolectan trace: `gc-latency` y `full`, con una ventana de trace de 5 s (`traceWindow` en `collector/recipe.go`). El techo de la ventana de trace es el `MaxTraceWindow` de los límites, 30 s por defecto.

El grabador de vuelo guarda el trace reciente del proceso sin abrir una ventana de recolección. Se activa con `gopherscope.WithFlightRecorder`, que recibe un `runtime/trace.FlightRecorderConfig` (`MinAge` y `MaxBytes`, como en la documentación del paquete `runtime/trace`):

- el grabador vive desde `gopherscope.New` hasta `Close`;
- solo puede haber un grabador en el proceso: otro `Scope`, o la propia aplicación con un grabador, hace que `New` falle con un error que envuelve `collector.ErrFlightActive`;
- un `MinAge` negativo es un error de configuración.

Para OpenTelemetry, véase [`opentelemetry.es-ES.md`](opentelemetry.es-ES.md). Para la CLI que analiza perfiles ya descargados, véase [`cli.es-ES.md`](cli.es-ES.md).

## Disparo automático

`gopherscope.WithTrigger` ejecuta una receta por sí solo cuando se cruza un umbral, y guarda el informe en el almacenamiento de sesiones (RFC-0012 §5 R8). Conviene usarlo cuando el problema desaparece antes de que alguien abra la página: la recolección ocurre en el momento en que la condición se cumple.

```go
s, err := gopherscope.New(
	gopherscope.WithTrigger(gopherscope.Trigger{
		Every:    30 * time.Second,
		Cooldown: 10 * time.Minute,
		Condition: gopherscope.AnyOf(
			gopherscope.HeapAbove(512<<20, "memory-growth"),
			gopherscope.GoroutinesAbove(10000, "goroutine-growth"),
		),
	}),
)
```

- `Every` es el intervalo de observación: 30 s por defecto, y como mínimo 5 s.
- `Condition` recibe un `MetricsSnapshot` (heap en uso, goroutines, fracción de CPU gastada en GC desde el inicio, y hasta diez observaciones anteriores en `History`) y devuelve el nombre de la receta y si debe ejecutarse. Las condiciones listas son `HeapAbove`, `GoroutinesAbove`, `GrowingFor` (crecimiento del heap en N observaciones seguidas) y `AnyOf` (la primera que dispare).
- `Cooldown` es el tiempo, contado desde el inicio de la sesión, en el que el disparo no vuelve a ejecutarse. Cero equivale a `Every`.
- Si otra sesión está en ejecución, el disparo se omite y se registra como `gopherscope.denied` con `reason=busy`. No hay cola: la siguiente observación lo vuelve a intentar.
- El intervalo mínimo (`MinInterval`) cuenta desde el fin de la última sesión del disparo o de las rutas HTTP (`Run` directo no cuenta): una sesión manual justo después de una automática (y al revés) recibe `429` o se omite con `reason=rate_limited`.
- Una sesión automática no aparece en `GET /sessions` mientras se ejecuta (el informe entra en el almacenamiento al terminar) y no se cancela con `DELETE`; `Close` la cancela.

Costo: una goroutine, creada por `New` solo con esta opción, y una lectura de cuatro métricas de `runtime/metrics` cada `Every`. `Close` termina la goroutine y cancela la sesión en curso. Los informes del disparo quedan solo en memoria, con el mismo límite de sesiones y de bytes que las sesiones manuales (`WithLimits`); desaparecen cuando el proceso se reinicia. No hay persistencia en disco en la v1.

El disparo nace sin condición de CPU: la fracción de CPU del proceso no viene de `runtime/metrics` como tasa. Los nombres de las métricas usadas están en RFC-0012 §10.1.

## Rutas

Las rutas son las de RFC-0009 §4.2, relativas al prefijo. Toda ruta pasa por la autorización antes de atenderse (RFC-0012 §5 R1). Los errores siguen el formato JSON `{"error":{"code":"…","message":"…"}}`.

| Método | Ruta | Función | Respuestas |
|---|---|---|---|
| GET | `/` | página inicial: recetas y sesiones recientes | 200 HTML |
| POST | `/sessions` | crea una sesión; cuerpo JSON `{"recipe":"full","window":"30s"}` | 202 con `{"id":…}`; 409 si está ocupado; 429 si supera el límite; 400 si el parámetro no es válido |
| GET | `/sessions/{id}` | estado de la sesión (DER-02 §2) | 200 JSON; 404 |
| DELETE | `/sessions/{id}` | cancela o descarta | 204; 404 |
| GET | `/sessions/{id}/report` | informe en HTML | 200; 409 si no terminó |
| GET | `/sessions/{id}/report.{json,csv,docx,pdf}` | exportación | 200 con `Content-Disposition`; 404 si el exportador no está registrado |
| GET | `/sessions/{id}/profiles/{kind}` | perfil en bruto para `go tool pprof` | 200 `application/octet-stream` |
| GET | `/healthz` | la biblioteca está montada; no revela nada | 204 |

La página dispara la sesión con `POST /sessions` y consulta el estado con `GET /sessions/{id}`, en lugar de mantener una conexión abierta; así el `WriteTimeout` del servidor no corta la recolección (PRJ-03/FR-034, RFC-0009 §5 R4).

## Idioma del informe

`WithLang` elige el idioma del texto legible y de la página: `pt-BR` (el predeterminado), `en-US` o `es-ES` (RFC-0015 §4.1). La ruta `GET /sessions/{id}/report?lang=en-US` cambia el idioma de una página; un valor desconocido cae en el idioma del `Scope`.
