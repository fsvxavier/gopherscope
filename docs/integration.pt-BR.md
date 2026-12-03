# Integração com frameworks

[English](integration.md) · [Português (Brasil)](integration.pt-BR.md) · [Español](integration.es-ES.md)

O GopherScope é um `http.Handler`: a página, a API JSON e os downloads sobem numa linha, no framework que a sua aplicação já usa.
Este guia mostra a montagem em oito frameworks. Cada um tem um exemplo executável em `examples/<nome>/`, e os trechos abaixo são
cópias dos exemplos: o teste `TestDocsMatchExamples` (em `tools/e2e/frameworks_test.go`) falha se um trecho deixar de estar no arquivo
do exemplo. O teste ponta a ponta `TestFrameworks` sobe os oito exemplos e confere a mesma página e as mesmas rotas em todos.

Para a política de autorização, leia [`security.pt-BR.md`](security.pt-BR.md) antes de expor o endpoint.

## Requisitos

- Go 1.26 ou mais novo (`go.mod` do módulo raiz).
- Nenhuma infraestrutura: a sessão roda no próprio processo e o relatório fica em memória.

## Instalação

```bash
go get github.com/fsvxavier/gopherscope
go get github.com/fsvxavier/gopherscope/adapters/gin   # só o adaptador do framework que você usa
```

## Frameworks suportados

| Framework | Como montar | Módulo a instalar | Exemplo |
|---|---|---|---|
| `net/http` | `mux.Handle(prefixo+"/", s.HandlerAt(prefixo))` | o módulo raiz | `examples/nethttp` |
| chi v5 | `r.Mount(prefixo, s.HandlerAt(prefixo))` | o módulo raiz (chi é dependência só do exemplo) | `examples/chi` |
| gin | `gsgin.Mount(r, prefixo, s)` | `adapters/gin` | `examples/gin` |
| echo v5 | `gsecho.Mount(e, prefixo, s)` | `adapters/echo` | `examples/echo` |
| echo v4 | `gsechov4.Mount(e, prefixo, s)` | `adapters/echov4` | `examples/echov4` |
| fiber v3 | `gsfiber.Mount(app, prefixo, s)` | `adapters/fiber` | `examples/fiber` |
| fiber v2 | `gsfiberv2.Mount(app, prefixo, s)` | `adapters/fiberv2` | `examples/fiberv2` |
| fasthttp | `api := gsfasthttp.Handler(prefixo, s)` | `adapters/fasthttp` | `examples/fasthttp` |

Cada adaptador é um módulo Go separado, para que a aplicação não carregue o framework que não usa (ADR-0002). Os frameworks fora
desta tabela (gorilla/mux, hertz e outros) ficam fora da v1 (PRJ-06 §4).

## Rodar um exemplo

Na raiz do repositório, `make examples` compila cada exemplo em `bin/examples/<nome>`. Depois:

```bash
bin/examples/nethttp -addr 127.0.0.1:8080 -token segredo
```

A primeira linha da saída é `listening on <endereço>`. Abra `http://127.0.0.1:8080/debug/gopherscope/` com o cabeçalho
`Authorization: Bearer segredo`. Sem o token, o exemplo responde `403`. Os exemplos aceitam `-addr`, `-token`, `-record` e `-fixed`
(`-fixed` serve a rota corrigida, que não compila expressão regular a cada requisição).

## Prefixo de montagem e proxy reverso

`HandlerAt` e os `Mount` recebem o prefixo público, por exemplo `/debug/gopherscope`. Os links da página e os cabeçalhos `Location`
levam esse prefixo, então a página funciona em subcaminho.

- A raiz do prefixo sem barra final (`/debug/gopherscope`) recebe `308` para `/debug/gopherscope/`, porque os links relativos da
  página precisam da barra (`httpapi/basepath.go`).
- Atrás de um proxy que envia `X-Forwarded-Prefix`, o prefixo público vem desse cabeçalho, desde que a opção `WithTrustProxy()` esteja
  ligada. Sem a opção, o cabeçalho é ignorado. Um valor que não é um prefixo limpo também é ignorado e registrado como
  `httpapi.prefix.ignored`.
- Precedência do prefixo público (`httpapi/basepath.go`): `Config.BasePath` (opção do pacote `httpapi`, não do `gopherscope`); depois o
  cabeçalho `X-Forwarded-Prefix`, só com `WithTrustProxy()`; depois o prefixo de montagem de `HandlerAt` e dos `Mount`; por fim, o trecho
  do caminho que antecede a rota interna. Quem usa `Handler`/`HandlerAt` pelo módulo raiz só tem as três últimas formas.
- Ligue `WithTrustProxy()` só atrás de um proxy que defina o cabeçalho por conta própria: sem ele, qualquer cliente pode enviá-lo.

## Exemplos por framework

Cada trecho monta a biblioteca com as mesmas opções: o serviço, o idioma e o autorizador. O autorizador completo está em
[`security.pt-BR.md`](security.pt-BR.md).

### net/http

`examples/nethttp/main.go`: o serviço usa `http.ServeMux`; o GopherScope entra com `HandlerAt`.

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

`examples/chi/main.go`: o GopherScope entra com `r.Mount`, sem adaptador.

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

`examples/gin/main.go`: o adaptador `adapters/gin` registra o prefixo e o curinga no roteador.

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

`examples/echo/main.go`: o adaptador `adapters/echo` (módulo do echo v5).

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

`examples/echov4/main.go`: o adaptador `adapters/echov4` (módulo do echo v4).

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

`examples/fiber/main.go`: o adaptador `adapters/fiber` (módulo do fiber v3).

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

`examples/fiberv2/main.go`: o adaptador `adapters/fiberv2` (módulo do fiber v2).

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

