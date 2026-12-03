# Framework integration

[English](integration.md) · [Português (Brasil)](integration.pt-BR.md) · [Español](integration.es-ES.md)

GopherScope is an `http.Handler`: the page, the JSON API, and the downloads come up in one line, in the framework your application already uses.
This guide shows the setup in eight frameworks. Each one has a runnable example in `examples/<name>/`, and the excerpts below are copies of the examples: the test `TestDocsMatchExamples` (in `tools/e2e/frameworks_test.go`) fails if an excerpt stops being in the example's file. The end-to-end test `TestFrameworks` starts the eight examples and checks the same page and the same routes in all of them.

For the authorization policy, read [`security.md`](security.md) before exposing the endpoint.

## Requirements

- Go 1.26 or later (`go.mod` of the root module).
- No infrastructure: the session runs in the process itself and the report stays in memory.

## Installation

```bash
go get github.com/fsvxavier/gopherscope
go get github.com/fsvxavier/gopherscope/adapters/gin   # only the adapter of the framework you use
```

## Supported frameworks

| Framework | How to mount | Module to install | Example |
|---|---|---|---|
| `net/http` | `mux.Handle(prefixo+"/", s.HandlerAt(prefixo))` | the root module | `examples/nethttp` |
| chi v5 | `r.Mount(prefixo, s.HandlerAt(prefixo))` | the root module (chi is a dependency only of the example) | `examples/chi` |
| gin | `gsgin.Mount(r, prefixo, s)` | `adapters/gin` | `examples/gin` |
| echo v5 | `gsecho.Mount(e, prefixo, s)` | `adapters/echo` | `examples/echo` |
| echo v4 | `gsechov4.Mount(e, prefixo, s)` | `adapters/echov4` | `examples/echov4` |
| fiber v3 | `gsfiber.Mount(app, prefixo, s)` | `adapters/fiber` | `examples/fiber` |
| fiber v2 | `gsfiberv2.Mount(app, prefixo, s)` | `adapters/fiberv2` | `examples/fiberv2` |
| fasthttp | `api := gsfasthttp.Handler(prefixo, s)` | `adapters/fasthttp` | `examples/fasthttp` |

Each adapter is a separate Go module, so that the application does not carry the framework it does not use (ADR-0002). Frameworks outside this table (gorilla/mux, hertz, and others) are outside v1 (PRJ-06 §4).

## Running an example

At the root of the repository, `make examples` compiles each example into `bin/examples/<name>`. Then:

```bash
bin/examples/nethttp -addr 127.0.0.1:8080 -token segredo
```

The first line of the output is `listening on <address>`. Open `http://127.0.0.1:8080/debug/gopherscope/` with the header `Authorization: Bearer segredo`. Without the token, the example responds `403`. The examples accept `-addr`, `-token`, `-record`, and `-fixed` (`-fixed` serves the corrected route, which does not compile a regular expression on each request).

## Mount prefix and reverse proxy

`HandlerAt` and the `Mount` functions take the public prefix, for example `/debug/gopherscope`. The page's links and the `Location` headers carry that prefix, so the page works under a subpath.

- The root of the prefix without a trailing slash (`/debug/gopherscope`) receives `308` to `/debug/gopherscope/`, because the page's relative links need the slash (`httpapi/basepath.go`).
- Behind a proxy that sends `X-Forwarded-Prefix`, the public prefix comes from that header, provided the `WithTrustProxy()` option is enabled. Without the option, the header is ignored. A value that is not a clean prefix is also ignored and recorded as `httpapi.prefix.ignored`.
- Precedence of the public prefix (`httpapi/basepath.go`): `Config.BasePath` (an option of the `httpapi` package, not of `gopherscope`); then the `X-Forwarded-Prefix` header, only with `WithTrustProxy()`; then the mount prefix of `HandlerAt` and of the `Mount` functions; finally, the part of the path that precedes the internal route. Whoever uses `Handler`/`HandlerAt` through the root module only has the last three forms.
- Enable `WithTrustProxy()` only behind a proxy that sets the header on its own: without it, any client can send it.

## Examples per framework

Each excerpt sets up the library with the same options: the service, the language, and the authorizer. The full authorizer is in [`security.md`](security.md).

### net/http

`examples/nethttp/main.go`: the service uses `http.ServeMux`; GopherScope comes in with `HandlerAt`.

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

`examples/chi/main.go`: GopherScope comes in with `r.Mount`, without an adapter.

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

`examples/gin/main.go`: the `adapters/gin` adapter registers the prefix and the wildcard on the router.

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

`examples/echo/main.go`: the `adapters/echo` adapter (echo v5 module).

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

`examples/echov4/main.go`: the `adapters/echov4` adapter (echo v4 module).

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

`examples/fiber/main.go`: the `adapters/fiber` adapter (fiber v3 module).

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

`examples/fiberv2/main.go`: the `adapters/fiberv2` adapter (fiber v2 module).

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

