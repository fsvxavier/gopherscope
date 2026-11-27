# PRJ-06 — Integrações com frameworks HTTP

**Projeto GopherScope** · v0.1 (proposta) · 2026-11-22 · Origem: pedido do owner na thread do projeto

## 1. Princípio

O GopherScope entrega **um** `http.Handler` (ADR-0002). Todo framework relevante de Go ou é compatível com `net/http` ou traz um conversor oficial de `http.Handler`. Por isso cada adaptador é uma função de poucas linhas, e o comportamento é idêntico em todos.

O GopherScope **não** depende do endpoint `/debug/pprof` do framework: ele lê os perfis direto do runtime (ADR-0006). Quem já expõe o pprof do framework pode manter os dois.

## 2. Matriz de integração

Versões consultadas no proxy de módulos do Go em 2026-11-22. A coluna **Conversor** foi conferida com `go doc` na versão indicada (PRJ-12 §2 V10).

| Framework | Versão consultada | Base | Conversor de `http.Handler` | Módulo do adaptador |
|---|---|---|---|---|
| `net/http` | Go 1.27 | nativo | não precisa | módulo raiz |
| chi | `github.com/go-chi/chi/v5` v5.5.0 | `net/http` | não precisa (`r.Mount`) | módulo raiz (só exemplo) |
| gorilla/mux | `github.com/gorilla/mux` v1.8.1 | `net/http` | não precisa `[não verificado]` | módulo raiz (só exemplo) |
| gin | `github.com/gin-gonic/gin` v1.12.0 | `net/http` | `gin.WrapH(h http.Handler) gin.HandlerFunc` | `adapters/gin` |
| echo v5 | `github.com/labstack/echo/v5` v5.4.7 | `net/http` | `echo.WrapHandler(h http.Handler) echo.HandlerFunc` | `adapters/echo` |
| echo v4 | `github.com/labstack/echo/v4` v4.16.6 | `net/http` | `echo.WrapHandler(h http.Handler) echo.HandlerFunc` | `adapters/echov4` (a decidir, §4; decidido em 2026-11-27) |
| fiber v3 | `github.com/gofiber/fiber/v3` v3.7.0 | fasthttp | `adaptor.HTTPHandler(h http.Handler) fiber.Handler` em `middleware/adaptor` | `adapters/fiber` |
| fiber v2 | `github.com/gofiber/fiber/v2` v2.52.16 | fasthttp | `adaptor.HTTPHandler` em `middleware/adaptor` | `adapters/fiberv2` |
| fasthttp | `github.com/valyala/fasthttp` v1.79.0 | próprio | `fasthttpadaptor.NewFastHTTPHandler(h http.Handler) fasthttp.RequestHandler` | `adapters/fasthttp` |
| hertz | `github.com/cloudwego/hertz` v0.10.6 | próprio | `[não verificado]` | fora da v1 (§4) |

## 3. O que o adaptador precisa garantir

1. **Prefixo.** O handler recebe o caminho sem o prefixo de montagem, ou conhece o prefixo por opção, para gerar links corretos (RFC-0009 §5 R3).
2. **Curinga.** A rota do framework casa o prefixo e tudo abaixo dele (`/*` em fiber e gin, `/*` em echo).
3. **Métodos.** `GET` para página e downloads, `POST` para iniciar sessão.
4. **Corpo em fluxo.** No fasthttp v1.79.0 o conversor guarda a resposta em memória, a menos que o handler chame `Flush` (lido no código de `fasthttpadaptor`). O desenho não depende de streaming: a sessão é assíncrona e a página consulta o estado (PRJ-03/FR-034).
5. **Autorização.** O adaptador não cria atalho de autorização; vale a função configurada no `Scope` (ADR-0011). Middleware de autenticação do framework pode ser aplicado antes, na rota.

## 4. Fora da v1 e questões abertas

- **hertz, beego, go-zero, kratos, GoFrame:** existem e estão ativos (PRJ-12 §3.4), mas ficam fora da v1. Entram por pedido, cada um como módulo novo em `adapters/`.
- **echo v4 e v5 ao mesmo tempo:** são módulos com caminhos de importação diferentes. Proposta: adaptador para os dois, se o owner usa a v4 em produção. Aberto em RFC-0009 §10. **Decidido em 2026-11-27 pelo owner: adaptadores para v4 e v5 (`adapters/echov4` e `adapters/echo`); ver RFC-0009 §10.1.**
- **fiber v2:** a v3 é a linha atual; a v2 ainda recebe versões. Proposta: manter os dois adaptadores na v1.

## 4.1 Integração com OpenTelemetry

Não é integração de framework, mas segue a mesma regra de módulo separado: `integrations/otel` usa só a API do OTel e recebe os provedores da aplicação (ADR-0016; RFC-0014). Funciona igual em todos os frameworks desta página, porque se liga ao `Scope`, não à rota.

## 5. Pprof nativo de cada framework (para referência)

Não é usado pelo GopherScope, mas o CLI pode coletar por eles (PRJ-03/FR-061).

| Framework | Pacote | Chamada |
|---|---|---|
| `net/http` | `net/http/pprof` | importação anônima registra `/debug/pprof/` no `DefaultServeMux` |
| chi | `chi/v5/middleware` | `r.Mount("/debug", middleware.Profiler())` |
| gin | `github.com/gin-contrib/pprof` v1.5.8 | `pprof.Register(r)` |
| echo v4 | `github.com/labstack/echo-contrib/pprof` v0.50.1 | `pprof.Register(e)` |
| echo v5 | `github.com/labstack/echo-contrib/v5/pprof` v5.0.1 | `pprof.Register(e)` (nota de 2026-11-27) |
| fiber v3 | `fiber/v3/middleware/pprof` | `app.Use(pprof.New())` |
| fiber v2 | `fiber/v2/middleware/pprof` | `app.Use(pprof.New())` (nota de 2026-11-27) |
| fasthttp | `fasthttp/pprofhandler` | `pprofhandler.PprofHandler` |

> **Nota de 2026-11-27 (conferida na fonte, sem dependência nova).** O echo v5 tem série própria do echo-contrib: `github.com/labstack/echo-contrib/v5` v5.0.0 e v5.0.1 trazem `pprof.Register(e *echo.Echo, ...)` e exigem `github.com/labstack/echo/v5`. Logo, a premissa do pedido do owner de 2026-11-27 ("echo v5 não tem pprof de echo-contrib") não se confirmou na fonte; o exemplo `echo` (echo v5) não adiciona o módulo e o README diz que ele existe e não é usado. O fiber v2 expõe `middleware/pprof` com `New(config ...Config) fiber.Handler`, a mesma forma do v3. Conferido com `go doc` nos módulos dos exemplos e com o código do módulo baixado (`echo-contrib` v0.50.1 e `v5` v5.0.0/v5.0.1, `gin-contrib/pprof` v1.5.8).
