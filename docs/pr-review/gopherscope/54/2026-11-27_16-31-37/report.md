# Code Review — PR #54

**PR:** [BE-F2-011: exemplo de autorização por token e prefixo atrás de proxy](https://github.com/fsvxavier/gopherscope/pull/54)
**Merge:** `feat/BE-F2-011` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 16:31:37

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 2 | —                             |

Total de achados confirmados: **4**.

---

## 🟡 Médio (1)

### [M1] HandlerAt com WithTrustProxy ignora X-Forwarded-Prefix (Location sai com o prefixo interno)  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Furo 1 do implementador; reproduzido
- **Área:** `httpapi/basepath.go:91-118 · httpapi/basepath.go:43-46 · gopherscope.go:200-206`

**📋 Descrição**

Prefixed grava o ponto de montagem em mountKey; enter() copia-o para cfg.BasePath e chama basePath(), que devolve Config.BasePath antes de olhar X-Forwarded-Prefix. O ponto de montagem (onde o handler retira o prefixo do caminho) e o prefixo público (o que os links carregam) são tratados como um só. Atrás de um proxy que reescreve /svc/gs para /internal/gs, HandlerAt('/internal/gs') + WithTrustProxy produz Location '/internal/gs/sessions/<id>/report' em vez de '/svc/gs/...'. A ordem do RFC-0009 §5 R3 (BasePath, depois cabeçalho) e o teste httpapi/basepath_test.go:38 estão sendo cumpridos à letra; o defeito é que HandlerAt injeta o mount como se fosse BasePath explícito, e o texto de R3 ('os adaptadores passam o path de montagem como BasePath') não distingue os dois casos. WithTrustProxy fica morta com HandlerAt.

**💥 Impacto**

Quem monta com HandlerAt atrás de proxy com reescrita de prefixo (o caso de RFC-0016 §7) recebe redirecionamentos para um caminho que o proxy não publica. O exemplo auth-prefix contorna com http.StripPrefix + Handler(), o que o torna menos fiel ao uso recomendado (HandlerAt). Os links relativos da página não são afetados.

**🔁 Como reproduzir**

Teste temporário no módulo raiz: s,_ := New(WithInsecureNoAuth(), WithTrustProxy()); POST /internal/gs/sessions em s.HandlerAt('/internal/gs') com X-Forwarded-Prefix: /svc/gs, Accept text/html. Saída medida: status=303 Location="/internal/gs/sessions/cd7187ec6bcf81128ccca037e64bb9c8/report".

**✅ Exemplo de correção**

```
Correção mínima (fora desta PR, em tarefa/PR própria sobre httpapi): em enter(), separar mount de BasePath explícito. Trocar `cfg.BasePath = mount; prefix := basePath(r, cfg, r.URL.Path)` por: `prefix := basePath(r, a.cfg, r.URL.Path)` (BasePath explícito e cabeçalho confiável vencem) e, se prefix == "" e mount != "", `prefix = mount`. Assim a ordem fica: Config.BasePath, X-Forwarded-Prefix com TrustProxy, mount de HandlerAt, diferença de caminho. Registrar em RFC-0009 §10.1 e acrescentar a R3 que o mount de HandlerAt é o último recurso.
```

**🧪 Testes de regressão**

httpapi: HandlerAt + TrustProxy + cabeçalho => Location com o prefixo do cabeçalho; HandlerAt sem TrustProxy => Location com o mount (comportamento atual preservado); Config.BasePath explícito + cabeçalho => BasePath (basepath_test.go:38 continua verde). Raiz: variante de TestTrustProxyOption com HandlerAt.

**🔎 Validação**

Reproduzido empiricamente (saída acima). Depois da correção o exemplo pode voltar a HandlerAt('/internal/gs'), removendo http.StripPrefix de main.go:77-80 e o parágrafo da linha 12 do README. Não corrigido nesta PR, por instrução.

---

## 🔵 Baixo (3)

### [B1] README e RFC-0016 §7 não registravam o comportamento medido sem WithTrustProxy, o código 403 e a pendência de R6  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Furos 2, 3 e 4
- **Área:** `Arch/RFC/RFC-0016-exemplos-de-uso.md:§10.1 · examples/auth-prefix/README.md:10`

**📋 Descrição**

(2) Sem WithTrustProxy o Location sai relativo e resolve a partir da página; §7 não diz que quebraria, e o README descreve o medido. (3) O texto da tarefa fala em 'forbidden'; o httpapi usa 'unauthorized' (httpapi/auth.go:19, errors.go:12), e README e TestForbiddenWithoutToken (example_test.go:89) usam 'unauthorized'. (4) exampletest.RunReadme não exporta GS_ADDR/GS_TOKEN (RFC-0016 R6), pendência desde a BE-F2-006.

**💥 Impacto**

Divergência silenciosa entre tarefa, RFC e código; sem efeito funcional.

**🔁 Como reproduzir**

Ler RFC-0016 §7 e §10.1 antes da rodada.

**✅ Exemplo de correção**

```
Aplicado nesta rodada: entrada em RFC-0016 §10.1 registrando os três pontos e o reforço de serve (item 5).
```

**🧪 Testes de regressão**

python3 Arch/_tools/check_ids.py Arch continua verde (63 IDs).

**🔎 Validação**

Conferido contra httpapi/auth.go e errors.go; make acervo-check verde.

---

### [B2] Teste do exemplo leva ~22 s sob -race, a 8 s do -timeout 30s  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** QA
- **Área:** `examples/auth-prefix/example_test.go`

**📋 Descrição**

go test -race -timeout 30s -count=1 em examples/auth-prefix mediu 22,7 s (o host rodava make examples em paralelo); make examples mediu 21,6 s para o pacote. Os outros exemplos ficam em ~18 s, então o padrão é do conjunto, mas a margem é pequena.

**💥 Impacto**

Possível timeout intermitente em CI lento.

**🔁 Como reproduzir**

cd examples/auth-prefix && go test -race -timeout 30s -count=1 ./... em máquina carregada.

**✅ Exemplo de correção**

```
Reduzir janelas das sessões dos testes (window=1s) ou compartilhar o stack entre TestLinksBehindProxy e TestReportInvariants.
```

**🧪 Testes de regressão**

Não se aplica.

**🔎 Validação**

Medição acima; não reprovado porque passa e o padrão é do conjunto de exemplos.

---

### [B3] Sem -token, o autorizador não protege sozinho: vale por causa do guard de serve  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Furo 5
- **Área:** `examples/auth-prefix/main.go:45-58 · main.go:254-257`

**📋 Descrição**

Atrás do proxy, o RemoteAddr visto pelo autorizador é sempre o do próprio proxy (127.0.0.1), então a checagem de loopback do autorizador sem token é verdadeira para qualquer cliente do proxy. A garantia real de 'só loopback' é o bind do proxy, imposto por serve (recusa -addr não loopback sem -token) e por recordSession (127.0.0.1:0). O reforço é correto e necessário; o comentário de authorizer sugere que o autorizador faz a restrição.

**💥 Impacto**

Quem copiar o authorizer sem o guard de serve abre o endpoint a qualquer cliente do proxy.

**🔁 Como reproduzir**

Subir o proxy em 0.0.0.0 sem -token: o autorizador aceita (RemoteAddr 127.0.0.1); só o guard de serve impede.

**✅ Exemplo de correção**

```
Ajustar o comentário de authorizer e do README para dizer que, sem token, a restrição é o bind em loopback imposto por serve.
```

**🧪 Testes de regressão**

TestNoTokenNeedsLoopback (example_test.go:99) já cobre o guard.

**🔎 Validação**

Leitura de main.go:45-58, 84-97, 254-257. Aceito o reforço como além do RFC.

---


## ❌ Descartados (falsos-positivos)

### [D1] Token vaza em output/ ou log

- **Área:** `examples/auth-prefix/output/*`

**Motivo:** Refutado: TestTokenNotLeaked (T5) confere stdout e output/; commands.txt usa tok gerado por /dev/urandom e não o imprime; main.go não registra o token; -record gera token aleatório (randomToken, 128 bits).

---

### [D2] WithTrustProxy no handler exposto direto

- **Área:** `examples/auth-prefix/main.go:61-80`

**Motivo:** Refutado como defeito: o backend escuta só em 127.0.0.1:0 e é alcançado pelo proxy, que usa Header.Set e substitui o valor do cliente; TestWithoutTrustProxy cobre o handler sem a opção. Um processo local pode forjar o cabeçalho na porta interna, o que afeta só o prefixo de links, e exige o token.

---


## Verificação, documentação e veredito (AGENTS.md §5)

- **Revisado:** PR #54, branch `feat/BE-F2-011` (com `develop` mergeado), tarefa BE-F2-011, contra o Foco de revisão e os Critérios de aceite, RFC-0016 §3, §7, §10.1, RFC-0009 §5 R3, RFC-0001 §10.1 e ADR-0024.
- **Comandos:** `make build test lint archtest doc-check acervo-check coverage-check rbcheck tidy-check` saiu 0 (cobertura 99,3%, limiar 98%; rbcheck 22 códigos, 22 guias); `GOFLAGS=-count=1 make examples` saiu 0; no módulo `examples/auth-prefix`: `go test -race -timeout 30s -count=1 ./...` ok (22,7 s), `golangci-lint run ./...` 0 issues, `go vet`, `gofmt -l`, `go mod tidy -diff` limpos.
- **Documentação do código (§7):** cabeçalho de arquivo e godoc presentes em `main.go` e `example_test.go`; `make doc-check` verde.
- **Foco de revisão:** autorizador aberto sem token: coberto por `TestForbiddenWithoutToken` e `TestNoTokenNeedsLoopback`; token em `output/` ou log: `TestTokenNotLeaked` e leitura de `main.go` (sem log do token); links quebrados atrás do proxy: `TestLinksBehindProxy`; `WithTrustProxy` só no backend atrás do proxy, que usa `Header.Set`.
- **Alterações desta rodada:** entrada em RFC-0016 §10.1 (itens B1 e reforço de `serve`).
- **Veredito: aprovado com ressalvas.** M1 é defeito de design em `httpapi` (BE-F2-006), a corrigir em tarefa própria; B1 tratado; B2 e B3 registrados.
