# Code Review — PR #50

**PR:** [BE-F2-007: adaptadores de gin e de echo](https://github.com/fsvxavier/gopherscope/pull/50)
**Merge:** `feat/BE-F2-007` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 11:41:15

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 1        | P1 — antes do próximo release |
| 🟡 Médio       | 1       | P2 — próximo backlog          |
| 🔵 Baixo       | 1       | P3 — quando possível          |
| ❌ Descartados | 0 | —                             |

Total de achados confirmados: **3**.

---

## 🟠 Alto (1)

### [A1] go.mod dos 4 módulos novos desatualizados após o merge de develop: go mod tidy muda o arquivo  ·  🟠 Alto · P1

- **Estado:** Confirmado
- **Origem:** Verificação (go mod tidy)
- **Área:** `adapters/gin/go.mod · adapters/echo/go.mod · examples/gin/go.mod · examples/echo/go.mod`

**📋 Descrição**

A raiz passou a depender de golang.org/x/exp (BE-F3-007, tracex) e os 4 go.mod não listam golang.org/x/exp como indireto. Sem isso, go vet/go test falham com 'updates to go.mod needed' e o passo 'Módulo sem diferença' do job satellites falha.

**💥 Impacto**

O job satellites do CI ficaria vermelho nos 4 módulos; DoD exige go mod tidy limpo.

**🔁 Como reproduzir**

cd adapters/gin && go test ./... (antes do commit 64c5217)

**✅ Exemplo de correção**

```
go mod tidy em cada módulo (aplicado no commit 64c5217)
```

**🧪 Testes de regressão**

passo go mod tidy + git diff --exit-code do job satellites

**🔎 Validação**

Reproduzido; corrigido e reconferido (tidy sem diferença nos 4).

---

## 🟡 Médio (1)

### [M1] Exclusão '!**/examples/**' do depguard root também isenta tools/examples (pacote do módulo raiz)  ·  🟡 Médio · P2

- **Estado:** Latente
- **Origem:** Foco: brecha no módulo raiz
- **Área:** `.golangci.yml:18-21 · tools/examples`

**📋 Descrição**

O glob casa qualquer caminho com um segmento examples/adapters, inclusive tools/examples (módulo raiz). A exclusão é necessária porque o golangci-lint dos satélites herda o .golangci.yml da raiz. O archtest (r1/r2, httpFrameworks) segue impondo a regra de forma independente e o grep de go list -m all na raiz dá 0, então a brecha é só no lint.

**💥 Impacto**

Um import proibido em tools/examples ou em futuro internal/adapters não seria pego pelo depguard (só pelo archtest).

**🔁 Como reproduzir**

Adicionar import de github.com/gin-gonic/gin em tools/examples/*.go: make lint não reclama.

**✅ Exemplo de correção**

```
Dar a cada satélite/exemplo um .golangci.yml próprio e restringir a exclusão da raiz a '!examples/**' e '!adapters/**' se o depguard casar relativo ao módulo; ou registrar a limitação no RFC-0009 §10.1.
```

**🧪 Testes de regressão**

Caso do archtest com import de framework em tools/examples.

**🔎 Validação**

Leitura do glob e de find por diretórios chamados examples/adapters (achou tools/examples). Não testei a correção.

---

## 🔵 Baixo (1)

### [B1] make examples vermelho em develop: analyze-offline, chi, nethttp, healthy, library sem go.sum de x/exp  ·  🔵 Baixo · P3

- **Estado:** Confirmado
- **Origem:** Verificação (make examples)
- **Área:** `examples/analyze-offline/go.mod (e demais)`

**📋 Descrição**

Pré-existente (BE-F3-007 acrescentou x/exp/trace à raiz); não é causado por esta PR. Como make examples para no primeiro erro (ordem alfabética), gin e echo nem chegam a rodar via make; rodei build, vet e test deles à mão (verdes).

**💥 Impacto**

A Verificação da tarefa (make examples exit 0) não fecha por causa de outros exemplos.

**🔁 Como reproduzir**

make examples

**✅ Exemplo de correção**

```
go mod tidy nos exemplos afetados, em tarefa/PR própria.
```

**🧪 Testes de regressão**

make examples exit 0 no CI.

**🔎 Validação**

analyze-offline não foi tocado pela PR; erro 'missing go.sum entry ... golang.org/x/exp/trace'.

---



## Veredito e conferências (rodada 1)

**Veredito: aprovado com ressalvas** (A1 corrigido no commit 64c5217 desta rodada; M1 e B1 para registro/decisão).

Tarefa BE-F2-007, branch feat/BE-F2-007. Conferido: `make build test lint archtest doc-check acervo-check coverage-check` exit 0 (cobertura 99,3%); `go list -m all | grep -cE 'gin-gonic|labstack'` na raiz = 0; em cada um de adapters/gin, adapters/echo, examples/gin, examples/echo: `go vet`, `gofmt -l`, `golangci-lint` (0 issues), `go test -race -timeout 30s -count=1 -cover` (adaptadores 100%) e `go mod tidy && go mod verify` (após A1). `make examples` falha em exemplos fora desta PR (B1).

Pontos do implementador:
1. `replace ../..` no go.mod em vez de go.work: aceitável. Segue o padrão de examples/* e tests/live; go mod tidy ignora go.work; registrado em RFC-0009 §10.1 (item 4). Pendente só a ciência do owner sobre o desvio do Passo 3.
2. depguard: ver M1. O archtest (r1/r2/frameworks) continua impondo a regra no módulo raiz e o `go list` dá 0; a exclusão de examples/ é coerente com RFC-0016 I5 e com o archtest, mas o glob é largo (pega tools/examples).
3. gin: `go doc` confirma que `IRouter` só tem `IRoutes` e `Group`, e que `BasePath` existe em `*RouterGroup`; a asserção `interface{ BasePath() string }` está correta e `*Engine` (embute RouterGroup) retorna "/".
4. echo v4: a tarefa manda não criar `adapters/echov4` sem resposta do owner e registrar em §10.1; feito.
5. CI: job `satellites` com matriz cobre os 4 módulos e a sintaxe está válida; o passo tidy+`git diff --exit-code` teria falhado sem o commit 64c5217.
6. Adaptadores com 22 e 29 linhas, sem lógica além de converter/registrar (R5); exemplos usam `crypto/subtle`; READMEs têm `## Integrate in 3 steps` e `## Read the report`. Testes T6/T7 listados na tarefa existem nos dois adaptadores.

Sem conferência: execução real do job de CI no GitHub; teste instável pré-existente de examples/problem-mem-leak não rodado.
