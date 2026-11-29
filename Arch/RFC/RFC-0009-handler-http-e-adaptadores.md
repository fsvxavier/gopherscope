# RFC-0009 — Handler HTTP e adaptadores de framework

- **Status:** rascunho
- **Data:** 2026-11-22
- **Decisões que implementa:** ADR-0002, ADR-0009, ADR-0011
- **Origem:** pedido do owner na thread do projeto
- **Referências:** PRJ-03, PRJ-06, PRJ-12, RFC-0001, RFC-0002, RFC-0012, DER-02

## 1. Problema

Servir a página, a API e os downloads por um `http.Handler` que funcione igual em qualquer framework, sem depender de conexão longa.

## 2. Escopo e fora de escopo

- **Escopo:** rotas, sessão assíncrona, prefixo, adaptadores.
- **Fora de escopo:** conteúdo da página (RFC-0010); formatos de exportação (RFC-0011); regras de autorização e limite (RFC-0012).

## 3. Modelo

A coleta leva dezenas de segundos. Manter a requisição aberta esbarra no `WriteTimeout` do servidor e em tempo limite de proxy. Por isso a sessão é **assíncrona**: `POST` cria e devolve o identificador na hora; a página consulta o estado; quando termina, lê o relatório.

Sessões vivem num armazenamento em memória com limite (RFC-0012 §5 R6). O identificador é aleatório (`crypto/rand`, 128 bits).

## 4. Contratos

### 4.1 Ports (assinaturas Go)

```go
package httpapi

func New(svc Service, cfg Config) http.Handler

type Config struct {
	BasePath string // prefixo público, ex.: "/debug/gopherscope"; vazio = detectar
}

// adapters/gin
func Mount(r gin.IRouter, path string, s *gopherscope.Scope)
// adapters/echo
func Mount(e *echo.Echo, path string, s *gopherscope.Scope)
// adapters/fiber (v3) e adapters/fiberv2
func Mount(r fiber.Router, path string, s *gopherscope.Scope)
// adapters/fasthttp
func Handler(path string, s *gopherscope.Scope) fasthttp.RequestHandler
```

### 4.2 Rotas HTTP

Caminhos relativos ao prefixo. Toda rota passa pela autorização (RFC-0012 §5 R1).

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

Erros em JSON no formato `{"error":{"code":"busy","message":"…"}}`.

### 4.3 Eventos

Não se aplica.

## 5. Algoritmos e regras

