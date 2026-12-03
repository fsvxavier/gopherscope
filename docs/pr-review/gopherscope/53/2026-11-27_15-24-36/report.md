# Code Review — PR #53

**PR:** [BE-F2-009: adaptadores de fiber v3, fiber v2 e fasthttp](https://github.com/fsvxavier/gopherscope/pull/53)
**Merge:** `feat/BE-F2-009` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 15:24:36

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 4       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **5**.

---

## 🟡 Médio (1)

### [M1] Recusa de origem (403) não registra gopherscope.denied; a tarefa pedia log com remote  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco de revisão: r.Host e r.RemoteAddr vazios; critério de TestOriginThroughAdaptor
- **Área:** `httpapi/handler.go:99-107 · adapters/fiber/fiber_test.go:300-311 · Arch/Plano/Backend/Tarefas/F2/BE-F2-009.md:41`

**📋 Descrição**

checkOrigin responde 403 unauthorized sem chamar o logger. A tarefa pede que TestOriginThroughAdaptor confira o log gopherscope.denied com remote não vazio. O implementador dividiu o teste: TestOriginThroughAdaptor confere só o 403 e TestRemoteThroughAdaptor prova o log pela recusa do autorizador (httpapi/auth.go:25), que loga. É furo do acervo: RFC-0012 §8 lista só unauthorized (autorizador), rate_limited e busy como motivos, e RFC-0009 §5 R7 e §8 não mandam registrar a recusa de origem. O núcleo (httpapi) não está em Arquivos: da tarefa.

**💥 Impacto**

Uma tentativa de requisição forjada entre sites passa sem rastro no log; o adaptador não tem como corrigir isso. O objetivo do foco de revisão (RemoteAddr e Host chegam ao handler pelo conversor) fica provado por TestRemoteThroughAdaptor nas três versões.

**🔁 Como reproduzir**

POST /debug/gs/sessions com Sec-Fetch-Site: cross-site num Scope com logger JSON: resposta 403 e nenhuma linha gopherscope.denied.

**✅ Exemplo de correção**

```
Registrar em RFC-0012 §8 o motivo (por exemplo unauthorized com origin=cross-site) e o nível, e em httpapi/handler.go: cfg.Logger.Warn("gopherscope.denied", "reason", codeUnauthorized, "remote", r.RemoteAddr) antes de writeError, em tarefa própria. Nesta rodada: entrada em RFC-0009 §10.1 (feita) sem mudar o núcleo.
```

**🧪 Testes de regressão**

Em httpapi: TestOriginRefusalLogged com POST cross-site e logger em buffer, conferindo msg gopherscope.denied e remote não vazio.

**🔎 Validação**

Leitura de httpapi/handler.go:99-107 e httpapi/auth.go:19-27, grep de gopherscope.denied em Arch (RFC-0012 §8 linha 85 e nota de 2026-11-27). Registrado em RFC-0009 §10.1.

---

## 🔵 Baixo (4)

### [B1] fasthttp: corpo de requisição e de resposta ficam inteiros em memória; godoc e README não avisavam  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Ponto 3 do pedido; PRJ-06 §3 item 4
- **Área:** `adapters/fasthttp/fasthttp.go:25 · adapters/fasthttp/doc.go`

**📋 Descrição**

fasthttpadaptor v1.79.0 faz ctx.PostBody() antes de chamar o handler (adaptor.go, comentário de NewFastHTTPHandler) e, sem Flush nem Hijack, guarda a resposta em w.responseBody (modo modeDone) e a entrega com SetBody. Só vira fluxo com trailers ou Flush; nenhuma rota do GopherScope usa isso. O desenho já aceita isso (PRJ-06 §3 item 4; TestNoStreamingNeeded).

**💥 Impacto**

Download de perfil grande custa o tamanho dele em memória enquanto a resposta sai. A requisição é limitada por http.MaxBytesReader (httpapi/routes.go:392) e por fasthttp.Server.MaxRequestBodySize (padrão do fasthttp); a resposta, pelo limite do store. Risco baixo.

**🔁 Como reproduzir**

Servir o Scope com gsfasthttp.Handler, guardar um perfil grande no store e baixar: o corpo inteiro é materializado antes do envio.

**✅ Exemplo de correção**

```
Parágrafo no doc.go do pacote avisando do buffer e dos limites. Aplicado nesta rodada.
```

**🧪 Testes de regressão**

Nenhum: é documentação; make doc-check e golangci-lint cobrem a forma.

**🔎 Validação**

Leitura de fasthttpadaptor/adaptor.go (v1.79.0): linhas 33-34, 105-170, 553; httpapi/routes.go:392.

---

### [B2] Grupo aninhado de fiber não tinha teste de prefixo  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Ponto 4 do pedido (Group.Prefix por asserção de tipo)
- **Área:** `adapters/fiber/fiber_test.go:221 · adapters/fiberv2/fiber_test.go:221`

**📋 Descrição**

A asserção r.(*fiber.Group) com g.Prefix + path está correta (go doc: Group.Prefix guarda o prefixo completo; Router.All(path string, handler any, handlers ...any) na v3 e All(path string, handlers ...Handler) na v2). Só o grupo simples estava testado; o aninhado (app.Group("/a").Group("/b")) funciona (conferido por teste descartável), mas sem teste uma mudança de versão do fiber que deixe de acumular o prefixo passaria.

**💥 Impacto**

Regressão silenciosa de links sob grupo aninhado numa atualização do fiber.

**🔁 Como reproduzir**

Atualizar o fiber para uma versão em que Group.Prefix guarde só o último segmento: o teste do grupo simples continua verde.

**✅ Exemplo de correção**

```
Caso nested group em TestMountPrefix das duas versões: Mount(app.Group("/a").Group("/b"), "/gs", s) com prefixo esperado /a/b/gs. Aplicado nesta rodada.
```

**🧪 Testes de regressão**

TestMountPrefix/nested_group nos dois módulos.

**🔎 Validação**

go test -race -run TestMountPrefix -v: app, group e nested_group passam em fiber e fiberv2.

---

### [B3] examples/healthy é instável: conc.channel_block no select do ticker (pré-existente, fora do PR)  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Ponto 6 do pedido
- **Área:** `examples/healthy/main.go:37 · detector/conc/chanblock.go`

**📋 Descrição**

O serviço saudável espera num select de ticker de 1 ms durante toda a janela; o delay do perfil de block soma ~2,04e9 ns em janela de ~2,00e9 ns (wait_ratio 1,017 e 1,023) e passa do limiar chan_wait_ratio = 1, gerando 1 achado (Severity low). Em 10 execuções seriais do binário de teste, 8 passaram e 2 falharam. O healthy não é tocado por este PR; não foi corrigido, por pedido.

**💥 Impacto**

make examples e o CI podem falhar de forma intermitente em qualquer PR (cerca de 20% das execuções medidas, em WSL2). Os módulos novos não têm relação.

**🔁 Como reproduzir**

cd examples/healthy && go test -c -o /tmp/healthy.test . && for i in $(seq 1 10); do /tmp/healthy.test -test.count=1; done

**✅ Exemplo de correção**

```
Fora do escopo desta tarefa. Opções: o healthy esperar com time.Sleep em vez de select (o leaf de block deixa de ser chanrecv/selectgo), ou o detector excluir do wait_ratio a espera de ticker, em tarefa própria.
```

**🧪 Testes de regressão**

Rodar o teste do healthy em laço (-count=30) no CI de nightly.

**🔎 Validação**

2 de 10 execuções falharam com a saída do achado acima; make examples completo passou (exit 0) nesta rodada.

---

### [B4] Passo 5 da tarefa cita go.work, que não existe no repositório  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Conferência de Arquivos:
- **Área:** `Arch/Plano/Backend/Tarefas/F2/BE-F2-009.md:Passo 5`

**📋 Descrição**

O comando do passo manda git add go.work, mas o repositório usa replace ../.. em cada go.mod de satélite (igual a adapters/gin e echo). Diferenças de Arquivos: .golangci.yml por módulo (precedente de tests/live), go.sum, ci.yml e PRJ-12 V10 (a Lacuna da tarefa manda registrar).

**💥 Impacto**

Nenhum no código; ruído no texto da tarefa.

**🔁 Como reproduzir**

ls go.work: não existe.

**✅ Exemplo de correção**

```
Na linha de conclusão, registrar que não há go.work e que a ligação é por replace.
```

**🧪 Testes de regressão**

Nenhum.

**🔎 Validação**

grep replace adapters/*/go.mod.

---


## ❌ Descartados (falsos-positivos)

### [D1] Corpo binário truncado ou corrompido pelo conversor

- **Área:** `adapters/*/fiber_test.go:170`

**Motivo:** TestMountBinary compara sha256 do corpo com o Raw.Data (perfil gzip real) nas três versões, com servidor real; passa.

---

### [D2] Cabeçalhos de segurança perdidos na conversão

- **Área:** `adapters/*`

**Motivo:** TestMountHeaders confere Cache-Control: no-store e CSP; HEAD devolve 200 com Content-Length 5889 e 308 sem barra leva Location com o prefixo, também em grupo aninhado.

---

### [D3] Cobaia de fiber v2 sem RED observado

- **Área:** `adapters/fiberv2`

**Motivo:** Prova negativa feita: sem g.Prefix, TestMountPrefix falha nas duas versões de fiber; com s.Handler() no lugar de HandlerAt, falham TestMountPage, Post, Binary, Delete, Prefix e NoStreamingNeeded; no fasthttp, sem a checagem de prefixo falha TestFasthttpOutsidePrefix e com s.Handler() falham seis testes.

---

### [D4] Dependência de fiber ou fasthttp no módulo raiz

- **Área:** `go.mod`

**Motivo:** Os adaptadores são módulos satélites com replace; make archtest e tidy-check verdes.

---


---

## Veredito e verificações (AGENTS.md §5)

**Veredito: aprovado com ressalvas.** Tarefa BE-F2-009, branch `feat/BE-F2-009`, rodada 1. Ressalvas: M1 (furo do acervo, registrado em RFC-0009 §10.1, decisão do owner pendente) e B3 (flake pré-existente de `examples/healthy`, fora do PR).

Correções aplicadas pelo revisor nesta rodada: B1 (aviso de buffer em `adapters/fasthttp/doc.go`), B2 (caso `nested group` em `TestMountPrefix` de fiber e fiberv2), entrada de BE-F2-009 em `Arch/RFC/RFC-0009-handler-http-e-adaptadores.md` §10.1.

| Verificação | Resultado |
|---|---|
| `make build test lint archtest doc-check acervo-check coverage-check rbcheck tidy-check` | exit 0 em todos; cobertura da raiz 99,3% (limiar 98%) |
| `go test -race -timeout 30s -count=1 -cover ./...` em `adapters/fiber`, `adapters/fiberv2`, `adapters/fasthttp` | ok, 100,0% em cada |
| mesmo comando em `examples/fiber`, `examples/fiberv2`, `examples/fasthttp` | ok |
| `golangci-lint run ./...`, `go vet`, `gofmt -l`, `go mod verify`, `go mod tidy -diff` nos seis módulos | limpos |
| `GOFLAGS=-count=1 make examples` | exit 0 (healthy passou nesta rodada) |
| `examples/healthy` em laço de 10 execuções | 8 ok, 2 falhas (B3) |

Prova negativa (adaptadores quebrados temporariamente e restaurados): sem `Group.Prefix`, `TestMountPrefix` falha em fiber e fiberv2; com `s.Handler()` no lugar de `s.HandlerAt`, falham `TestMountPage`, `TestMountPost`, `TestMountBinary`, `TestMountDelete`, `TestMountPrefix` e `TestNoStreamingNeeded`; no fasthttp, sem a checagem de prefixo falha `TestFasthttpOutsidePrefix`.

Assinaturas conferidas com `go doc` nas versões fixadas (fiber v3.7.0, fiber v2.52.16, fasthttp v1.79.0): `adaptor.HTTPHandler(h http.Handler) fiber.Handler`; `Router.All` (v3: `handler any, handlers ...any`; v2: `handlers ...Handler`); `Group.Prefix` (campo); `fasthttpadaptor.NewFastHTTPHandler`. Código do `fasthttpadaptor` lido para o comportamento de buffer.

Documentação do código (§7): `doc.go` e cabeçalho em todo arquivo novo; `make doc-check` ok. Skills: `/anti-hallucination` (`.claude/skills/anti-hallucination/SKILL.md`) e `/pr-review` (`.claude/skills/pr-review/SKILL.md`); `engenheiro-senior-golang` não usada.

Não conferido: execução do CI remoto; comportamento com Fiber `Prefork` ou com proxy; carga com perfil de dezenas de MB no fasthttp.
