# Code Review — PR #50

**PR:** [BE-F2-007: adaptadores de gin e de echo](https://github.com/fsvxavier/gopherscope/pull/50)
**Merge:** `feat/BE-F2-007` → `develop` _(branch requisitada → base)_
**Agente:** `Claude Code` · **Modelo:** `claude-sonnet-5-5`
**Gerado por:** `/pr-review` (via `/code-review`, effort high) · **Data:** 2026-11-27 12:44:09

## Resumo

| Severidade     | Qtde                  | Prioridade típica             |
| -------------- | --------------------- | ----------------------------- |
| 🔴 Crítico     | 0     | P0 — corrigir antes do merge  |
| 🟠 Alto        | 0        | P1 — antes do próximo release |
| 🟡 Médio       | 0       | P2 — próximo backlog          |
| 🔵 Baixo       | 2       | P3 — quando possível          |
| ❌ Descartados | 0 | —                             |

Total de achados confirmados: **2**.

---

## 🔵 Baixo (2)

### [B1] Exclusão '!**/examples/**' da regra root ainda isenta qualquer pasta examples fora de tools/examples  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Verificação da prova do M1 (ea62afc)
- **Área:** `.golangci.yml:19-22 · .golangci.yml:27-31`

**📋 Descrição**

Depois de ea62afc, tools/examples (e subpastas) e internal/ voltam a ser cobertos (provado: import de golang.org/x/exp/constraints plantado em tools/examples/zzp gera 'not allowed from list root-tools-examples (depguard)'; em internal/zzp, 'from list root'). Porém um pacote do módulo raiz em caminho como tools/zzp/examples/ continua isento (0 issues na sonda). Hoje não existe tal pacote: go list ./... só tem tools/examples e tools/examples/exampletest sob examples.

**💥 Impacto**

Nenhum hoje. Se surgir pacote do módulo raiz com segmento 'examples' fora de tools/examples, o depguard não o cobre (só o archtest).

**🔁 Como reproduzir**

mkdir tools/zzp/examples; criar p.go importando golang.org/x/exp/constraints; golangci-lint run ./tools/zzp/examples/ -> 0 issues.

**✅ Exemplo de correção**

```
Opcional: trocar a regra root-tools-examples por files '**/tools/**/examples/**' ou registrar a limitação no comentário do .golangci.yml.
```

**🧪 Testes de regressão**

archtest já impõe PRJ-05 §3 sobre o módulo raiz; nenhum teste novo necessário.

**🔎 Validação**

Sondas executadas e removidas (git status limpo); go list ./... | grep examples confirma que só tools/examples existe.

---

### [B2] Teste de examples/echov4 (e gin, echo) leva ~15s e estoura o timeout de 30s sob carga concorrente  ·  🔵 Baixo · P3

- **Estado:** Latente
- **Origem:** Execução dos testes
- **Área:** `examples/echov4/example_test.go`

**📋 Descrição**

go test -race -timeout 30s ./... em examples/echov4 passa isolado (14,9s), mas falhou com panic de timeout (30,1s) quando rodou junto com make lint/archtest na mesma máquina. gin (15,4s) e echo (15,1s) têm o mesmo perfil, então não é regressão do echov4; o custo está na compilação do binário do exemplo dentro do teste.

**💥 Impacto**

Possível flake em runner lento do CI (job satellites).

**🔁 Como reproduzir**

Rodar os testes dos exemplos em paralelo com outros jobs pesados.

**✅ Exemplo de correção**

```
Fora do escopo deste PR; avaliar reuso do binário ou cache de build no exemplo (tarefa própria).
```

**🧪 Testes de regressão**

Acompanhar o tempo do job satellites no CI.

**🔎 Validação**

Reexecução isolada: ok em 14,86s.

---



---

## Rodada 2: escopo, verificação e veredito

**Revisado:** PR #50, branch feat/BE-F2-007, HEAD ea62afc, tarefa BE-F2-007; commits novos ae516ae (echo v4 e v5, decisão do owner 2026-11-27) e ea62afc (M1 da rodada 1).

**Resultados:**
- `make build lint archtest doc-check acervo-check coverage-check test`: todos rc=0; cobertura do módulo raiz 99,3% (limiar 98%); acervo 60/60 tarefas.
- adapters/gin, adapters/echo, adapters/echov4: `go test -race -timeout 30s -count=1` ok, cobertura 100,0% em cada; golangci-lint 0 issues; `go mod tidy -diff` vazio; `go mod verify` ok.
- examples/gin, examples/echo, examples/echov4: testes ok (isolados), lint 0 issues, tidy vazio, verify ok.
- A1 da rodada 1 (go mod tidy nos satélites): continua ok, inclusive nos novos módulos echov4.
- gsechov4 usa `echo.WrapHandler` conferido com `go doc github.com/labstack/echo/v4.WrapHandler`; testes T6/T7 de echov4 idênticos aos de echo (v5) salvo o cabeçalho; README de examples/echov4 tem `## Integrate in 3 steps` e `## Read the report`; CI satellites inclui os dois módulos novos.
- M1 (depguard): prova reproduzida. Import não permitido em tools/examples falha (`root-tools-examples`), em internal/ falha (`root`); sondas removidas. Nenhum pacote atual do módulo raiz fica fora da regra root (ver B1 para o caso hipotético).
- `make examples` não contado (go.sum do x/exp/trace nos outros exemplos, branch separada).

**Veredito: aprovado** (2 achados Baixos, latentes, sem bloqueio).