`examples/fasthttp/main.go`: the `adapters/fasthttp` adapter returns the `RequestHandler` that the server calls.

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


## Export, trace, and flight recorder

The session's report also comes out as CSV, DOCX, and PDF, through the page and through the route `GET /sessions/{id}/report.{json,csv,docx,pdf}`. CSV and DOCX are registered by default; PDF needs `WithExporter(pdf.New())`, from the `exporters/pdf` module. The formats, the CSV columns, and the file name are in [`export.md`](export.md).

The report can also carry the runtime's execution trace. Two recipes collect a trace: `gc-latency` and `full`, with a trace window of 5 s (`traceWindow` in `collector/recipe.go`). The ceiling of the trace window is the `MaxTraceWindow` limit, 30 s by default.

The flight recorder keeps the process's recent trace without opening a collection window. It is turned on with `gopherscope.WithFlightRecorder`, which takes a `runtime/trace.FlightRecorderConfig` (`MinAge` and `MaxBytes`, as in the documentation of the `runtime/trace` package):

- the recorder lives from `gopherscope.New` until `Close`;
- only one recorder can exist in the process: another `Scope`, or the application itself with a recorder, makes `New` fail with an error that wraps `collector.ErrFlightActive`;
- a negative `MinAge` is a configuration error.

For OpenTelemetry, see [`opentelemetry.md`](opentelemetry.md). For the CLI that analyzes profiles already downloaded, see [`cli.md`](cli.md).

## Automatic trigger

`gopherscope.WithTrigger` runs a recipe by itself when a threshold is crossed, and stores the report in the session store (RFC-0012 §5 R8). Use it when the problem goes away before anyone opens the page: the collection happens at the moment the condition holds.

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

- `Every` is the observation interval: 30 s by default, and at least 5 s.
- `Condition` receives a `MetricsSnapshot` (heap in use, goroutines, fraction of CPU spent in GC since the start, and up to ten previous observations in `History`) and returns the recipe name and whether it should run. The ready-made conditions are `HeapAbove`, `GoroutinesAbove`, `GrowingFor` (heap growth over N consecutive observations), and `AnyOf` (the first one that fires).
- `Cooldown` is the time, counted from the start of the session, during which the trigger does not run again. Zero means `Every`.
- If another session is running, the trigger is skipped and recorded as `gopherscope.denied` with `reason=busy`. There is no queue: the next observation tries again.
- The minimum interval (`MinInterval`) counts from the end of the last session of the trigger or of the HTTP routes (a direct `Run` does not count): a manual session right after an automatic one (and the reverse) receives `429` or is skipped with `reason=rate_limited`.
- An automatic session does not appear in `GET /sessions` while it runs (the report enters the store when it finishes) and is not canceled by `DELETE`; `Close` cancels it.

Cost: one goroutine, created by `New` only with this option, and a read of four metrics from `runtime/metrics` every `Every`. `Close` ends the goroutine and cancels the session in progress. The trigger's reports are kept only in memory, with the same session and byte limits as the manual sessions (`WithLimits`); they disappear when the process restarts. There is no disk persistence in v1.

The trigger has no CPU condition at launch: the process's CPU fraction does not come from `runtime/metrics` as a rate. The names of the metrics used are in RFC-0012 §10.1.

## Routes

The routes are those of RFC-0009 §4.2, relative to the prefix. Every route goes through authorization before being served (RFC-0012 §5 R1). Errors follow the JSON format `{"error":{"code":"…","message":"…"}}`.

| Method | Route | Function | Responses |
|---|---|---|---|
| GET | `/` | home page: recipes and recent sessions | 200 HTML |
| POST | `/sessions` | creates a session; JSON body `{"recipe":"full","window":"30s"}` | 202 with `{"id":…}`; 409 if busy; 429 if above the limit; 400 if the parameter is invalid |
| GET | `/sessions/{id}` | session state (DER-02 §2) | 200 JSON; 404 |
| DELETE | `/sessions/{id}` | cancels or discards | 204; 404 |
| GET | `/sessions/{id}/report` | report in HTML | 200; 409 if not finished |
| GET | `/sessions/{id}/report.{json,csv,docx,pdf}` | export | 200 with `Content-Disposition`; 404 if the exporter is not registered |
| GET | `/sessions/{id}/profiles/{kind}` | raw profile for `go tool pprof` | 200 `application/octet-stream` |
| GET | `/healthz` | the library is mounted; reveals nothing | 204 |

The page starts the session with `POST /sessions` and checks the state with `GET /sessions/{id}`, instead of keeping a connection open; this way the server's `WriteTimeout` does not cut the collection (PRJ-03/FR-034, RFC-0009 §5 R4).

## Report language

`WithLang` chooses the language of the human-readable text and of the page: `pt-BR` (the default), `en-US`, or `es-ES` (RFC-0015 §4.1). The route `GET /sessions/{id}/report?lang=en-US` switches the language of a page; an unknown value falls back to the language of the `Scope`.
