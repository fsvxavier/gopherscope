# Code Review — PR #60

**PR:** [fix(httpapi): 308 da barra final usa o prefixo público (X-Forwarded-Prefix)](https://github.com/fsvxavier/gopherscope/pull/60)
**Merge:** `fix/redirect-prefix` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 21:30:45

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 1       | P3 — quando possível          |
| ❌ Descartados | 4 | —                             |

Total de achados confirmados: **1**.

---

## 🔵 Baixo (1)

### [B1] cleanPrefix não recusa controles Unicode acima de 0x7f (C1, U+2028)  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** foco: unicode de controle
- **Área:** `httpapi/basepath.go:23-26`

**📋 Descrição**

cleanPrefix recusa r <= ' ' e 0x7f, mas aceita U+0085 e outros controles não ASCII em X-Forwarded-Prefix. Não muda o host (navegadores só removem TAB/CR/LF) e http.Redirect escapa em hexadecimal o que não é ASCII; por isso não há open redirect.

**💥 Impacto**

Apenas robustez: Location com bytes escapados estranhos, só com proxy confiável e cabeçalho malformado.

**🔁 Como reproduzir**

WithTrustProxy + X-Forwarded-Prefix: /a\u0085b (não conferido empiricamente nesta rodada).

**✅ Exemplo de correção**

```
usar unicode.IsControl(r) no IndexFunc de cleanPrefix.
```

**🧪 Testes de regressão**

acrescentar \u0085 à tabela TestMountRedirectHostileHeaders.

**🔎 Validação**

leitura de código de cleanPrefix e do godoc de http.Redirect; sem repro.

---


## ❌ Descartados (falsos-positivos)

### [D1] Open redirect via cabeçalho forjado

- **Área:** `httpapi/basepath.go:100-110`

**Motivo:** alvo só vem de basePath: Config.BasePath (limpo em New), cabeçalho limpo por cleanPrefix só com TrustProxy, ou a montagem. Testes novos cobrem //host, TAB, CR, LF, backslash, esquema, .., espaço.

---

### [D2] Query alterada ou perdida

- **Área:** `httpapi/basepath.go:107`

**Motivo:** RawQuery é anexada byte a byte; TestMountRedirectKeepsRawQuery (%2F%2F, %20, UTF-8) passa.

---

### [D3] Log duplicado de httpapi.prefix.ignored

- **Área:** `httpapi/basepath.go:108`

**Motivo:** basePath roda uma vez no caminho do 308 (retorna antes do segundo basePath); TestMountRedirectInvalidHeader confere 1 registro.

---

### [D4] Mudança com Config.BasePath sob Prefixed

- **Área:** `httpapi/basepath.go:104`

**Motivo:** Config.BasePath já vencia em basePath para os demais Location; o 308 agora é coerente e está registrado no RFC-0009 §10.1 e coberto por TestMountRedirectExplicitBasePath.

---


## Verificação e veredito (AGENTS.md §5)

- Revisado: PR #60, branch `fix/redirect-prefix`, commit `b38a27b` + commit de testes da revisão; correção fora da fila (owner, 2026-11-27).
- `make build test lint archtest doc-check acervo-check coverage-check`: saída 0; cobertura 99,3% (limiar 98%).
- `go test -race -count=1 ./...` em `adapters/gin` verde; `adapters/{echo,echov4,fasthttp,fiber,fiberv2}` verdes. `gofmt -l httpapi` e `go vet ./httpapi/` limpos.
- Testes acrescentados na revisão: `TestMountRedirectHostileHeaders`, `TestMountRedirectKeepsRawQuery`.
- Documentação (§7): godoc de `enter` e testes atualizados; RFC-0009 §10.1 coerente com o código.
- Não conferido: B1 sem repro empírico.

**Veredito: aprovado com ressalvas** (B1, Baixo, opcional).
