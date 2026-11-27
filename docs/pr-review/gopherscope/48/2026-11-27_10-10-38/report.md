# Code Review — PR #48

**PR:** [BE-F2-006: prefixo, WithTrustProxy, examples/nethttp e examples/chi](https://github.com/fsvxavier/gopherscope/pull/48)
**Merge:** `feat/BE-F2-006` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 10:10:38

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 3       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **5**.

---

## 🟠 Alto (1)

### [A1] Prefixo aceita TAB, espaço e caracteres de controle: X-Forwarded-Prefix vira open redirect no Location  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** Foco 1 (segurança do prefixo)
- **Área:** `httpapi/basepath.go:20 (cleanPrefix)`

**📋 Descrição**

cleanPrefix recusava '?', '#', '\\', ':' e segmentos vazios, '.' e '..', mas aceitava '\t', '\n', espaço e NUL dentro de um segmento. Com WithTrustProxy, X-Forwarded-Prefix: '/<TAB>/evil.example' passava e o Location do 202/303 saia como '/<TAB>/evil.example/sessions/<id>'. Navegadores removem TAB e LF de URLs, então o destino vira '//evil.example/sessions/<id>' (protocolo relativo, outro host). O mesmo vale para Config.BasePath, mas ali a origem é o programador.

**💥 Impacto**

Open redirect (e Location controlado por quem fala com o proxy) em qualquer implantação com WithTrustProxy cujo proxy repassa o cabeçalho do cliente.

**🔁 Como reproduzir**

POST /sessions em New(svc, Config{TrustProxy:true,...}) com cabeçalho X-Forwarded-Prefix: '/\t/evil.example'; ler Location.

**✅ Exemplo de correção**

```
if strings.ContainsAny(p, "?#\\:") || strings.IndexFunc(p, func(r rune) bool { return r <= ' ' || r == 0x7f }) >= 0 { return "", errBadPrefix }
```

**🧪 Testes de regressão**

TestCleanPrefix (casos TAB, LF, espaço, NUL, DEL) e TestForwardedPrefixInLocation (ponta a ponta: com e sem TrustProxy, valores maliciosos nunca viram Location absoluto). O segundo falha sem a correção (verificado com git stash).

**🔎 Validação**

Reproduzido com sonda antes da correção (cleanPrefix('/\t/evil.com') devolvia nil). CORRIGIDO no commit 5764c4f desta revisão.

---

## 🟡 Médio (1)

### [M1] Flake pré-existente: problem-mem-leak TestFixedClean falha sob carga  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** Foco 7
- **Área:** `examples/problem-mem-leak/example_test.go:40`

**📋 Descrição**

make examples falhou uma vez em problem-mem-leak (-fixed reporta mem.leak com confiança baixa); com -race -count=1 isolado falhou 1 de 3 execuções (ok, ok, FAIL). O PR não toca esse exemplo: o defeito já existe em develop.

**💥 Impacto**

Quebra intermitente de make examples e do CI; mascara regressões reais.

**🔁 Como reproduzir**

cd examples/problem-mem-leak && go test -race -count=1 . (repetir até 5 vezes).

**✅ Exemplo de correção**

```
Fora do escopo do PR: estabilizar a versão corrigida (runtime.GC antes do snapshot, ou aceitar baixa confiança como não-achado) em tarefa própria.
```

**🧪 Testes de regressão**

go test -race -count=20 no exemplo.

**🔎 Validação**

Reproduzido nesta revisão (2 falhas em 4 execuções, uma delas dentro de make examples).

---

## 🔵 Baixo (3)

### [B1] RFC-0009 §10.1 diz que o ServeMux responde 301 à barra final; responde 307  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco 2 (registro da mudança de contrato)
- **Área:** `Arch/RFC/RFC-0009-handler-http-e-adaptadores.md:115 · examples/nethttp/main.go:52`

**📋 Descrição**

O registro afirmava que o próprio Go responde 301 antes do handler; net/http (Go 1.27.4, server.go RedirectHandler(..., StatusTemporaryRedirect)) e curl no exemplo nethttp mostram 307 com a query preservada. O comentário do exemplo dizia que HandlerAt responde o prefixo nu, mas no nethttp quem responde é o mux (no chi é HandlerAt, 308 com Cache-Control: no-store).

**💥 Impacto**

Documentação errada sobre o contrato; sem efeito em runtime.

**🔁 Como reproduzir**

curl -i http://127.0.0.1:<porta>/debug/gopherscope?x=1 no exemplo nethttp.

**✅ Exemplo de correção**

```
Texto do RFC: o próprio ServeMux responde 307. Comentário do exemplo: the ServeMux itself redirects the bare prefix to the slash (307).
```

**🧪 Testes de regressão**

Não aplicável (texto); TestTrailingSlash já cobre o 308 do handler.

**🔎 Validação**

CORRIGIDO no commit 5764c4f. check_ids.py verde.

---

### [B2] Exemplos sem teste de 403 fora do loopback e sem teste de SIGINT para Close  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Foco 5 (interface R3)
- **Área:** `examples/nethttp/example_test.go · examples/chi/example_test.go`

**📋 Descrição**

httptest.NewServer conecta de 127.0.0.1, então TestToken não exercita o ramo 'sem token e fora de 127.0.0.1'; nenhum teste envia SIGINT. O comportamento está correto (verificado à mão), mas sem prova automática.

**💥 Impacto**

Regressão do authorizer ou do shutdown passaria despercebida.

**🔁 Como reproduzir**

Não é defeito; lacuna de teste.

**✅ Exemplo de correção**

```
Chamar authorizer('') com um *http.Request de RemoteAddr '10.0.0.1:1234' e esperar erro; teste de processo que envia SIGINT ao binário e espera saída 0.
```

**🧪 Testes de regressão**

Os dois testes acima.

**🔎 Validação**

Manual: bind 0.0.0.0:18089, curl pelo IP não loopback sem token = 403, loopback = 200, com token = 200, token errado = 403; SIGINT encerra o processo.

---

### [B3] Comparação do bearer token no exemplo não é de tempo constante  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Foco 5
- **Área:** `examples/nethttp/main.go:38 · examples/chi/main.go (authorizer)`

**📋 Descrição**

r.Header.Get("Authorization") != "Bearer "+token usa comparação comum. Em exemplo copiado por júnior, a boa prática é subtle.ConstantTimeCompare.

**💥 Impacto**

Baixo: ataque de tempo remoto é impraticável aqui, mas o exemplo é modelo de cópia.

**🔁 Como reproduzir**

Leitura de código.

**✅ Exemplo de correção**

```
subtle.ConstantTimeCompare([]byte(got), []byte("Bearer "+token)) != 1
```

**🧪 Testes de regressão**

TestToken já cobre token certo e ausente.

**🔎 Validação**

Leitura de código; não corrigido (decisão de didática do owner).

---


## ❌ Descartados (falsos-positivos)

### [D1] Flake de collector/snapshot_test.go:141

- **Área:** `collector/snapshot_test.go:141`

**Motivo:** Não reproduzido: 6 execuções paralelas de go test -race -count=1 ./collector, todas ok. Fica declarado como não reproduzido.

---

### [D2] Location prefixado em 202/303 sem registro

- **Área:** `Arch/RFC/RFC-0009 §10.1`

**Motivo:** Registrado em RFC-0009 §10.1 (2026-11-27, itens 1 a 5) e RFC-0001 §10.1; testado em TestLocationHeader, TestMounts e TestForwardedPrefixInLocation.

---

### [D3] Dois prefixos criam dois runners/stores

- **Área:** `gopherscope.go HandlerAt`

**Motivo:** HandlerAt devolve httpapi.Prefixed(s.api, basePath): o mesmo api (um runner e um store por Scope); Prefixed só coloca o prefixo no contexto.

---

### [D4] /gsx casa com /gs

- **Área:** `httpapi/basepath.go enter`

**Motivo:** enter usa CutPrefix(mount+"/"); TestPrefixedMatchesWholeSegment dá 404 e curl em /debug/gopherscopex/ deu 404.

---


---

## Veredito e verificação

**Veredito: aprovado com ressalvas.** O achado A1 (open redirect por TAB no prefixo) foi corrigido na própria revisão (commit 5764c4f, com teste ponta a ponta que falha sem a correção). Restam B2, B3 (baixos) e M1 (flake pré-existente de `problem-mem-leak`, fora do escopo do PR).

| Verificação | Resultado |
|---|---|
| make build, test, lint, archtest, doc-check, acervo-check, coverage-check, integration | todos com exit 0 |
| `GOFLAGS=-count=1 make examples` | falhou 1 vez em `problem-mem-leak` TestFixedClean (flake pré-existente, M1); chi e nethttp passaram |
| `bash tools/checktree.sh`, `go vet ./...`, `gofmt -l .` | limpos |
| `go mod tidy && go mod verify` (raiz, examples/nethttp, examples/chi) | sem diff, "all modules verified"; chi v5.5.0 resolvido |
| `output/` em `go test` | sem alteração (`git status` limpo após os testes) |
| Caminho absoluto nos exemplos | nenhum |
| Interface R3 (manual) | `listening on` na 1a linha; 403 sem token fora do loopback; 200 com token; SIGINT encerra; 308 com R6 no chi, 307 do ServeMux no nethttp; `/debug/gopherscopex/` = 404 |
| README `Integrate in 3 steps` / `Read the report` | conferidos contra ADR-0024 (PR #47, `Arch/ADR/backend/ADR-0024-...`); valores citados (core_fraction 0,995, limiar 0,9, `main.Spin` linha 29, textos de title e fix) batem com `examples/problem-cpu-busy-loop/output/report.json` |
| 'Read the report' com o relatório de outro exemplo | aceitável para júnior: o texto diz que este exemplo não planta problema, aponta o caminho do relatório real e o bloco `verify` confere o código `cpu.busy_loop`; risco só se o outro exemplo for regravado (o `verify` falha e avisa) |
| Documentação do código (AGENTS §7) | cabeçalhos, godoc de `Prefixed`, `WithTrustProxy`, `HandlerAt` e `Config.TrustProxy` presentes; `make doc-check` verde |

**Sem conferência:** CI remoto (ignorado por pedido); o fluxo de sub-agentes de `/code-review` não foi disparado, a revisão foi feita por leitura do diff e execução dos comandos acima; flake de `collector/snapshot_test.go:141` não reproduzido (D1).