`examples/fasthttp/main.go`: o adaptador `adapters/fasthttp` devolve o `RequestHandler` que o servidor chama.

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


## Exportação, trace e gravador de voo

O relatório de uma sessão sai também em CSV, DOCX e PDF, pela página e pela rota `GET /sessions/{id}/report.{json,csv,docx,pdf}`. O
CSV e o DOCX estão registrados por padrão; o PDF precisa de `WithExporter(pdf.New())`, do módulo `exporters/pdf`. Os formatos, as
colunas do CSV e o nome do arquivo estão em [`export.pt-BR.md`](export.pt-BR.md).

O relatório também pode trazer o trace de execução do runtime. Duas receitas coletam trace: `gc-latency` e `full`, com uma janela de trace
de 5 s (`traceWindow` em `collector/recipe.go`). O teto da janela de trace é o `MaxTraceWindow` dos limites, 30 s por padrão.

O gravador de voo guarda o trace recente do processo sem abrir uma janela de coleta. Liga-se com `gopherscope.WithFlightRecorder`, que
recebe um `runtime/trace.FlightRecorderConfig` (`MinAge` e `MaxBytes`, como na documentação do pacote `runtime/trace`):

- o gravador vive de `gopherscope.New` até `Close`;
- só pode haver um gravador no processo: outro `Scope`, ou a própria aplicação com um gravador, faz `New` falhar com um erro que
  envolve `collector.ErrFlightActive`;
- `MinAge` negativo é erro de configuração.

Para o OpenTelemetry, veja [`opentelemetry.pt-BR.md`](opentelemetry.pt-BR.md). Para o CLI que analisa perfis já baixados, veja [`cli.pt-BR.md`](cli.pt-BR.md).

## Disparo automático

`gopherscope.WithTrigger` roda uma receita sozinho quando um limiar é cruzado, e guarda o relatório no armazenamento de sessões
(RFC-0012 §5 R8). Use-o quando o problema some antes de alguém abrir a página: a coleta acontece na hora em que a condição vale.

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

- `Every` é o intervalo de observação: 30 s por padrão, e no mínimo 5 s.
- `Condition` recebe um `MetricsSnapshot` (heap em uso, goroutines, fração de CPU gasta em GC desde o início, e até dez observações
  anteriores em `History`) e devolve o nome da receita e se ela deve rodar. As condições prontas são `HeapAbove`, `GoroutinesAbove`,
  `GrowingFor` (crescimento do heap em N observações seguidas) e `AnyOf` (a primeira que disparar).
- `Cooldown` é o tempo, contado a partir do início da sessão, em que o disparo não roda de novo. Zero vale `Every`.
- Se outra sessão estiver rodando, o disparo é pulado e registrado como `gopherscope.denied` com `reason=busy`. Não há fila: a próxima
  observação tenta de novo.
- O intervalo mínimo (`MinInterval`) conta a partir do fim da última sessão do disparo ou das rotas HTTP (`Run` direto não conta):
  uma sessão manual logo depois de uma automática (e o contrário) recebe `429` ou é pulada com `reason=rate_limited`.
- Uma sessão automática não aparece em `GET /sessions` enquanto roda (o relatório entra no armazenamento ao terminar) e não é
  cancelada por `DELETE`; `Close` a cancela.

Custo: uma goroutine, criada por `New` só com essa opção, e uma leitura de quatro métricas de `runtime/metrics` a cada `Every`. `Close`
encerra a goroutine e cancela a sessão em andamento. Os relatórios do disparo ficam só na memória, com o mesmo limite de sessões e de
bytes das sessões manuais (`WithLimits`); somem quando o processo reinicia. Não há persistência em disco na v1.

O disparo nasce sem condição de CPU: a fração de CPU do processo não vem de `runtime/metrics` como taxa. Os nomes das métricas usadas
estão em RFC-0012 §10.1.

## Rotas

As rotas são as de RFC-0009 §4.2, relativas ao prefixo. Toda rota passa pela autorização antes de ser atendida (RFC-0012 §5 R1). Os
erros seguem o formato JSON `{"error":{"code":"…","message":"…"}}`.

| Método | Rota | Função | Respostas |
|---|---|---|---|
| GET | `/` | página inicial: receitas e sessões recentes | 200 HTML |
| POST | `/sessions` | cria sessão; corpo JSON `{"recipe":"full","window":"30s"}` | 202 com `{"id":…}`; 409 se ocupado; 429 se acima do limite; 400 se parâmetro inválido |
| GET | `/sessions/{id}` | estado da sessão (DER-02 §2) | 200 JSON; 404 |
| DELETE | `/sessions/{id}` | cancela ou descarta | 204; 404 |
| GET | `/sessions/{id}/report` | relatório em HTML | 200; 409 se não terminou |
| GET | `/sessions/{id}/report.{json,csv,docx,pdf}` | exportação | 200 com `Content-Disposition`; 404 se o exportador não está registrado |
| GET | `/sessions/{id}/profiles/{kind}` | perfil bruto para `go tool pprof` | 200 `application/octet-stream` |
| GET | `/healthz` | a biblioteca está montada; não revela nada | 204 |

A página dispara a sessão com `POST /sessions` e consulta o estado com `GET /sessions/{id}`, em vez de manter uma conexão aberta;
assim o `WriteTimeout` do servidor não corta a coleta (PRJ-03/FR-034, RFC-0009 §5 R4).

## Idioma do relatório

`WithLang` escolhe o idioma do texto humanizado e da página: `pt-BR` (o padrão), `en-US` ou `es-ES` (RFC-0015 §4.1). A rota
`GET /sessions/{id}/report?lang=en-US` troca o idioma de uma página; um valor desconhecido cai no idioma do `Scope`.
