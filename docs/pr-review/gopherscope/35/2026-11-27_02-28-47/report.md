# Code Review — PR #35

**PR:** [BE-F2-002: rotas da API de sessões e Scope.Handler](https://github.com/fsvxavier/gopherscope/pull/35)
**Merge:** `feat/BE-F2-002` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 02:28:47

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 5       | P3 — quando possível          |
| ❌ Descartados | 1 | —                             |

Total de achados confirmados: **7**.

---

## 🟠 Alto (1)

### [A1] POST /sessions concorrentes aceitam mais de uma sessão (TOCTOU em runner.Start)  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** concorrência / T3
- **Área:** `httpapi/runner.go:41-60 (antes da correção)`

**📋 Descrição**

runner.Start verificava busy() e só depois registrava o cancel em r.cancels, em seções críticas separadas. Com Config.Busy nil (padrão), o busy era run.running (len(cancels)>0). Duas requisições simultâneas passavam pela verificação antes de qualquer registro.

**💥 Impacto**

T3 (segundo POST durante a sessão => 409) deixa de valer sob concorrência: duas sessões de coleta no mesmo handler, violando a regra de uma sessão por processo. Com o Scope, a segunda cairia em collector.ErrBusy e viraria sessão failed com 202 já devolvido.

**🔁 Como reproduzir**

50 goroutines fazendo POST /sessions {"recipe":"cpu-high"} contra New(fakeSvc bloqueante, Config{}); contagem de 202 = 2 em 4 de 20 execuções com -race.

**✅ Exemplo de correção**

```
Start registra o id em r.cancels na mesma seção crítica da verificação: r.mu.Lock(); if len(r.cancels)>0 || (r.busy!=nil && r.busy()) {unlock; return ErrBusy}; r.cancels[id]=cancel; r.mu.Unlock(); r.store.Put(start). Aplicado no commit desta revisão; New deixa de definir run.running como Busy padrão.
```

**🧪 Testes de regressão**

TestConcurrentPostOneSession (httpapi/routes_test.go): 50 POSTs simultâneos, exatamente 1 x 202 e 49 x 409; roda com -race -count=10.

**🔎 Validação**

Reprodução empírica antes da correção (2 aceitos) e 0 falhas depois, -race -count=20.

---

## 🟡 Médio (1)

### [M1] Valor JSON adicional após o corpo era aceito em POST /sessions  ·  🟡 Médio · P2

- **Estado:** Confirmado
- **Origem:** limites de corpo / TestBadBody
- **Área:** `httpapi/routes.go:111`

**📋 Descrição**

json.Decoder.Decode lê só o primeiro valor; `{"recipe":"cpu-high"} {"x":1}` devolvia 202.

**💥 Impacto**

Entrada malformada aceita em silêncio, contra o foco 'window inválida aceita em silêncio' do roteiro.

**🔁 Como reproduzir**

POST /sessions com corpo `{"recipe":"cpu-high"} {"recipe":"full"}`.

**✅ Exemplo de correção**

```
if err := dec.Decode(&in); err != nil || dec.More() { ... 400 invalid_recipe }. Aplicado nesta revisão.
```

**🧪 Testes de regressão**

Caso 'trailing value' em TestCreateSession.

**🔎 Validação**

Probe empírico: 202 antes; 400 invalid_recipe depois.

---

## 🔵 Baixo (5)

### [B1] HandlerAt ignora basePath e Config.BasePath não é usado; TestHandlerAt exercita s.api, não HandlerAt  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Critérios de aceite / Passo 6
- **Área:** `gopherscope.go:105-115 · gopherscope_http_test.go:119`

**📋 Descrição**

Handler e HandlerAt continuam devolvendo 403 fixo e descartam basePath; a API só é alcançável por s.api (não exportado). O roteiro do Passo 6 previa HandlerAt com Config.BasePath == '/debug/gs'. BasePath só será consumido na página (R3, T4, BE-F2-004).

**💥 Impacto**

Divergência aceitável: ADR-0011 manda endpoint fechado por padrão e WithInsecureNoAuth não existe em options.go (RFC-0001 o lista na API das opções, a BE-F1-015 não o declarou; a BE-F2-003 afirma que ele 'já foi declarado': furo do acervo). A BE-F2-003 abre a porta trocando o corpo de HandlerAt por s.api(basePath) com Authorize no httpapi.New, sem retrabalho nas rotas; só o ExampleScope_Handler (Output: 403) e TestHandlerClosedByDefault precisarão mudar.

**🔁 Como reproduzir**

Ler gopherscope.go HandlerAt.

**✅ Exemplo de correção**

```
Na BE-F2-003: func (s *Scope) HandlerAt(p string) http.Handler { return s.api(p) } com authorize como primeiro middleware; declarar WithInsecureNoAuth e corrigir o texto da BE-F2-003.
```

**🧪 Testes de regressão**

TestHandlerClosedByDefault já fixa o 403 atual.

**🔎 Validação**

Leitura do código, grep de WithInsecureNoAuth (nenhum .go) e de BE-F2-003.md.

---

### [B2] Store e runner por prefixo; Busy do coletor só vale depois de Collect entrar  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Store e runner por prefixo
- **Área:** `gopherscope.go:122-134`

**📋 Descrição**

s.api constrói um httpapi.New (logo, um MemStore de 5 sessões e 64 MiB e um runner) por prefixo. O slot do coletor é global ao processo, mas só fica ocupado quando Collect começa; um POST em outro prefixo logo após o 202 do primeiro pode ser aceito e a sessão terminar failed com ErrBusy, em vez de 409. Os limites de armazenamento se multiplicam por prefixo e uma sessão de um prefixo não aparece no outro.

**💥 Impacto**

Hoje inalcançável (Handler fechado). Sem efeito com um único prefixo.

**🔁 Como reproduzir**

Não reproduzido (handler fechado); análise de código.

**✅ Exemplo de correção**

```
Na BE-F2-003, compartilhar um runner/Store por Scope, ou tratar ErrBusy do Service como 409 antes de gravar a entrada.
```

**🧪 Testes de regressão**

Dois s.api com prefixos distintos, POST simultâneo: um 202 e um 409.

**🔎 Validação**

Leitura de collector/session.go (Busy = slot global) e do runner.

---

### [B3] CSP com script-src 'unsafe-inline' e sem frame-ancestors, base-uri e form-action  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** CSP x R6
- **Área:** `httpapi/handler.go:23`

**📋 Descrição**

A política atende o texto de R6 ('só recursos da própria resposta': nenhuma origem externa, default-src 'none'), e é a string exigida pelo Passo 1. Mas 'unsafe-inline' em script-src anula a proteção da CSP contra XSS e não há frame-ancestors (clickjacking de DELETE/POST na página).

**💥 Impacto**

Aceitável nesta tarefa (sem página, ADR-0009 pede uma página com script inline). Reavaliar na BE-F2-004: hash/nonce por resposta e frame-ancestors 'none' exigem revisão registrada em RFC-0009 §10.1, porque o teste fixa a string.

**🔁 Como reproduzir**

Ler contentSecurityPolicy.

**✅ Exemplo de correção**

```
default-src 'none'; style-src 'unsafe-inline'; script-src 'sha256-<hash>'; img-src data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'
```

**🧪 Testes de regressão**

TestHeadersEverywhere atualizado com a nova string.

**🔎 Validação**

Leitura; sem página para testar execução.

---

### [B4] window sem teto e corpo acima de 4 KiB responde 400 invalid_recipe  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** limites de corpo
- **Área:** `httpapi/routes.go:120-127`

**📋 Descrição**

window '9999h' é aceito (o teto MaxCPUWindow é da BE-F2-003, TestWindowAboveMax). Corpo > 4 KiB cai no mesmo 400 invalid_recipe de JSON inválido, como o T1 permite; 413 seria mais preciso.

**💥 Impacto**

Nenhum com o handler fechado; BE-F2-003 cobre o teto.

**🔁 Como reproduzir**

POST window 9999h.

**✅ Exemplo de correção**

```
Nenhuma nesta tarefa.
```

**🧪 Testes de regressão**

TestWindowAboveMax (BE-F2-003).

**🔎 Validação**

Probe empírico.

---

### [B5] Redirecionamento 307 do ServeMux para caminho não limpo sai em text/html fora do formato de §6  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** IDs inválidos / path traversal
- **Área:** `httpapi/routes.go:52-58`

**📋 Descrição**

GET /sessions/../healthz e //sessions/{id} recebem 307 com corpo HTML do mux. Os cabeçalhos de segurança estão presentes. Traversal no download de perfil: {kind} só é comparado com Raw.Kind, nada abre arquivo; `..%2f..%2fetc` dá 404 not_found; ids inexistentes dão 404.

**💥 Impacto**

Cosmético; sem risco de segurança.

**🔁 Como reproduzir**

Probe com httptest.

**✅ Exemplo de correção**

```
Nenhuma obrigatória.
```

**🧪 Testes de regressão**

—

**🔎 Validação**

Probe empírico.

---


## ❌ Descartados (falsos-positivos)

### [D1] Origem verificada por http.CrossOriginProtection pode quebrar atrás de proxy que reescreve Host

- **Área:** `httpapi/handler.go:36`

**Motivo:** Só afeta navegador sem Sec-Fetch-Site; os modernos mandam same-origin e passam. Comportamento da biblioteca padrão, e RFC-0009 R3 trata proxy na BE-F2-006.

---


---

## Veredito

**Aprovado com ressalvas.** A1 (TOCTOU em `runner.Start`) e M1 (valor JSON extra) foram corrigidos no commit `01d6348`, com teste. Ressalvas B1 a B5 são latentes (handler fechado) e ficam para a BE-F2-003 e a BE-F2-004.

## Verificação (worktree, após as correções)

- `make build test lint archtest doc-check acervo-check coverage-check integration`: todos exit 0; cobertura 99.5% (limiar 98%), `httpapi` 100%, raiz 100%.
- `go test -race -timeout 30s -count=10 ./httpapi/`: ok (12.4 s). Na raiz, `-count=10` estoura o `-timeout 30s` do binário inteiro (4.3 s por rodada); `-count=5 .` passa (17.3 s).
- `bash tools/checktree.sh`: ok. `go vet ./...`, `gofmt -l .`: sem saída. `go mod tidy && go mod verify`: all modules verified.

## Contrato (RFC-0009 §4.2, §6, DER-02)

Rotas, campos (`id`, `error.code`, `error.message`) e `Content-Disposition` conferem; nenhuma divergência de rota ou campo JSON. Origem: `http.CrossOriginProtection` existe em Go 1.27.4 (`go doc net/http.CrossOriginProtection.Check`); same-site e cross-site recusados em POST/DELETE, sem cabeçalhos e `Origin` igual a `Host` passam, GET nunca é barrado.

## Texto para RFC-0009 §10.1 (códigos fora de §6)

- `method_not_allowed`: 405 com `Allow`, para método não registrado numa rota existente.
- `internal`: 500, para falha de `crypto/rand` em `POST /sessions` e de codificação ou exportação do relatório.
- Verificação de origem recusada: 403 com o código `unauthorized` de §6 (mensagem `cross-origin request refused`).
- Caminho sem rota: 404 `not_found` (mensagem `no such route`).
- `http.CrossOriginProtection` (Go 1.26+) é usado no lugar de `sameOrigin` manual, como a lacuna da tarefa previa.