- **R1.** O roteamento interno usa `http.ServeMux` com padrões de método e curinga, da biblioteca padrão.
- **R2.** `POST /sessions` inicia a sessão numa goroutine ligada a um contexto próprio (não ao da requisição) com prazo igual à duração máxima da receita mais folga. Essa é a única goroutine que a biblioteca cria, e só enquanto a sessão roda.
- **R3 — Prefixo.** Todo link e formulário da página é relativo ao prefixo. Ordem para descobri-lo: `Config.BasePath`; senão o cabeçalho `X-Forwarded-Prefix`, só se a opção de confiar em proxy estiver ligada; senão a montagem de `Prefixed` (usada por `Scope.HandlerAt`), que corta o caminho e não é o prefixo público; senão a diferença entre `r.URL.Path` e o caminho interno. Os adaptadores passam o `path` de montagem a `Scope.HandlerAt`, não a `Config.BasePath` (revisão de 2026-11-27 em §10.1, achado M1 do PR #54).
- **R4 — Sem conexão longa.** Nenhuma rota escreve por mais de alguns segundos. A página consulta `/sessions/{id}` a cada 2 s, com `<meta http-equiv="refresh">` quando não há script.
- **R5 — Adaptadores.** Cada `Mount` registra o prefixo e o curinga do framework, para todos os métodos usados, e delega ao conversor de PRJ-06 §2. Nada além disso (ADR-0002).
- **R6 — Cabeçalhos.** `Cache-Control: no-store`, `X-Content-Type-Options: nosniff`, `Content-Security-Policy` que só permite recursos da própria resposta, `Referrer-Policy: no-referrer`.
- **R7 — Mudança de estado só por `POST` e `DELETE`,** com verificação de origem (`Origin` ou `Sec-Fetch-Site`) contra requisição forjada entre sites.

## 6. Estados e erros

Estados da sessão em RFC-0002 §6. Códigos de erro: `unauthorized`, `busy`, `rate_limited`, `invalid_recipe`, `invalid_window`, `not_found`, `not_ready`, `exporter_unavailable`.

## 7. Segurança

RFC-0012 inteiro. O handler nunca reflete entrada do usuário na página sem escape (`html/template`).

## 8. Observabilidade

Log por requisição que muda estado: quem (o que o autorizador devolver como identidade), receita, resultado.

## 9. Plano de teste

- **T1.** Tabela de rotas com `httptest`: cada linha de §4.2, com e sem autorização.
- **T2.** Sessão completa pelo HTTP com janela de 1 s: `POST`, consulta até `done`, relatório.
- **T3.** Segundo `POST` durante sessão: 409.
- **T4.** R3: montado em `/`, em `/debug/gs` e atrás de prefixo de proxy; todos os links resolvem.
- **T5.** R7: `POST` com `Origin` de outro site é recusado.
- **T6.** Por adaptador, com o framework real: `GET /`, `POST /sessions`, download de arquivo binário íntegro (compara hash) e resposta 404 dentro do prefixo.
- **T7.** Exemplo executável por framework em `examples/`, compilado no CI.

## 10. Abertos

- Adaptador para echo v4 além do v5: owner (PRJ-06 §4). **Decidido em 2026-11-27 pelo owner: adaptadores para v4 e v5 (ver §10.1).**

### 10.1 Revisões registradas

- **2026-11-27 — furo M1 do PR #53 (BE-F2-009) fechado: recusa por origem loga (decisão do owner).** A recusa de origem cruzada de §5 R7 registra `gopherscope.denied` em Warn com `reason` = `cross_origin` e `remote`, no logger do `Config`, como a recusa do autorizador (RFC-0012 §8 e a entrada de RFC-0012 §10.1 da mesma data). A resposta 403 e o corpo `unauthorized` não mudam. Código: `httpapi/handler.go`. Os testes de adaptador (`TestOriginThroughAdaptor`) só conferem o 403 e não dependem da ausência de log; a prova do registro está em `httpapi` (`TestCrossOriginLogged`). Motivo: a entrada de BE-F2-009 em 2026-11-27 deixou o furo registrado sem decisão.

- **2026-11-27 — códigos de erro e origem (BE-F2-002, PR #35).** Além dos códigos de §6: `method_not_allowed` (405, com `Allow`) para método não registrado numa rota existente; `internal` (500) para falha de `crypto/rand` em `POST /sessions` e de codificação ou exportação do relatório; caminho sem rota responde 404 `not_found` (`no such route`). Requisição de origem cruzada recusada responde 403 com o código `unauthorized` de §6 (`cross-origin request refused`). A verificação de origem usa `http.CrossOriginProtection` da biblioteca padrão. `Scope.Handler` e `HandlerAt` seguem respondendo 403 a tudo até a BE-F2-003 instalar a autorização (ADR-0011); `WithInsecureNoAuth` não foi declarada na BE-F1-015 e nasce na BE-F2-003. Corpo com um segundo valor JSON responde 400 `invalid_recipe`. A CSP `script-src 'unsafe-inline'` cumpre R6 (sem origem externa, `default-src 'none'`) e será revista com hash ou nonce na BE-F2-004. Motivo: furos de §6 achados na implementação e na revisão.

- **2026-11-23 — interface `Service` e rota de exportação.** (1) `httpapi.New(svc Service, cfg Config)` recebe `type Service interface{ Session(ctx context.Context, recipe collector.Recipe, meta Meta) Result }`, com `Meta{ID, Actor, Trigger}` e `Result{Report, Raw, Err}`; o `Scope` passa um adaptador interno. Assim `httpapi` não importa o pacote raiz e recebe também os perfis brutos, que a rota `/sessions/{id}/profiles/{kind}` serve. (2) O curinga do `http.ServeMux` casa só segmento inteiro, então a linha `report.{json,csv,docx,pdf}` de §4.2 é registrada como `GET /sessions/{id}/{file}`, e o handler separa nome e extensão; a URL pública não muda. (3) `Config` ganha, além de `BasePath`, os campos de exportadores, autorização, limites e confiança em proxy, cada um na tarefa que o usa (BE-F2-002, BE-F2-003, BE-F2-006). Motivo: achados ao escrever os arquivos de `Tarefas/`.
- **2026-11-27 — BE-F2-003: autorização, limites e campos de Config.** (1) `Config` ganha `Store`, `Authorize func(*http.Request) (actor string, err error)`, `MinInterval`, `MaxCPUWindow`, `MaxTraceWindow` e `Now`. Sem `Store`, `New` entra em pânico, porque é erro de programação; a raiz monta o store a partir de `Limits`. Sem `Authorize`, toda requisição recebe 403 `unauthorized` com mensagem fixa, e o motivo vai só para o log (RFC-0012 §8). (2) A ordem dos middlewares é `securityHeaders(authorize(checkOrigin(api)))`: a recusa de autorização também leva os cabeçalhos de §5 R6, e a autorização roda antes do `ServeMux` e antes de ler o corpo. (3) `429 rate_limited` leva `Retry-After` em segundos inteiros, arredondados para cima. (4) `400 invalid_window` também vale para a janela padrão da receita acima do máximo, e a mensagem cita o máximo. (5) `Start` faz a verificação de ocupado, a de intervalo e o registro numa seção crítica só. Código: `httpapi/handler.go`, `httpapi/auth.go`, `httpapi/limits.go`, `httpapi/runner.go`, `httpapi/routes.go`.
- **2026-11-27 — `GET /sessions/{id}/profiles/{kind}` não serve o trace (BE-F3-006, decisão do orquestrador).** Para `kind = trace` a rota responde 404 `not_found` (`no such profile in this session`), o mesmo que para um tipo que a sessão não coletou. O trace bruto não é baixado por padrão: entra no relatório pelo resumo, e a análise do trace bruto fica com `tracex.Summarize` (BE-F3-005). O teste `TestTraceDownload` fixa o 404 e confere que `allocs` da mesma sessão ainda baixa. Motivo: RFC-0008 §7 exige a mesma autorização da página, e o trace traz nomes de função, rótulos de tarefa e mensagens de `trace.Log`, que a máscara de rótulos (RFC-0012 §5 R5) não alcança. A reabertura do download exige mascarar esses eventos ou decisão nova registrada aqui e em RFC-0012 §10.1. Código de erro: `not_found` de §6, não um código novo.
- **2026-11-27 — BE-F2-004: CSP com hash e rota do relatório (substitui a nota de CSP da BE-F2-002).** (1) A CSP deixa de usar `'unsafe-inline'`: `style-src` e `script-src` admitem o `<style>` e o `<script>` da página pelo SHA-256 do conteúdo exato (`'sha256-…'`), calculado em `render/html` (`ScriptSource`, `StyleSource`) e lido pelo `httpapi` no carregamento do pacote. Um byte alterado no script muda o hash e o navegador recusa o script; `TestInlineHashes` e `TestReportPage` provam o vínculo. A CSP continua valendo para todas as respostas (R6). (2) `Config` ganha `Lang` (o idioma do `Scope`, `WithLang`); `GET /sessions/{id}/report` passa a responder a página de `html.Render` com `Lang` e `BasePath`, e o corpo é montado antes do status, de modo que uma falha de renderização sai como 500 `internal`. (3) `GET /` segue com a página provisória até a BE-F2-005, que escreve a página inicial de R9/§4.2. Motivo: o bloco de `Arquivos:` da BE-F2-004 não listava `httpapi`, e a rota e a CSP são consumidores da página; a rota entra nesta tarefa por decisão do orquestrador.
- **2026-11-27 — BE-F2-004, revisão do PR #40 (M1, B2).** (1) O idioma da página vem de `?lang=` quando o valor está em `html.Langs()`; senão, do `Scope` (`Config.Lang`, `WithLang`); valor desconhecido cai no do `Scope`, e sem `Scope` cai em pt-BR. O cabeçalho `Accept-Language` não é lido: a tarefa o pedia, mas não há regra de negociação de idioma no acervo, e a escolha fica registrada aqui como decisão do owner, a confirmar. (2) A CSP de §5 R6 deixa de nomear `img-src`: nenhuma página nem resposta do handler carrega imagem; a CSP fica `default-src 'none'; style-src <hash>; script-src <hash>`. (3) A renderização da página passa por uma variável de pacote (`renderReport`) só para o teste injetar falha; a falha vira 500 `internal`, e nenhuma página parcial é enviada.
- **2026-11-27 — BE-F2-005: página inicial, formulário, espera e falha.** (1) `GET /` serve a página inicial de `html.RenderIndex` (receitas com aviso de custo, sessões recentes, limites e formulário). O placeholder `homePage` sai de `httpapi/routes.go`, e a ligação entra nesse arquivo como na BE-F2-004: a tarefa não listava `httpapi` em `Arquivos:` (furo registrado na entrega). (2) `POST /sessions` aceita `application/x-www-form-urlencoded` com os campos `recipe` e `window` (lacuna 1 da tarefa). Com `Accept` que pede HTML, responde `303` com `Location: sessions/{id}/report`; sem ele, mantém `202` com JSON. Erros do formulário saem no formato de §6. (3) `GET /sessions/{id}/report` de sessão ainda não encerrada responde `200` com a página de espera (`<meta http-equiv="refresh" content="2">`) para quem pede HTML. Quem pede JSON (`Accept` sem `text/html`) continua com `409 not_ready`, e `report.json` não muda. (4) Sessão `failed` sem relatório responde `200` com a página do erro e os perfis coletados (RFC-0010 §6), em vez de `404`; `report.json` segue `404`. Motivo: a página precisa funcionar sem script (RFC-0010 §5 R2), e a espera é o que R4 pede no lugar de conexão longa.

- **2026-11-27 — BE-F2-006: montagem sob prefixo, `Location`, barra final e `WithTrustProxy`.** (1) `Config` ganha `TrustProxy`. `X-Forwarded-Prefix` só é lido com ele ligado (R3); um cabeçalho que não é prefixo limpo é ignorado e registrado como `httpapi.prefix.ignored`. Um `Config.BasePath` que não é prefixo limpo faz `New` entrar em pânico, porque é erro de programação. (2) `Location` dos `202` e dos `303` leva o prefixo descoberto (`/debug/gs/sessions/{id}`, `/debug/gs/sessions/{id}/report`). Sem prefixo descoberto, segue relativo, porque resolve a partir da página que enviou a requisição. (3) Barra final: `GET <prefixo>` sem barra responde `308` para `<prefixo>/`, com a query preservada e os cabeçalhos de §5 R6; com a montagem em `"/prefixo/"` no `ServeMux`, o próprio `ServeMux` responde `307` (conferido em `net/http` do Go 1.27.4) antes do handler. A página usa links relativos, por isso a barra é obrigatória, e o redirecionamento é a decisão, no lugar de links absolutos. (4) Símbolo exportado novo: `httpapi.Prefixed(h, basePath)`, que `Scope.HandlerAt` usa. Ele passa o prefixo por contexto e o handler retira-o antes de rotear. Não há segundo handler: o intervalo entre sessões e a seção crítica ficam no `runner`, único por `Scope`. (5) `html.Options.BasePath` recebe o prefixo descoberto; a renderização ainda não o usa. Motivo: achado B1 da BE-F2-002 (`HandlerAt` ignorava o `basePath`), adiamento de `WithTrustProxy` pela BE-F2-003, e a revisão da BE-F2-005 (`/prefixo` e `/prefixo/` resolviam diferente).

- **2026-11-27 — BE-F2-007: adaptadores de gin e de echo; echo v4 fica fora desta entrega.** (1) O adaptador de echo entregue é o de echo v5 (`github.com/labstack/echo/v5` v5.4.7, PRJ-06 §2), em `adapters/echo`. O de echo v4 (`adapters/echov4`) **não** foi criado: depende de resposta do owner (PRJ-06 §4, lacuna desta seção), e a fila não o pede nesta tarefa. Decisão pendente; quando o owner responder, a tarefa que o cria registra aqui. (2) O adaptador de gin (`adapters/gin`, gin v1.12.0, PRJ-06 §2) registra `path` e `path/*any`, e o de echo registra `path` e `path/*`, para todos os métodos (R5). O prefixo público de um grupo de gin é o `BasePath()` do grupo mais `path`, descoberto por asserção de tipo, porque `gin.IRouter` não expõe `BasePath` (conferido com `go doc`); o engine tem base `/`. Em echo, `Mount` recebe `*echo.Echo`, e grupo de echo (`*echo.Group`) não entra na assinatura de RFC-0009 §4.1: o prefixo com mais de um segmento é o caminho dado. (3) A rota do prefixo sem barra depende de `path` ser registrado à parte do curinga: sem ela, o gin responde `301` e o echo `404`, e o teste `TestMountPage` de cada adaptador falha (prova negativa feita). (4) Desvio da tarefa, pendente de decisão do orquestrador ou do owner: a tarefa pedia o `replace` do módulo raiz só no `go.work`, mas os satélites seguem o padrão do repositório, em que `examples/*` e `tests/live` usam `replace github.com/fsvxavier/gopherscope => ../..` no `go.mod`, e `go mod tidy` não fecha sem ele (ele ignora o `go.work`). Um `go.work` na raiz quebraria os demais módulos. A RFC-0016 §3 trata do `go.mod` do exemplo, que faz `replace` do satélite; não trata do `go.mod` do próprio satélite.

- **2026-11-27 — BE-F2-007 rodada 2: echo v4 decidido pelo owner (adaptadores para v4 e v5).** (1) Decisão do owner (PRJ-06 §4): adaptador para echo v4 **e** v5. A entrada de rodada 1 acima, que deixou a v4 fora, fica superada por esta. O adaptador de echo v4 é `adapters/echov4` (`github.com/labstack/echo/v4` v4.16.6, a última versão estável no proxy em 2026-11-27), pacote `gsechov4`, com `Mount(e *echo.Echo, path string, s *gopherscope.Scope)` e os mesmos testes T6 e T7 do `adapters/echo`, com cobertura de 100%. O nome do pacote difere do de v5 (`gsecho`) para que os dois possam ser importados no mesmo programa. (2) Exemplo `examples/echov4` na forma de RFC-0016 §3 (`output/` gravado com `make examples-record EXAMPLE=echov4`), e a matriz do job `satellites` do CI recebe `adapters/echov4` e `examples/echov4`. (3) Correção do achado M1 da revisão (PR #50): a exclusão de `examples/` e `adapters/` do depguard `root` não pode isentar `tools/examples`, que é pacote do módulo raiz. Fica a regra `root` para os módulos da raiz e uma regra `root-tools-examples`, com a mesma lista de permissões, para `**/tools/examples/**`; os satélites de `adapters/` ganham `.golangci.yml` próprio, sem a regra `root`. Motivo: a exclusão larga isentava `tools/examples` do depguard da raiz; a config própria do satélite segue o precedente de `tests/live/.golangci.yml`. Prova: com um import de `golang.org/x/exp/slices` plantado em `tools/examples`, o lint da raiz passava antes e falha depois com `not allowed from list 'root-tools-examples'`; a saída do lint dos exemplos não mudou.

- **2026-11-27 — BE-F2-009 rodada 1 (revisão do PR #53): adaptadores de fiber v3, fiber v2 e fasthttp; recusa de origem sem log.** (1) `adapters/fiber` (`gsfiber`, fiber v3 v3.7.0), `adapters/fiberv2` (`gsfiberv2`, fiber v2 v2.52.16) e `adapters/fasthttp` (`gsfasthttp`, fasthttp v1.79.0) seguem R5: registram `path` e `path/*` para todos os métodos (fiber) ou comparam `ctx.Path()` com o prefixo (fasthttp). O prefixo público de um grupo de fiber é `Group.Prefix + path`, lido por asserção de tipo em `*fiber.Group` (o campo guarda o prefixo completo, também em grupos aninhados: conferido com `/a` + `/b` + `/gs`); em `*fiber.App` vale só `path`. `fasthttp.Handler` fora do prefixo responde `ctx.NotFound()` (404 do fasthttp, sem o JSON da API), e quem compõe decide o resto. (2) **Furo do acervo (registrado, não corrigido aqui):** a tarefa pede que a recusa de origem (403 `unauthorized`, `cross-origin request refused`, R7) registre `gopherscope.denied` com `remote`, mas RFC-0012 §8 lista só `unauthorized` (autorizador), `rate_limited` e `busy` como motivos, e RFC-0009 §5 R7 e §8 não mandam registrar a recusa de origem. `httpapi/handler.go` `checkOrigin` responde 403 sem log, e o núcleo não está em `Arquivos:` da BE-F2-009. `TestOriginThroughAdaptor` confere só o 403; o log com `remote` é provado em `TestRemoteThroughAdaptor`, pela recusa do autorizador (`httpapi/auth.go`). Decisão pendente do owner: registrar a recusa de origem em RFC-0012 §8 (motivo e nível) e implementar em `checkOrigin` numa tarefa própria. (3) `fasthttpadaptor.NewFastHTTPHandler` (v1.79.0) guarda o corpo da requisição (`ctx.PostBody()`) e a resposta inteiros em memória; o corpo da requisição já é limitado por `http.MaxBytesReader` do núcleo e por `fasthttp.Server.MaxRequestBodySize`, e a resposta, pelos limites do store. O desenho não depende de fluxo (PRJ-06 §3 item 4); o godoc do pacote avisa.

- **2026-11-27 — achado M1 da revisão do PR #54: montagem e prefixo público separados (correção fora da fila, defeito herdado da BE-F2-006).** (1) Com `Scope.HandlerAt` (ou `Prefixed`), a montagem corta o caminho e não é o prefixo dos links. Antes, `enter` copiava a montagem para `Config.BasePath`, e `basePath` a devolvia antes de olhar `X-Forwarded-Prefix`: com `WithTrustProxy` e o cabeçalho `/svc/gs`, o `Location` saía em `/internal/gs/…`. Agora a montagem é argumento próprio de `basePath`, na terceira posição de R3. (2) Ordem final: `Config.BasePath` (explícito); `X-Forwarded-Prefix`, só com `WithTrustProxy`, validado como antes (controle e espaço recusados, achado A1 do PR #48: cabeçalho inválido é ignorado e registrado como `httpapi.prefix.ignored`); a montagem; a diferença de caminho. O corte do caminho continua pela montagem. (3) Testes de regressão: `TestMountHeaderWins` (montagem + confiança + cabeçalho → cabeçalho), `TestMountIgnoresForgedHeader` (sem confiança → montagem), `TestExplicitBasePathBeatsMount` (`Config.BasePath` vence a montagem), `TestMountInvalidHeaderIgnored`, e o caso `proxy-prefixed` de `TestMounts`, que segue o formulário pelo proxy. Os testes diretos de `basePath` passam montagem vazia; nenhum deles afirmava a ordem antiga. (4) Não muda: a barra final (§10.1, 2026-11-27 BE-F2-006, item 3) continua em `montagem + "/"`. Atrás de um proxy que reescreve a montagem, esse `308` aponta para o caminho interno; é furo conhecido, sem bloqueio.

- **2026-11-27 — fix/redirect-prefix: 308 da barra final usa o prefixo público (achado B1 da revisão do PR #57; correção fora da fila, decisão do owner de 2026-11-27).** (1) `(*api).enter` respondia `308` de `montagem` para `montagem + "/"`, ignorando `X-Forwarded-Prefix`: atrás de proxy com `WithTrustProxy`, o `Location` saía em `/<montagem>/` (caminho interno). Agora o alvo é `basePath(r, cfg, montagem, caminho) + "/"`, com a mesma ordem de R3: `Config.BasePath`; `X-Forwarded-Prefix` só com `WithTrustProxy`; montagem. (2) Segurança: o alvo sai só de `cleanPrefix` (ou da montagem, já limpa por `Prefixed`/`Config.BasePath`); cabeçalho inválido é ignorado e registrado como `httpapi.prefix.ignored`, uma vez, e o `308` cai na montagem. Sem open redirect. A query é preservada. (3) Testes: `TestMountRedirectUsesPublicPrefix` (XFP confiável → `/svc/gs/?q=1`), `TestMountRedirectIgnoresForgedHeader` (sem confiança → `/internal/gs/`), `TestMountRedirectInvalidHeader` (`//evil.example` e `/\t/evil.example` → montagem e um registro de log), `TestMountRedirectExplicitBasePath` (`Config.BasePath` vence → `/x/`). (4) Atualiza o item (3) de BE-F2-006 e o item (4) de M1: a barra final não fica mais em `montagem + "/"`; o furo registrado em M1 está fechado por esta revisão. §5 R3 não descreve o `308`; a regra de alvo está aqui.

- **2026-11-29 — BE-F4-001: rotas de comparação e o código `invalid_compare`.** (1) `GET /sessions/{id}/report?compare={b}` e `GET /sessions/{id}/report.json?compare={b}` comparam a sessão `{id}` (cabeça) com a sessão `{b}` (referência, `Compare` de RFC-0010 §5 R8). Com `compare` ausente, a resposta não muda. (2) `POST /sessions/{id}/compare`: corpo `application/json` de até 8 MiB com um `Report` exportado (validado por `report.Decode`: `schema_version` e `Validate`); resposta 200 com a página comparada; autorização e verificação de origem como toda rota (§5 R7). (3) Respostas de comparação: 400 `invalid_compare` quando `{b}` é a própria sessão ou o corpo não é relatório válido; 413 `invalid_compare` acima de 8 MiB; 404 `not_found` para `{b}` inexistente ou sem relatório; 409 `not_ready` enquanto `{b}` roda. (4) `invalid_compare` não está em §6 e entra aqui como código de comparação (400 e 413). (5) `compare` só vale na página e em `report.json`; `csv`, `docx` e `pdf` o ignoram, sem marca. (6) Revisão (PR #72): o relatório enviado tem no máximo 2000 problemas (listados e silenciados), acima disso 400 `invalid_compare`; sem o teto, 8 MiB de problemas mínimos alocavam cerca de 700 MB e devolviam uma página de 12 MB. (7) Motivo: a tarefa BE-F4-001 pede a rota de envio, e a especificação diz só "aceita também JSON exportado como referência".
